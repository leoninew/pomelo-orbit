package routes

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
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
