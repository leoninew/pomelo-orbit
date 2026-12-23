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
	"time"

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
	testZoneIdTwo = "33333333333333333333333333333333"
	testRecordId  = "22222222222222222222222222222222"
)

func TestDNSHandlersRequireAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		handler gin.HandlerFunc
	}{
		{"getConfig", (Handler{}).GetConfig},
		{"updateConfig", (Handler{}).UpdateConfig},
		{"clearConfig", (Handler{}).ClearConfig},
		{"zones", (Handler{}).ListZones},
		{"domains", (Handler{}).ListManagedDomains},
		{"updateDomain", (Handler{}).UpdateManagedDomain},
		{"records", (Handler{}).ListRecords},
		{"update", (Handler{}).UpdateRecord},
		{"create", (Handler{}).CreateRecord},
		{"delete", (Handler{}).DeleteRecord},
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
	router, gateway, configs, provider, token := newTestDNSRouter(t)

	t.Run("GET PUT DELETE /api/dns/config manage project DNS token", func(t *testing.T) {
		getRec := performDNSRequest(router, http.MethodGet, "/api/dns/config?project_id=proj-1", token, "")
		if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), `"configured":true`) || !strings.Contains(getRec.Body.String(), `"provider":"cloudflare"`) || !strings.Contains(getRec.Body.String(), `"api_token":"cf-token"`) {
			t.Fatalf("GET /api/dns/config status=%d body=%s", getRec.Code, getRec.Body.String())
		}

		badRec := performDNSRequest(router, http.MethodPut, "/api/dns/config?project_id=proj-1", token, "{bad")
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("PUT bad json status=%d, want 400", badRec.Code)
		}
		emptyRec := performDNSRequest(router, http.MethodPut, "/api/dns/config?project_id=proj-1", token, `{"api_token":"  "}`)
		if emptyRec.Code != http.StatusBadRequest {
			t.Fatalf("PUT blank token status=%d, want 400", emptyRec.Code)
		}

		gateway.acmeProfile = "dns"
		putRec := performDNSRequest(router, http.MethodPut, "/api/dns/config?project_id=proj-1", token, `{"api_token":"cf-updated-token"}`)
		if putRec.Code != http.StatusOK || !strings.Contains(putRec.Body.String(), `"gateway_uses_dns01":true`) || !strings.Contains(putRec.Body.String(), `"api_token":"cf-updated-token"`) {
			t.Fatalf("PUT /api/dns/config status=%d body=%s", putRec.Code, putRec.Body.String())
		}

		conflictRec := performDNSRequest(router, http.MethodDelete, "/api/dns/config?project_id=proj-1", token, "")
		if conflictRec.Code != http.StatusConflict || !strings.Contains(conflictRec.Body.String(), "dns_token_in_use_by_gateway") {
			t.Fatalf("DELETE in-use status=%d body=%s", conflictRec.Code, conflictRec.Body.String())
		}

		gateway.acmeProfile = "http"
		delRec := performDNSRequest(router, http.MethodDelete, "/api/dns/config?project_id=proj-1", token, "")
		if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"configured":false`) || strings.Contains(delRec.Body.String(), "cf-updated-token") {
			t.Fatalf("DELETE /api/dns/config status=%d body=%s", delRec.Code, delRec.Body.String())
		}
		configs.token = "cf-token"
	})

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
		} else {
			first := items[0].(map[string]any)
			if first["status"] != "active" || first["account_id"] != "acct-1" || first["updated_at"] == "" {
				t.Fatalf("expected status, account_id and updated_at in zone resp: %#v", first)
			}
		}
	})

	t.Run("GET /api/dns/domain and PUT /api/dns/domain/:zone_id manage enabled whitelist", func(t *testing.T) {
		rec := performDNSRequest(router, http.MethodGet, "/api/dns/domain?project_id=proj-1", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("domains status=%d body=%s", rec.Code, rec.Body.String())
		}
		var listPayload struct {
			Items []struct {
				Id        string `json:"id"`
				Name      string `json:"name"`
				Status    string `json:"status"`
				AccountId string `json:"account_id"`
				UpdatedAt string `json:"updated_at"`
				Enabled   bool   `json:"enabled"`
				Available bool   `json:"available"`
			} `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &listPayload); err != nil || len(listPayload.Items) != 1 || !listPayload.Items[0].Enabled || !listPayload.Items[0].Available || listPayload.Items[0].UpdatedAt == "" {
			t.Fatalf("domains payload=%s err=%v", rec.Body.String(), err)
		}

		// Bad JSON and missing enabled -> 400.
		if bad := performDNSRequest(router, http.MethodPut, "/api/dns/domain/"+testZoneIdTwo+"?project_id=proj-1", token, "{bad"); bad.Code != http.StatusBadRequest {
			t.Fatalf("bad json status=%d, want 400", bad.Code)
		}
		if missing := performDNSRequest(router, http.MethodPut, "/api/dns/domain/"+testZoneIdTwo+"?project_id=proj-1", token, `{}`); missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), "enabled is required") {
			t.Fatalf("missing enabled status=%d body=%s", missing.Code, missing.Body.String())
		}

		// Enable second zone -> 200.
		en := performDNSRequest(router, http.MethodPut, "/api/dns/domain/"+testZoneIdTwo+"?project_id=proj-1", token, `{"enabled":true}`)
		if en.Code != http.StatusOK || !strings.Contains(en.Body.String(), `"enabled":true`) {
			t.Fatalf("enable status=%d body=%s", en.Code, en.Body.String())
		}
		// Disable second zone preserving explicit false -> 200.
		dis := performDNSRequest(router, http.MethodPut, "/api/dns/domain/"+testZoneIdTwo+"?project_id=proj-1", token, `{"enabled":false}`)
		if dis.Code != http.StatusOK || !strings.Contains(dis.Body.String(), `"enabled":false`) {
			t.Fatalf("disable status=%d body=%s", dis.Code, dis.Body.String())
		}

		// Accessing disabled zone returns 400 dns_zone_not_enabled.
		denied := performDNSRequest(router, http.MethodGet, "/api/dns/zone/"+testZoneIdTwo+"/record?project_id=proj-1", token, "")
		if denied.Code != http.StatusBadRequest || !strings.Contains(denied.Body.String(), "dns_zone_not_enabled") {
			t.Fatalf("disabled zone record list status=%d body=%s", denied.Code, denied.Body.String())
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
		configs.token = ""
		rec = performDNSRequest(router, http.MethodGet, "/api/dns/zone?project_id=proj-1", token, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "dns_not_configured") {
			t.Fatalf("dns_not_configured status=%d body=%s", rec.Code, rec.Body.String())
		}
		configs.token = "cf-token"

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

func newTestDNSRouter(t *testing.T) (*gin.Engine, *handlerGatewayReader, *handlerConfigStore, *handlerDNSProvider, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokenSvc := jwt.NewTokenService(testJWTSecret)
	token, err := tokenSvc.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokenSvc, logger, ""))
	gateway := &handlerGatewayReader{}
	configs := &handlerConfigStore{token: "cf-token"}
	provider := &handlerDNSProvider{
		record: dnsdto.Record{Id: testRecordId, Name: "api.example.test", Type: "A", Content: "192.0.2.1", TTL: 300, Proxiable: true},
	}
	zones := &handlerZoneStore{enabled: map[string]model.ProjectDNSZone{
		testZoneId: {ProjectId: "proj-1", ZoneId: testZoneId, ZoneName: "example.test"},
	}}
	svc := dnssvc.New(handlerProjectReader{}, gateway, configs, zones, provider)
	h := New(svc, auth)

	router := gin.New()
	router.GET("/api/dns/config", h.GetConfig)
	router.PUT("/api/dns/config", h.UpdateConfig)
	router.DELETE("/api/dns/config", h.ClearConfig)
	router.GET("/api/dns/zone", h.ListZones)
	router.GET("/api/dns/domain", h.ListManagedDomains)
	router.PUT("/api/dns/domain/:zone_id", h.UpdateManagedDomain)
	router.GET("/api/dns/zone/:zone_id/record", h.ListRecords)
	router.POST("/api/dns/zone/:zone_id/record", h.CreateRecord)
	router.PUT("/api/dns/zone/:zone_id/record/:record_id", h.UpdateRecord)
	router.DELETE("/api/dns/zone/:zone_id/record/:record_id", h.DeleteRecord)
	return router, gateway, configs, provider, token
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
	acmeProfile string
}

