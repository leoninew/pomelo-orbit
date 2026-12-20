package dnshandler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnssvc "github.com/leoninew/pomelo-orbit/internal/application/dns/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	dnsv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/dns"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	testJWTSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	testZoneId    = "11111111111111111111111111111111"
	testRecordId  = "22222222222222222222222222222222"
)

func TestDNSHandlersRequireAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		handler gin.HandlerFunc
	}{
		{"zones", (Handler{}).ListZones}, {"records", (Handler{}).ListRecords}, {"update", (Handler{}).UpdateRecord}, {"create", (Handler{}).CreateRecord}, {"delete", (Handler{}).DeleteRecord},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/dns", tc.handler)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/dns", strings.NewReader(`{}`)))
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestDNSUpdateContractPreservesExplicitFalse(t *testing.T) {
	var input dnsv1.RecordUpdateReq
	if err := transport.UnmarshalProtoJSON([]byte(`{"content":"192.0.2.1","ttl":300,"proxied":false}`), &input); err != nil {
		t.Fatal(err)
	}
	if input.Proxied == nil || *input.Proxied {
		t.Fatalf("proxied=%v", input.Proxied)
	}
	var missing dnsv1.RecordUpdateReq
	if err := transport.UnmarshalProtoJSON([]byte(`{"content":"192.0.2.1","ttl":300}`), &missing); err != nil {
		t.Fatal(err)
	}
	if missing.Proxied != nil {
		t.Fatalf("missing proxied=%v", missing.Proxied)
	}
}

func TestDNSHandlersAuthenticatedEndpointsAndErrorMappings(t *testing.T) {
	router, gateway, provider, token := newTestDNSRouter(t)

	t.Run("GET /api/dns/zone trims project_id and returns zones", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodGet, "/api/dns/zone?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if items, ok := payload["items"].([]any); !ok || len(items) != 1 {
			t.Fatalf("unexpected zones payload: %s", rec.Body.String())
		}
	})

	t.Run("GET /api/dns/zone/:zone_id/record trims params and returns paginated records", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodGet, "/api/dns/zone/%20"+testZoneId+"%20/record?project_id=%20proj-1%20&type=%20A%20,%20CNAME%20&search=api&page=2&per_page=10", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if provider.lastZoneId != testZoneId || !slices.Equal(provider.lastRecordTypes, []string{"A", "CNAME"}) || provider.lastSearch != "api" {
			t.Fatalf("forwarded zone=%q types=%#v search=%q", provider.lastZoneId, provider.lastRecordTypes, provider.lastSearch)
		}
	})

	t.Run("POST /api/dns/zone/:zone_id/record handles 400 invalid JSON, 400 missing proxied, and 201", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodPost, "/api/dns/zone/"+testZoneId+"/record?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad json status=%d, want 400", rec.Code)
		}
		rec = performDNSRequest(router, http.MethodPost, "/api/dns/zone/"+testZoneId+"/record?project_id=proj-1", token, `{"name":"api","type":"A","content":"192.0.2.1","ttl":300}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("missing proxied status=%d, want 400", rec.Code)
		}
		rec = performDNSRequest(router, http.MethodPost, "/api/dns/zone/%20"+testZoneId+"%20/record?project_id=%20proj-1%20", token, `{"name":"api","type":"A","content":"192.0.2.1","ttl":300,"proxied":true}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status=%d, want 201, body=%s", rec.Code, rec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created["ttl"] != float64(1) || created["proxied"] != true {
			t.Fatalf("unexpected created record: %s", rec.Body.String())
		}
	})

	t.Run("PUT /api/dns/zone/:zone_id/record/:record_id handles 400 and 200 preserving proxied=false", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodPut, "/api/dns/zone/"+testZoneId+"/record/"+testRecordId+"?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad json status=%d, want 400", rec.Code)
		}
		rec = performDNSRequest(router, http.MethodPut, "/api/dns/zone/"+testZoneId+"/record/"+testRecordId+"?project_id=proj-1", token, `{"content":"192.0.2.2","ttl":300}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("missing proxied status=%d, want 400", rec.Code)
		}
		rec = performDNSRequest(router, http.MethodPut, "/api/dns/zone/%20"+testZoneId+"%20/record/%20"+testRecordId+"%20?project_id=%20proj-1%20", token, `{"content":"192.0.2.2","ttl":300,"proxied":false}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status=%d, want 200, body=%s", rec.Code, rec.Body.String())
		}
		if provider.lastUpdateInput.Proxied || provider.lastUpdateInput.TTL != 300 {
			t.Fatalf("unexpected update input: %+v", provider.lastUpdateInput)
		}
	})

	t.Run("DELETE /api/dns/zone/:zone_id/record/:record_id trims params and returns 204", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodDelete, "/api/dns/zone/%20"+testZoneId+"%20/record/%20"+testRecordId+"%20?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status=%d, want 204, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("maps key domain and upstream error codes", func(t *testing.T) {
		// 403 non-member project.
		rec := performDNSRequest(router, http.MethodGet, "/api/dns/zone?project_id=proj-other", token, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("non-member status=%d, want 403", rec.Code)
		}

		// dns_not_configured.
		gateway.token = ""
		rec = performDNSRequest(router, http.MethodGet, "/api/dns/zone?project_id=proj-1", token, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "dns_not_configured") {
			t.Fatalf("dns_not_configured status=%d body=%s", rec.Code, rec.Body.String())
		}
		gateway.token = "cf-token"

		for _, tc := range []struct {
			name       string
			err        error
			wantStatus int
			wantCode   string
		}{
			{"dns_permission_denied", apperror.NewWithCode(apperror.KindValidation, "dns_permission_denied", "denied"), http.StatusBadRequest, "dns_permission_denied"},
			{"404", apperror.New(apperror.KindNotFound, "not found"), http.StatusNotFound, ""},
			{"429", apperror.New(apperror.KindRateLimited, "rate limited"), http.StatusTooManyRequests, ""},
			{"503", apperror.New(apperror.KindUnavailable, "unavailable"), http.StatusServiceUnavailable, ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				provider.listZonesErr = tc.err
				defer func() { provider.listZonesErr = nil }()
				rec := performDNSRequest(router, http.MethodGet, "/api/dns/zone?project_id=proj-1", token, "")
				if rec.Code != tc.wantStatus {
					t.Fatalf("status=%d, want %d, body=%s", rec.Code, tc.wantStatus, rec.Body.String())
				}
				if tc.wantCode != "" && !strings.Contains(rec.Body.String(), tc.wantCode) {
					t.Fatalf("expected code %q in body %s", tc.wantCode, rec.Body.String())
				}
			})
		}
	})
}

