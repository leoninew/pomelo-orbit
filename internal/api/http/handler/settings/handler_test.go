package settingshandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	settingssvc "github.com/leoninew/pomelo-orbit/internal/application/settings/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/common/envfile"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testJWTSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestSettingsHandlersHTTPContract(t *testing.T) {
	router, store, tokens, tempDir := newTestSettingsRouter(t)

	t.Run("unauthenticated and forbidden rejected", func(t *testing.T) {
		rec := performSettingsRequest(router, http.MethodGet, "/api/setting/config", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
		}
		rec = performSettingsRequest(router, http.MethodGet, "/api/setting/config", tokens.noPerms, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing setting:read status = %d, want 403", rec.Code)
		}
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.readOnly, `{}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing setting:write PUT status = %d, want 403", rec.Code)
		}
		rec = performSettingsRequest(router, http.MethodDelete, "/api/setting/config", tokens.readOnly, `{}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing setting:write DELETE status = %d, want 403", rec.Code)
		}
	})

	t.Run("GET, PUT, DELETE protojson lifecycle and 400/409/503/500 mappings", func(t *testing.T) {
		rec := performSettingsRequest(router, http.MethodGet, "/api/setting/config", tokens.readOnly, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var initial map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &initial); err != nil {
			t.Fatal(err)
		}
		rev, _ := initial["revision"].(string)
		if rev == "" {
			t.Fatalf("expected non-empty revision, got %s", rec.Body.String())
		}

		// Invalid JSON -> 400.
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad PUT json status = %d, want 400", rec.Code)
		}
		rec = performSettingsRequest(router, http.MethodDelete, "/api/setting/config", tokens.writer, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad DELETE json status = %d, want 400", rec.Code)
		}

		// Oversized value -> 400.
		store.mutateErr = envfile.ErrEntryTooLarge
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, `{"revision":"`+rev+`","updates":[{"key":"app__name","value":"x"}]}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("oversized PUT status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
		store.mutateErr = nil

		// Busy store -> 503 settings_store_busy.
		store.mutateErr = envfile.ErrBusy
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, `{"revision":"`+rev+`","updates":[{"key":"app__debug","value":true}]}`)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "settings_store_busy") {
			t.Fatalf("busy PUT status = %d, body = %s", rec.Code, rec.Body.String())
		}
		store.mutateErr = nil

		// Valid PUT -> 200 with updated revision & pending_restart.
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, `{"revision":"`+rev+`","updates":[{"key":"logging__level","value":"debug"}]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var updated map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
			t.Fatal(err)
		}
		newRev, _ := updated["revision"].(string)
		if newRev == "" || newRev == rev || updated["pending_restart"] != true {
			t.Fatalf("unexpected updated payload: %s", rec.Body.String())
		}

		// Stale revision -> 409 settings_revision_conflict.
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, `{"revision":"`+rev+`","updates":[{"key":"app__debug","value":true}]}`)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "settings_revision_conflict") {
			t.Fatalf("stale revision status = %d, body = %s", rec.Code, rec.Body.String())
		}

		// Valid DELETE reset -> 200.
		rec = performSettingsRequest(router, http.MethodDelete, "/api/setting/config", tokens.writer, `{"revision":"`+newRev+`","keys":["logging__level"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("DELETE reset status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var afterReset map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &afterReset); err != nil {
			t.Fatal(err)
		}
		resetRev, _ := afterReset["revision"].(string)

		// Unreadable base config file -> 500 without leaking host path.
		if err := os.Remove(filepath.Join(tempDir, config.DefaultConfigFile)); err != nil {
			t.Fatal(err)
		}
		rec = performSettingsRequest(router, http.MethodPut, "/api/setting/config", tokens.writer, `{"revision":"`+resetRev+`","updates":[{"key":"app__debug","value":true}]}`)
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), tempDir) {
			t.Fatalf("unreadable base config status = %d, body = %s", rec.Code, rec.Body.String())
		}

		// Store load failure -> 500.
		store.loadErr = errors.New("disk offline")
		rec = performSettingsRequest(router, http.MethodGet, "/api/setting/config", tokens.readOnly, "")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("store error GET status = %d, want 500", rec.Code)
		}
	})
}

type settingsTestTokens struct {
	writer   string
	readOnly string
	noPerms  string
}

func performSettingsRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	router.ServeHTTP(rec, req)
	return rec
}

func newTestSettingsRouter(t *testing.T) (*gin.Engine, *handlerEnvStore, settingsTestTokens, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "configs", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, config.EnvPrefix) {
			t.Setenv(key, value)
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	if err := os.MkdirAll("configs", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.DefaultConfigFile, content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POMELO_ORBIT_JWT__SECRET_KEY", testJWTSecret)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	store := &handlerEnvStore{values: map[string]string{}}
	svc := settingssvc.New(cfg.Runtime, store)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokenSvc := jwt.NewTokenService(testJWTSecret)
	sign := func(userId string) string {
		tok, err := tokenSvc.Sign(userId, "user")
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokenSvc, logger, ""))
	h := New(svc, auth)

	router := gin.New()
	router.GET("/api/setting/config", h.GetConfig)
	router.PUT("/api/setting/config", h.UpdateConfig)
	router.DELETE("/api/setting/config", h.ResetConfig)

	return router, store, settingsTestTokens{
		writer:   sign("user-writer"),
		readOnly: sign("user-reader"),
		noPerms:  sign("user-basic"),
	}, tempDir
}

type handlerAuthStore struct{ repository.UserStore }

func (handlerAuthStore) UserById(_ context.Context, id string) (model.User, error) {
	return model.User{Id: id, Username: id, Status: "enabled"}, nil
}
func (handlerAuthStore) UserRoles(context.Context, string) ([]string, error) { return nil, nil }
func (handlerAuthStore) UserPermissions(_ context.Context, userId string) ([]string, error) {
	switch userId {
	case "user-writer":
		return []string{"setting:read", "setting:write"}, nil
	case "user-reader":
		return []string{"setting:read"}, nil
	default:
		return []string{}, nil
	}
}

type handlerEnvStore struct {
	values    map[string]string
	loadErr   error
	mutateErr error
}

func (s *handlerEnvStore) Load(context.Context) (map[string]string, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	return maps.Clone(s.values), nil
}

func (s *handlerEnvStore) Mutate(_ context.Context, change func(map[string]string) error) (map[string]string, error) {
	if s.mutateErr != nil {
		return nil, s.mutateErr
	}
	candidate := maps.Clone(s.values)
	if candidate == nil {
		candidate = map[string]string{}
	}
	if err := change(candidate); err != nil {
		return nil, err
	}
	s.values = candidate
	return maps.Clone(s.values), nil
}
