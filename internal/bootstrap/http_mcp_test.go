package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	authdto "github.com/leoninew/pomelo-orbit/internal/application/auth/dto"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/config"
	taskrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/task"
	userrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/user"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type headerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (rt headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+rt.token)
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(cloned)
}

func TestNewHTTPServerFailsFastWhenMCPEnabledWithInvalidTimeout(t *testing.T) {
	cfg := config.Config{
		Database: config.DatabaseConfig{Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "pomelo-orbit.db"))},
		Jwt:      config.JwtConfig{SecretKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		Runtime:  &config.Runtime{},
		MCP: config.MCPConfig{
			HTTP: config.MCPHTTPConfig{Enabled: true, SessionTimeout: 0},
		},
	}
	database, err := OpenDatabase(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	_, err = NewHTTPServer(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), database, taskrepo.NewRepository(database), "node-a")
	if err == nil || !strings.Contains(err.Error(), "session_timeout") {
		t.Fatalf("NewHTTPServer error = %v, want session_timeout validation error", err)
	}
}

func TestNewHTTPServerMCPAuthIsolationAndRouting(t *testing.T) {
	cfg := config.Config{
		Server: config.ServerConfig{
			ApiPathPrefixes: []string{"/api"},
		},
		Logging: config.LoggingConfig{
			HTTP: config.LogHTTPConfig{
				Enabled:           true,
				RequestBodyLimit:  1024,
				ResponseBodyLimit: 1024,
			},
		},
		Database: config.DatabaseConfig{Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "pomelo-orbit.db"))},
		Jwt:      config.JwtConfig{SecretKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		Runtime:  &config.Runtime{},
		MCP: config.MCPConfig{
			HTTP: config.MCPHTTPConfig{Enabled: false, SessionTimeout: time.Minute},
		},
	}
	silentLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := New(cfg, silentLogger).Migrate(); err != nil {
		t.Fatal(err)
	}
	database, err := OpenDatabase(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	taskRepo := taskrepo.NewRepository(database)
	admin, err := userrepo.NewRepository(database).UserByUsername(context.Background(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	jwtToken, err := jwt.NewTokenService(cfg.Jwt.SecretKey).Sign(admin.Id, admin.Username)
	if err != nil {
		t.Fatal(err)
	}
	services := newApplicationServices(cfg, silentLogger, database, taskRepo, "node-a")
	createdPAT, err := services.AuthService.CreateMCPAccessToken(context.Background(), admin.Id, authdto.MCPAccessTokenCreateInput{Name: "http-mcp-test"})
	if err != nil {
		t.Fatal(err)
	}
	if createdPAT.Token == nil || *createdPAT.Token == "" {
		t.Fatal("expected plaintext PAT token on creation")
	}
	patToken := *createdPAT.Token

	t.Run("disabled returns JSON 404 without SPA fallback", func(t *testing.T) {
		server, err := NewHTTPServer(cfg, silentLogger, database, taskRepo, "node-a")
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/mcp", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("POST /api/mcp status = %d, want 404", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") || strings.Contains(ct, "text/html") {
			t.Fatalf("POST /api/mcp Content-Type = %q, want JSON 404", ct)
		}
	})

	t.Run("enabled isolates PAT and JWT auth and skips HTTP body logs", func(t *testing.T) {
		var logBuf bytes.Buffer
		httpLogger := slog.New(slog.NewJSONHandler(&logBuf, nil))
		enabledCfg := cfg
		enabledCfg.MCP.HTTP.Enabled = true
		server, err := NewHTTPServer(enabledCfg, httpLogger, database, taskRepo, "node-a")
		if err != nil {
			t.Fatal(err)
		}
		ts := httptest.NewServer(server.Handler())
		defer ts.Close()

		putReq, err := http.NewRequestWithContext(t.Context(), http.MethodPut, ts.URL+"/api/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		putResp, err := http.DefaultClient.Do(putReq)
		if err != nil {
			t.Fatal(err)
		}
		_ = putResp.Body.Close()
		if putResp.StatusCode != http.StatusMethodNotAllowed || putResp.Header.Get("Allow") != "DELETE, GET, POST" {
			t.Fatalf("PUT /api/mcp status=%d Allow=%q, want 405 DELETE, GET, POST", putResp.StatusCode, putResp.Header.Get("Allow"))
		}

		jwtMCPReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/api/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
		if err != nil {
			t.Fatal(err)
		}
		jwtMCPReq.Header.Set("Authorization", "Bearer "+jwtToken)
		jwtMCPReq.Header.Set("Content-Type", "application/json")
		jwtMCPReq.Header.Set("Accept", "application/json, text/event-stream")
		jwtMCPResp, err := http.DefaultClient.Do(jwtMCPReq)
		if err != nil {
			t.Fatal(err)
		}
		_ = jwtMCPResp.Body.Close()
		if jwtMCPResp.StatusCode != http.StatusUnauthorized || jwtMCPResp.Header.Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("JWT on /api/mcp status=%d WWW-Authenticate=%q, want 401 Bearer", jwtMCPResp.StatusCode, jwtMCPResp.Header.Get("WWW-Authenticate"))
		}

		patAPIReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+"/api/auth/me", nil)
		if err != nil {
			t.Fatal(err)
		}
		patAPIReq.Header.Set("Authorization", "Bearer "+patToken)
		patAPIResp, err := http.DefaultClient.Do(patAPIReq)
		if err != nil {
			t.Fatal(err)
		}
		_ = patAPIResp.Body.Close()
		if patAPIResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("PAT on /api/auth/me status=%d, want 401", patAPIResp.StatusCode)
		}

		jwtAPIReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+"/api/auth/me", nil)
		if err != nil {
			t.Fatal(err)
		}
		jwtAPIReq.Header.Set("Authorization", "Bearer "+jwtToken)
		jwtAPIResp, err := http.DefaultClient.Do(jwtAPIReq)
		if err != nil {
			t.Fatal(err)
		}
		_ = jwtAPIResp.Body.Close()
		if jwtAPIResp.StatusCode != http.StatusOK {
			t.Fatalf("JWT on /api/auth/me status=%d, want 200", jwtAPIResp.StatusCode)
		}

		logBuf.Reset()
		client := mcp.NewClient(&mcp.Implementation{Name: "bootstrap-test-client", Version: "1.0.0"}, nil)
		session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint:             ts.URL + "/api/mcp",
			HTTPClient:           &http.Client{Transport: headerRoundTripper{token: patToken}},
			DisableStandaloneSSE: true,
			MaxRetries:           -1,
		}, nil)
		if err != nil {
			t.Fatalf("MCP client Connect() error = %v", err)
		}
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_list_projects"})
		if err != nil || result.IsError {
			t.Fatalf("orbit_list_projects result=%+v err=%v", result, err)
		}
		if err := session.Close(); err != nil {
			t.Fatalf("MCP session.Close() error = %v", err)
		}

		logs := logBuf.String()
		if strings.Contains(logs, patToken) {
			t.Fatal("HTTP logs leaked raw PAT token")
		}
		lines := strings.Split(strings.TrimSpace(logs), "\n")
		if len(lines) == 0 || lines[0] == "" {
			t.Fatal("expected HTTP access logs for /api/mcp")
		}
		sawMCPCompleted := false
		for _, line := range lines {
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("decode log line %q: %v", line, err)
			}
			if entry["path"] == "/api/mcp" {
				if _, ok := entry["request_body"]; ok {
					t.Fatalf("unexpected request_body logged for /api/mcp: %+v", entry)
				}
				if _, ok := entry["response_body"]; ok {
					t.Fatalf("unexpected response_body logged for /api/mcp: %+v", entry)
				}
				if entry["msg"] == "request completed" {
					sawMCPCompleted = true
				}
			}
		}
		if !sawMCPCompleted {
			t.Fatalf("expected request completed log for /api/mcp, got: %s", logs)
		}
	})
}
