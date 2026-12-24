package routes

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestBackgroundTaskRoutesAreRemoved(t *testing.T) {
	router := New(
		config.Config{Server: config.ServerConfig{ApiPathPrefixes: []string{"/api"}}},
		slog.New(slog.DiscardHandler),
		Dependencies{},
		func(*gin.Engine) {},
	)
	handler := router.Handler()

	healthRec := httptest.NewRecorder()
	handler.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if healthRec.Code != http.StatusOK {
		t.Fatalf("GET /api/health status = %d, want 200", healthRec.Code)
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/background/task"},
		{http.MethodGet, "/api/background/task/task-1"},
		{http.MethodPost, "/api/background/pipeline-run/run-1/execute"},
		{http.MethodPost, "/api/background/application/app-1/deployment/dep-1"},
		{http.MethodPost, "/api/background/application/app-1/deployment/dep-1/restart"},
		{http.MethodPost, "/api/background/application/app-1/deployment/dep-1/stop"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
}

func testMCPFallback(engine *gin.Engine) {
	engine.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found"})
	})
	engine.NoMethod(func(c *gin.Context) {
		if c.Request.URL.Path == "/api/mcp" {
			c.Header("Allow", "DELETE, GET, POST")
		}
		c.JSON(http.StatusMethodNotAllowed, gin.H{"code": "method_not_allowed"})
	})
}

func TestMCPRouteDisabledReturnsNotFoundWithoutSPA(t *testing.T) {
	called := false
	mcpHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	router := New(
		config.Config{
			Server: config.ServerConfig{ApiPathPrefixes: []string{"/api"}},
			MCP:    config.MCPConfig{HTTP: config.MCPHTTPConfig{Enabled: false}},
		},
		slog.New(slog.DiscardHandler),
		Dependencies{MCPHandler: mcpHandler},
		testMCPFallback,
	)
	handler := router.Handler()

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/mcp", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s /api/mcp status = %d, want 404", method, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); strings.Contains(strings.ToLower(ct), "text/html") {
			t.Fatalf("%s /api/mcp returned HTML fallback Content-Type %q", method, ct)
		}
	}
	if called {
		t.Fatal("disabled MCP route unexpectedly invoked MCPHandler")
	}
}

func TestMCPRouteEnabledDispatchesMethodsAndRejectsUnsupported(t *testing.T) {
	var methods []string
	mcpHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.WriteHeader(http.StatusTeapot)
	})
	router := New(
		config.Config{
			Server: config.ServerConfig{ApiPathPrefixes: []string{"/api"}},
			MCP:    config.MCPConfig{HTTP: config.MCPHTTPConfig{Enabled: true}},
		},
		slog.New(slog.DiscardHandler),
		Dependencies{MCPHandler: mcpHandler},
		testMCPFallback,
	)
	handler := router.Handler()

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/mcp", nil))
		if rec.Code != http.StatusTeapot {
			t.Fatalf("%s /api/mcp status = %d, want 418 from MCPHandler", method, rec.Code)
		}
	}
	if len(methods) != 3 || methods[0] != http.MethodGet || methods[1] != http.MethodPost || methods[2] != http.MethodDelete {
		t.Fatalf("dispatched methods = %v, want [GET POST DELETE]", methods)
	}

	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/mcp", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /api/mcp status = %d, want 405", method, rec.Code)
		}
		if allow := rec.Header().Get("Allow"); allow != "DELETE, GET, POST" {
			t.Fatalf("%s /api/mcp Allow = %q, want DELETE, GET, POST", method, allow)
		}
	}
}

func TestMCPRouteEnabledWithNilHandlerDoesNotRegister(t *testing.T) {
	router := New(
		config.Config{
			Server: config.ServerConfig{ApiPathPrefixes: []string{"/api"}},
			MCP:    config.MCPConfig{HTTP: config.MCPHTTPConfig{Enabled: true}},
		},
		slog.New(slog.DiscardHandler),
		Dependencies{},
		testMCPFallback,
	)
	handler := router.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/mcp", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /api/mcp with nil handler status = %d, want 404", rec.Code)
	}
}

func TestAuthMCPHTTPConfigRouteIsRegisteredAndRequiresAuth(t *testing.T) {
	router := New(
		config.Config{
			Server: config.ServerConfig{ApiPathPrefixes: []string{"/api"}},
			MCP:    config.MCPConfig{HTTP: config.MCPHTTPConfig{Enabled: true}},
		},
		slog.New(slog.DiscardHandler),
		Dependencies{},
		testMCPFallback,
	)
	rec := httptest.NewRecorder()
	router.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/mcp-http-config", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/auth/mcp-http-config status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}
