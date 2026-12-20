package projectinitializationhandler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	initdto "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/dto"
	projectinitializationsvc "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	environmentv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/environment"
	initv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/project_initialization"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestSaveEnvironmentInputPreservesPolicyPresence(t *testing.T) {
	stable, empty := model.EnvironmentHostIdentityPolicyStable, ""
	for _, policy := range []*string{nil, &stable, &empty} {
		input := saveEnvironmentInput(&initv1.ProjectInitializationEnvironmentReq{
			TargetType:    model.EnvironmentTargetTypeSSH,
			Platform:      model.EnvironmentPlatformLinux,
			WorkspaceRoot: "/srv/orbit",
			AccessName:    "ssh-primary",
			Ssh:           &environmentv1.EnvironmentSSHAccessReq{Host: "10.0.0.1", Port: 22, Username: "orbit", HostIdentityPolicy: policy},
		})
		if input.SSH == nil || input.SSH.HostIdentityPolicy != policy || input.Platform != model.EnvironmentPlatformLinux || input.WorkspaceRoot != "/srv/orbit" || input.AccessName != "ssh-primary" {
			t.Fatalf("policy presence lost: %+v", input)
		}
	}
}

func TestInitializationResponseMapsLocalWorkspaceAndDefaults(t *testing.T) {
	revision := int64(1)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	nodeId := "node-a"
	activeId := "acc-local"
	view := initdto.StatusView{
		Status: initdto.StatusNeedsGateway,
		Defaults: initdto.Defaults{
			LocalWorkspaceRoot: "/srv/orbit", Image: "traefik:3.6", RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl,
			RestReadyTimeoutSeconds: 20, InternalDomain: "lvh.me", DefaultEntrypoint: "web", TLSMode: "none",
			LocalNodeId: nodeId, LocalPlatform: "windows", LocalHost: "orbit-host", LocalUsername: "orbit",
		},
		Environment: &environmentdto.View{
			Id: "environment-1", Platform: model.EnvironmentPlatformWindows, WorkspaceRoot: "/srv/orbit",
			TargetRevision: 1, CurrentNodeId: nodeId, ActiveAccessId: &activeId,
			Accesses: []environmentdto.AccessView{{
				Id: activeId, EnvironmentId: "environment-1", Name: "local", TargetType: model.EnvironmentTargetTypeLocal,
				LocalNodeId: &nodeId, TargetMayBeShared: true, IsActiveOnNode: true, CanActivateOnNode: true,
				Revision: 1, LastProbeRevision: &revision, LastProbeStatus: &probeStatus,
			}},
		},
	}
	resp := initializationResponse(view)
	if resp.Status != initdto.StatusNeedsGateway || resp.Defaults == nil || resp.Defaults.LocalWorkspaceRoot != "/srv/orbit" || resp.Defaults.Image != "traefik:3.6" {
		t.Fatalf("defaults response = %#v", resp)
	}
	if resp.Defaults.LocalNodeId != nodeId || resp.Defaults.LocalPlatform != "windows" || resp.Defaults.LocalHost != "orbit-host" || resp.Defaults.LocalUsername != "orbit" {
		t.Fatalf("local display defaults = %#v", resp.Defaults)
	}
	if resp.Environment == nil || resp.Environment.WorkspaceRoot != "/srv/orbit" || len(resp.Environment.Accesses) != 1 || !resp.Environment.Accesses[0].TargetMayBeShared {
		t.Fatalf("environment snapshot = %#v", resp.Environment)
	}
	if resp.Gateway != nil {
		t.Fatalf("gateway snapshot = %#v", resp.Gateway)
	}
}