func (g *handlerGatewayReader) GatewayConfigByProject(_ context.Context, projectId string) (model.GatewayConfig, error) {
	return model.GatewayConfig{ApplicationId: projectId, AcmeProfile: g.acmeProfile}, nil
}

type handlerConfigStore struct {
	token string
}

func (c *handlerConfigStore) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	if strings.TrimSpace(c.token) == "" {
		return model.ProjectDNSConfig{}, repository.ErrNotFound
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: c.token}, nil
}

func (c *handlerConfigStore) UpsertDNSConfig(_ context.Context, cfg model.ProjectDNSConfig) error {
	c.token = cfg.ApiToken
	return nil
}

func (c *handlerConfigStore) DeleteDNSConfig(_ context.Context, _ string) error {
	c.token = ""
	return nil
}

type handlerZoneStore struct {
	enabled map[string]model.ProjectDNSZone
}

func (z *handlerZoneStore) ListEnabledZones(_ context.Context, projectId string) ([]model.ProjectDNSZone, error) {
	items := make([]model.ProjectDNSZone, 0, len(z.enabled))
	for _, item := range z.enabled {
		if item.ProjectId == projectId {
			items = append(items, item)
		}
	}
	return items, nil
}

func (z *handlerZoneStore) HasEnabledZone(_ context.Context, projectId, zoneId string) (bool, error) {
	item, ok := z.enabled[zoneId]
	return ok && item.ProjectId == projectId, nil
}

func (z *handlerZoneStore) EnableZone(_ context.Context, projectId, zoneId, zoneName string) error {
	z.enabled[zoneId] = model.ProjectDNSZone{ProjectId: projectId, ZoneId: zoneId, ZoneName: zoneName}
	return nil
}

func (z *handlerZoneStore) DisableZone(_ context.Context, _, zoneId string) error {
	delete(z.enabled, zoneId)
	return nil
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
	return []dnsdto.Zone{{Id: testZoneId, Name: "example.test", Status: "active", AccountId: "acct-1", UpdatedAt: time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC)}}, nil
}

func (p *handlerDNSProvider) Zone(_ context.Context, _, zoneId string) (dnsdto.Zone, error) {
	return dnsdto.Zone{Id: zoneId, Name: "two.example.test", Status: "active", AccountId: "acct-2", UpdatedAt: time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC)}, nil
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