func TestClampInt32(t *testing.T) {
	if got := transport.ClampInt32(-10); got != 0 {
		t.Fatalf("ClampInt32(-10) = %d, want 0", got)
	}
	if got := transport.ClampInt32(300); got != 300 {
		t.Fatalf("ClampInt32(300) = %d, want 300", got)
	}
	if got := transport.ClampInt32(math.MaxInt32); got != math.MaxInt32 {
		t.Fatalf("ClampInt32(MaxInt32) = %d, want MaxInt32", got)
	}
}

func performDNSRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestDNSRouter(t *testing.T) (*gin.Engine, *handlerGatewayReader, *handlerDNSProvider, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokenSvc := jwt.NewTokenService(testJWTSecret)
	token, err := tokenSvc.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokenSvc, logger, ""))
	gateway := &handlerGatewayReader{token: "cf-token"}
	provider := &handlerDNSProvider{
		record: dnsdto.Record{Id: testRecordId, Name: "api.example.test", Type: "A", Content: "192.0.2.1", TTL: 300, Proxiable: true},
	}
	svc := dnssvc.New(handlerProjectReader{}, gateway, provider)
	h := New(svc, auth)

	router := gin.New()
	router.GET("/api/dns/zone", h.ListZones)
	router.GET("/api/dns/zone/:zone_id/record", h.ListRecords)
	router.POST("/api/dns/zone/:zone_id/record", h.CreateRecord)
	router.PUT("/api/dns/zone/:zone_id/record/:record_id", h.UpdateRecord)
	router.DELETE("/api/dns/zone/:zone_id/record/:record_id", h.DeleteRecord)
	return router, gateway, provider, token
}

type handlerAuthStore struct{ repository.UserStore }

func (handlerAuthStore) UserById(_ context.Context, id string) (model.User, error) {
	return model.User{Id: id, Username: id, Status: "enabled"}, nil
}
func (handlerAuthStore) UserRoles(context.Context, string) ([]string, error)       { return nil, nil }
func (handlerAuthStore) UserPermissions(context.Context, string) ([]string, error) { return nil, nil }

type handlerProjectReader struct{}

func (handlerProjectReader) Project(_ context.Context, projectId string) (model.Project, error) {
	if projectId == "proj-1" || projectId == "proj-other" {
		return model.Project{Id: projectId}, nil
	}
	return model.Project{}, repository.ErrNotFound
}

func (handlerProjectReader) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	return projectId == "proj-1" && userId == "user-1", nil
}

type handlerGatewayReader struct {
	token string
}

func (g *handlerGatewayReader) GatewayConfigByProject(_ context.Context, projectId string) (model.GatewayConfig, error) {
	return model.GatewayConfig{ApplicationId: projectId, DNSApiToken: g.token}, nil
}

type handlerDNSProvider struct {
	record          dnsdto.Record
	lastZoneId      string
	lastRecordTypes []string
	lastSearch      string
	lastUpdateInput dnsdto.UpdateRecordInput
	listZonesErr    error
}

func (p *handlerDNSProvider) ListZones(context.Context, string) ([]dnsdto.Zone, error) {
	if p.listZonesErr != nil {
		return nil, p.listZonesErr
	}
	return []dnsdto.Zone{{Id: testZoneId, Name: "example.test"}}, nil
}

func (p *handlerDNSProvider) ListRecords(_ context.Context, _, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	p.lastZoneId = zoneId
	p.lastRecordTypes = slices.Clone(recordTypes)
	p.lastSearch = search
	return repository.Page[dnsdto.Record]{Items: []dnsdto.Record{p.record}, Total: 1, Page: page, PerPage: perPage}, nil
}

func (p *handlerDNSProvider) Record(context.Context, string, string, string) (dnsdto.Record, error) {
	return p.record, nil
}

func (p *handlerDNSProvider) CreateRecord(_ context.Context, _, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	p.lastZoneId = zoneId
	return dnsdto.Record{Id: testRecordId, Name: input.Name, Type: input.Type, Content: input.Content, TTL: input.TTL, Proxied: input.Proxied, Proxiable: true}, nil
}

func (p *handlerDNSProvider) UpdateRecord(_ context.Context, _, zoneId, recordId, name, recordType string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	p.lastZoneId = zoneId
	p.lastUpdateInput = input
	return dnsdto.Record{Id: recordId, Name: name, Type: recordType, Content: input.Content, TTL: input.TTL, Proxied: input.Proxied, Proxiable: true}, nil
}

func (p *handlerDNSProvider) DeleteRecord(_ context.Context, _, zoneId, _ string) error {
	p.lastZoneId = zoneId
	return nil
}