func TestInitializationResponseMapsSSHTarget(t *testing.T) {
	activeId := "acc-ssh"
	view := initdto.StatusView{
		Status: initdto.StatusNeedsGateway,
		Environment: &environmentdto.View{
			Id: "environment-1", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
			TargetRevision: 1, ActiveAccessId: &activeId,
			Accesses: []environmentdto.AccessView{{
				Id: activeId, EnvironmentId: "environment-1", Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH,
				IsActiveOnNode: true, CanActivateOnNode: true, Revision: 1,
				SSH: &environmentdto.SSHAccessView{
					Host: "192.0.2.10", Port: 22, Username: "deploy",
					HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable,
				},
			}},
		},
	}
	resp := initializationResponse(view)
	if resp.Environment == nil || resp.Environment.WorkspaceRoot != "/srv/orbit" || len(resp.Environment.Accesses) != 1 {
		t.Fatalf("ssh snapshot = %#v", resp.Environment)
	}
	access := resp.Environment.Accesses[0]
	if access.Ssh == nil || access.Ssh.Host != "192.0.2.10" || access.Ssh.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable {
		t.Fatalf("ssh access = %#v", access)
	}
}

func TestInitializationResponseMapsReadyGateway(t *testing.T) {
	projectId := "project-1"
	service := model.Service{Status: "stopped"}
	view := initdto.StatusView{
		Status:   initdto.StatusReady,
		Defaults: initdto.Defaults{Image: "traefik:3.6"},
		Gateway: &gatewaydto.GatewayView{
			Application: model.Application{Id: "gateway-1", ProjectId: &projectId, Code: "traefik", Name: "Traefik"},
			Config:      model.GatewayConfig{RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl, InternalDomain: "lvh.me"},
			Service:     &service,
		},
	}
	resp := initializationResponse(view)
	if resp.Status != initdto.StatusReady || resp.Gateway == nil || resp.Gateway.Id != "gateway-1" || resp.Gateway.ServiceStatus != "stopped" {
		t.Fatalf("ready response = %#v", resp)
	}
}

type initHandlerAuthStore struct{ repository.UserStore }

func (initHandlerAuthStore) UserById(context.Context, string) (model.User, error) {
	return model.User{Id: "user-1", Username: "alice", Status: "enabled"}, nil
}
func (initHandlerAuthStore) UserRoles(context.Context, string) ([]string, error) { return nil, nil }
func (initHandlerAuthStore) UserPermissions(context.Context, string) ([]string, error) {
	return nil, nil
}

type initHandlerProjectSvc struct{}

func (initHandlerProjectSvc) LoadForUser(context.Context, string, string) (model.Project, error) {
	return model.Project{Id: "proj-1", Code: "demo", Name: "Demo"}, nil
}

type initHandlerEnvSvc struct {
	view *environmentdto.View
}

func (s *initHandlerEnvSvc) EnvironmentForUser(context.Context, string, string) (environmentdto.View, error) {
	if s.view == nil {
		return environmentdto.View{}, apperror.New(apperror.KindNotFound, "not found")
	}
	return *s.view, nil
}
func (s *initHandlerEnvSvc) SaveInitialization(_ context.Context, _ string, projectId string, input environmentdto.InitializationInput) (environmentdto.View, error) {
	v := environmentdto.View{Id: "env-1", ProjectId: projectId, Platform: input.Platform, WorkspaceRoot: input.WorkspaceRoot}
	s.view = &v
	return v, nil
}
func (s *initHandlerEnvSvc) PrepareSSHInitialization(_ context.Context, _ string, projectId string, input environmentdto.InitializationInput) (environmentdto.SSHCommandView, error) {
	v, _ := s.SaveInitialization(context.Background(), "", projectId, input)
	return environmentdto.SSHCommandView{Environment: v, PublicKey: "ssh-ed25519 AAAA", KeyCreatedAt: time.Now().UTC(), SourceHost: "orbit"}, nil
}
func (s *initHandlerEnvSvc) ProbeForUser(context.Context, string, string, string) (environmentdto.View, error) {
	return *s.view, nil
}

type initHandlerGatewaySvc struct {
	item *gatewaydto.GatewayView
}

func (s *initHandlerGatewaySvc) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	if s.item == nil {
		return repository.Page[gatewaydto.GatewayView]{}, nil
	}
	return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{*s.item}, Total: 1}, nil
}
func (s *initHandlerGatewaySvc) CreateGateway(_ context.Context, _, projectId string, input gatewaydto.GatewayCreateInput) (gatewaydto.GatewayView, error) {
	svc := model.Service{Id: "svc-1", Code: input.Code + "-default", Status: "stopped"}
	v := gatewaydto.GatewayView{
		Application: model.Application{Id: "gw-1", ProjectId: &projectId, Code: input.Code, Name: input.Name},
		Config:      model.GatewayConfig{ApplicationId: "gw-1", RestApiUrl: input.RestApiUrl, RestApiHostUrl: input.RestApiHostUrl, InternalDomain: input.InternalDomain},
		Service:     &svc,
	}
	s.item = &v
	return v, nil
}

