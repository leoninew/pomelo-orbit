package bootstrap

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/routes"
	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	taskrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/task"
)

func TestHTTPAssemblyDoesNotWrapRequestsInOuterTransaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	cfg := config.Config{Runtime: &config.Runtime{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps, err := newHTTPServerDependencies(cfg, logger, database, taskrepo.NewRepository(database), "node-a")
	if err != nil {
		t.Fatal(err)
	}
	router := routes.New(cfg, logger, deps, func(*gin.Engine) {}).Handler()

	// No BEGIN/COMMIT should be triggered at the HTTP layer.
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/health"},
		{http.MethodPost, "/api/application"},
		{http.MethodPut, "/api/setting/config"},
		{http.MethodDelete, "/api/dns/zone/zone-1/record/rec-1"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			router.ServeHTTP(response, req)
			if _, hasTx := tx.TxFrom(req.Context()); hasTx {
				t.Fatal("request context unexpectedly contained an outer transaction")
			}
		})
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapWiresApplicationTransactionRunners(t *testing.T) {
	database, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	cfg := config.Config{Runtime: &config.Runtime{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	services := newApplicationServices(cfg, logger, database, taskrepo.NewRepository(database), "node-a")
	for name, err := range map[string]error{
		"application": func() error {
			_, err := services.ApplicationService.CreateApplication(context.Background(), "u1", applicationdto.ApplicationCreateInput{})
			return err
		}(),
		"environment": func() error {
			_, err := services.EnvironmentService.CreateAccessForUser(context.Background(), "u1", "", environmentdto.CreateAccessInput{})
			return err
		}(),
	} {
		if err != nil && err.Error() == name+" transaction runner is not configured" {
			t.Fatalf("%s service missing transaction runner", name)
		}
	}
}
