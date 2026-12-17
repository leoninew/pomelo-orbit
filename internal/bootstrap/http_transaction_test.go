package bootstrap

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	taskrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/task"
)

func TestHTTPTransactionAssemblyExcludesFileAndCertificateOperations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	deps := newHTTPServerDependencies(config.Config{Runtime: &config.Runtime{}}, slog.New(slog.NewTextHandler(io.Discard, nil)), database, taskrepo.NewRepository(database), "node-a")
	for _, test := range []struct {
		method, pattern, path string
		transaction           bool
	}{
		{http.MethodPut, "/api/setting/config", "/api/setting/config", false},
		{http.MethodDelete, "/api/setting/config", "/api/setting/config", false},
		{http.MethodPost, "/api/route", "/api/route", false},
		{http.MethodPut, "/api/route/:route_id", "/api/route/route-1", false},
		{http.MethodPost, "/api/route/:route_id/enable", "/api/route/route-1/enable", true},
		{http.MethodPost, "/api/application", "/api/application", true},
		{http.MethodPost, "/api/service/:service_id/copy", "/api/service/service-1/copy", true},
		{http.MethodPost, "/api/auth/google/callback", "/api/auth/google/callback", false},
		{http.MethodPut, "/api/environment", "/api/environment", true},
		{http.MethodPost, "/api/environment/access", "/api/environment/access", true},
		{http.MethodPost, "/api/environment/access/:access_id/activate", "/api/environment/access/acc-1/activate", true},
		{http.MethodPost, "/api/environment/access/:access_id/probe", "/api/environment/access/acc-1/probe", false},
		{http.MethodPost, "/api/dns/zone/:zone_id/record", "/api/dns/zone/zone-1/record", false},
		{http.MethodPut, "/api/dns/zone/:zone_id/record/:record_id", "/api/dns/zone/zone-1/record/rec-1", false},
		{http.MethodDelete, "/api/dns/zone/:zone_id/record/:record_id", "/api/dns/zone/zone-1/record/rec-1", false},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			if test.transaction {
				mock.ExpectBegin()
				mock.ExpectCommit()
			}
			router := gin.New()
			router.Use(deps.MutatingUnitOfWork)
			router.Handle(test.method, test.pattern, func(c *gin.Context) {
				_, hasTransaction := tx.TxFrom(c.Request.Context())
				if hasTransaction != test.transaction {
					t.Errorf("transaction=%v", hasTransaction)
				}
				c.Status(http.StatusNoContent)
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != http.StatusNoContent {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