func TestInitializationHandlerEndpointsAndReadyConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(initHandlerAuthStore{}, nil, tokens, logger, ""))
	svc := projectinitializationsvc.New(
		initHandlerProjectSvc{},
		&initHandlerEnvSvc{},
		&initHandlerGatewaySvc{},
		config.ProjectInitializationConfig{
			Environment: config.ProjectInitializationEnvironmentConfig{LocalWorkspaceRoot: "~/.pomelo-orbit"},
			Gateway:     config.ProjectInitializationGatewayConfig{Image: "traefik:3.6", DNSApiToken: "secret-dns-token"},
		},
		environmentdto.LocalDisplaySnapshot{Platform: "linux"},
	)
	h := New(logger, svc, auth)
	router := gin.New()
	router.GET("/api/project-initialization", h.GetStatus)
	router.PUT("/api/project-initialization/environment", h.SaveEnvironment)
	router.POST("/api/project-initialization/ssh-command", h.PrepareSSHEnvironment)
	router.POST("/api/project-initialization/probe", h.ProbeEnvironment)
	router.POST("/api/project-initialization/gateway", h.CreateGateway)

	call := func(method, target, body, tok string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated -> 401
	if rec := call(http.MethodGet, "/api/project-initialization?project_id=proj-1", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d want 401", rec.Code)
	}
	// Bad JSON -> 400
	if rec := call(http.MethodPut, "/api/project-initialization/environment?project_id=proj-1", "{bad", token); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json status=%d want 400", rec.Code)
	}
	// Save environment -> 200 needs_gateway (must advertise has_default_dns_api_token without plaintext)
	saveRec := call(http.MethodPut, "/api/project-initialization/environment?project_id=proj-1", `{"target_type":"local","platform":"linux","workspace_root":"/srv/orbit"}`, token)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save env status=%d body=%s", saveRec.Code, saveRec.Body.String())
	}
	if strings.Contains(saveRec.Body.String(), "secret-dns-token") || !strings.Contains(saveRec.Body.String(), `"has_default_dns_api_token":true`) {
		t.Fatalf("needs_gateway response invalid secret minimization: %s", saveRec.Body.String())
	}
	// Probe -> 200
	if rec := call(http.MethodPost, "/api/project-initialization/probe?project_id=proj-1", "", token); rec.Code != http.StatusOK {
		t.Fatalf("probe status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Create gateway -> 201 ready and must NOT return plaintext dns_api_token in defaults
	rec := call(http.MethodPost, "/api/project-initialization/gateway?project_id=proj-1", `{"image":"traefik:3.6","rest_api_url":"http://traefik:8080","rest_api_host_url":"http://127.0.0.1:8080","rest_ready_timeout_seconds":20,"internal_domain":"lvh.me","default_entrypoint":"web","tls_mode":"none"}`, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create gateway status=%d body=%s", rec.Code, rec.Body.String())
	}
	var readyPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &readyPayload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.Body.String(), "secret-dns-token") {
		t.Fatalf("ready response leaked dns_api_token: %s", rec.Body.String())
	}
	// Repeat SSH prepare and CreateGateway on ready project -> 409 Conflict
	if rec := call(http.MethodPost, "/api/project-initialization/ssh-command?project_id=proj-1", `{"target_type":"ssh","platform":"linux","workspace_root":"/srv/orbit","ssh":{"host":"10.0.0.1","port":22,"username":"orbit"}}`, token); rec.Code != http.StatusConflict {
		t.Fatalf("ssh prepare after ready status=%d want 409 body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/project-initialization/gateway?project_id=proj-1", `{"image":"traefik:3.6"}`, token); rec.Code != http.StatusConflict {
		t.Fatalf("create gateway after ready status=%d want 409 body=%s", rec.Code, rec.Body.String())
	}
}
