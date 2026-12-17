package projecthandler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	projectsvc "github.com/leoninew/pomelo-orbit/internal/application/project/usecase"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	handoversvc "github.com/leoninew/pomelo-orbit/internal/application/project_handover/usecase"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type handlerAuthStore struct{ repository.UserStore }

func (handlerAuthStore) UserById(_ context.Context, id string) (model.User, error) {
	if id == "user-1" || id == "user-2" {
		return model.User{Id: id, Username: id, Status: "enabled"}, nil
	}
	return model.User{}, repository.ErrNotFound
}
func (handlerAuthStore) UserRoles(context.Context, string) ([]string, error)       { return nil, nil }
func (handlerAuthStore) UserPermissions(context.Context, string) ([]string, error) { return nil, nil }

type handlerProjectStore struct {
	repository.ProjectStore
	projects   map[string]model.Project
	members    map[string][]model.User
	loadCalls  int
	listErr    error
	membersErr error
}

func (s *handlerProjectStore) Project(_ context.Context, id string) (model.Project, error) {
	s.loadCalls++
	if p, ok := s.projects[id]; ok {
		return p, nil
	}
	return model.Project{}, repository.ErrNotFound
}
func (s *handlerProjectStore) ProjectByCode(_ context.Context, code string) (model.Project, error) {
	for _, p := range s.projects {
		if p.Code == code {
			return p, nil
		}
	}
	return model.Project{}, repository.ErrNotFound
}
func (s *handlerProjectStore) IsProjectMember(_ context.Context, projectId string, userId string) (bool, error) {
	for _, u := range s.members[projectId] {
		if u.Id == userId {
			return true, nil
		}
	}
	return false, nil
}
func (s *handlerProjectStore) ListProjectsByMember(_ context.Context, _ string) ([]model.Project, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	out := make([]model.Project, 0, len(s.projects))
	for _, p := range s.projects {
		out = append(out, p)
	}
	return out, nil
}
func (s *handlerProjectStore) ListActiveProjectsByMember(_ context.Context, _ string) ([]model.Project, error) {
	out := make([]model.Project, 0, len(s.projects))
	for _, p := range s.projects {
		if p.IsActive {
			out = append(out, p)
		}
	}
	return out, nil
}
func (s *handlerProjectStore) CreateProject(_ context.Context, p model.Project, userId string) error {
	s.projects[p.Id] = p
	s.members[p.Id] = []model.User{{Id: userId, Username: userId}}
	return nil
}
func (s *handlerProjectStore) UpdateProject(_ context.Context, p model.Project) error {
	existing := s.projects[p.Id]
	existing.Name = p.Name
	s.projects[p.Id] = existing
	return nil
}
func (s *handlerProjectStore) ProjectMembers(_ context.Context, projectId string) ([]model.User, error) {
	if s.membersErr != nil {
		return nil, s.membersErr
	}
	return s.members[projectId], nil
}
func (s *handlerProjectStore) AddProjectMember(_ context.Context, projectId string, userId string) error {
	s.members[projectId] = append(s.members[projectId], model.User{Id: userId, Username: userId})
	return nil
}
func (s *handlerProjectStore) RemoveProjectMember(_ context.Context, projectId string, userId string) error {
	next := make([]model.User, 0, len(s.members[projectId]))
	for _, m := range s.members[projectId] {
		if m.Id != userId {
			next = append(next, m)
		}
	}
	s.members[projectId] = next
	return nil
}

type stubHandoverEnv struct{}

func (stubHandoverEnv) TargetDefinitionForUser(context.Context, string, string) (environmentdto.TargetDefinition, error) {
	return environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
		Accesses: []environmentdto.AccessDefinition{{Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}},
	}, nil
}
func (stubHandoverEnv) SaveTargetDefinitionForHandover(_ context.Context, _ string, _ string, d environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error) {
	return d, nil
}

type stubHandoverApps struct{}

func (stubHandoverApps) ListApplications(context.Context, string, string, int, int, string, string) (repository.Page[model.Application], error) {
	return repository.Page[model.Application]{}, nil
}
func (stubHandoverApps) ApplicationDefinitionForUser(context.Context, string, string, string) (applicationdto.ApplicationDefinition, error) {
	return applicationdto.ApplicationDefinition{}, nil
}
func (stubHandoverApps) CreateApplicationFromDefinition(_ context.Context, _ string, _ string, d applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error) {
	return d, nil
}
func (stubHandoverApps) RemoveApplication(context.Context, string, string, string) error { return nil }

type stubHandoverSvcs struct{}

func (stubHandoverSvcs) ListServices(context.Context, string, servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error) {
	return repository.Page[servicedto.ServiceView]{}, nil
}
func (stubHandoverSvcs) ServiceDefinitionForUser(context.Context, string, string, string) (servicedto.ServiceDefinition, error) {
	return servicedto.ServiceDefinition{}, nil
}
func (stubHandoverSvcs) CreateServiceFromDefinition(_ context.Context, _ string, _ string, d servicedto.ServiceDefinition) (servicedto.ServiceView, error) {
	return servicedto.ServiceView{Service: d.Service}, nil
}
func (stubHandoverSvcs) RemoveService(context.Context, string, string, string) error { return nil }

type stubHandoverRoutes struct{}

func (stubHandoverRoutes) ListAllRoutes(context.Context, string, string) ([]model.Route, error) {
	return nil, nil
}
func (stubHandoverRoutes) CreateRouteFromDefinition(context.Context, string, string, routedto.RouteDefinitionInput) (model.Route, error) {
	return model.Route{}, nil
}
func (stubHandoverRoutes) RemoveRoute(context.Context, string, string, string) error { return nil }

type stubHandoverGateways struct{}

func (stubHandoverGateways) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	return repository.Page[gatewaydto.GatewayView]{}, nil
}
func (stubHandoverGateways) GatewayDefinitionForUser(context.Context, string, string, string) (gatewaydto.GatewayDefinition, error) {
	return gatewaydto.GatewayDefinition{}, nil
}
func (stubHandoverGateways) CreateGatewayFromDefinition(_ context.Context, _ string, _ string, d gatewaydto.GatewayDefinition) (gatewaydto.GatewayDefinition, error) {
	return d, nil
}
func (stubHandoverGateways) RemoveGateway(context.Context, string, string, string) error { return nil }

type stubHandoverNoop struct{}

func (stubHandoverNoop) EnsureNoCDConfigurationReferences(context.Context, string, string) error {
	return nil
}
func (stubHandoverNoop) ClearProjectDeploymentHistory(context.Context, string, string) error {
	return nil
}

func newTestProjectRouter(t *testing.T) (*gin.Engine, *handlerProjectStore, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	store := &handlerProjectStore{
		projects: map[string]model.Project{
			"proj-1": {Id: "proj-1", Name: "Demo", Code: "demo", IsActive: true, CreatedAt: now, UpdatedAt: now},
		},
		members: map[string][]model.User{
			"proj-1": {{Id: "user-1", Username: "user-1"}},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokens, logger, ""))
	svc := projectsvc.New(store, handlerAuthStore{})
	handover := handoversvc.New(svc, stubHandoverEnv{}, stubHandoverApps{}, stubHandoverSvcs{}, stubHandoverRoutes{}, stubHandoverGateways{}, stubHandoverNoop{}, stubHandoverNoop{}, stubHandoverNoop{}, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	h := New(logger, svc, auth).WithHandover(handover)

	router := gin.New()
	router.GET("/api/project", h.ListProjects)
	router.POST("/api/project", h.CreateProject)
	router.GET("/api/project/:project_id", h.GetProject)
	router.PUT("/api/project/:project_id", h.UpdateProject)
	router.GET("/api/project/:project_id/member", h.ListProjectMembers)
	router.POST("/api/project/:project_id/member", h.AddProjectMember)
	router.DELETE("/api/project/:project_id/member/:user_id", h.RemoveProjectMember)
	router.GET("/api/project/:project_id/handover", h.ExportHandover)
	router.POST("/api/project/handover", h.ImportHandover)
	router.POST("/api/project/:project_id/handover", h.ImportHandover)
	return router, store, token
}

func TestProjectHandlerCRUDAndLastMemberProtection(t *testing.T) {
	router, _, token := newTestProjectRouter(t)

	doJSON := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	if rec := doJSON(http.MethodGet, "/api/project", ""); rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, "/api/project", `{"name":"Second","code":"second"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPut, "/api/project/proj-1", `{"name":"Demo Renamed"}`); rec.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Removing last member returns 400
	if rec := doJSON(http.MethodDelete, "/api/project/proj-1/member/user-1", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("remove last member status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}
	// Add second member, then remove works
	if rec := doJSON(http.MethodPost, "/api/project/proj-1/member", `{"user_id":"user-2"}`); rec.Code != http.StatusOK {
		t.Fatalf("add member status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodDelete, "/api/project/proj-1/member/user-2", ""); rec.Code != http.StatusOK {
		t.Fatalf("remove member status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandoverHandlerExportSingleLoadImportRouteModeAndMaxBytes(t *testing.T) {
	router, store, token := newTestProjectRouter(t)

	// 1. ExportHandover calls Project load only ONCE and sets filename from project.Code
	store.loadCalls = 0
	req := httptest.NewRequest(http.MethodGet, "/api/project/proj-1/handover", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if store.loadCalls != 1 {
		t.Fatalf("ExportHandover Project load count = %d, want 1", store.loadCalls)
	}
	if disp := rec.Header().Get("Content-Disposition"); !strings.Contains(disp, `demo.orbit-project-handover.json`) {
		t.Fatalf("Content-Disposition = %q", disp)
	}

	buildMultipart := func(t *testing.T, fields map[string]string, content []byte) (*bytes.Buffer, string) {
		t.Helper()
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		for k, v := range fields {
			if err := writer.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		part, err := writer.CreateFormFile("file", "handover.json")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return &buf, writer.FormDataContentType()
	}

	pkgDoc, err := handoverdto.Encode(handoverdto.Package{
		Format:  handoverdto.Format,
		Version: handoverdto.FormatVersion,
		Project: projectdto.ProjectDefinition{Name: "Imported", Code: "imported", IsActive: true},
		Environment: environmentdto.TargetDefinition{
			Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Route / mode mismatch: /api/project/handover rejects mode=replace
	body, ct := buildMultipart(t, map[string]string{"mode": "replace"}, pkgDoc)
	req = httptest.NewRequest(http.MethodPost, "/api/project/handover", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("/api/project/handover with mode=replace status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}

	// 3. Route / mode mismatch: /api/project/:project_id/handover rejects mode=new
	body, ct = buildMultipart(t, map[string]string{"mode": "new", "name": "N", "code": "n"}, pkgDoc)
	req = httptest.NewRequest(http.MethodPost, "/api/project/proj-1/handover", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("/api/project/proj-1/handover with mode=new status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}

	// 4. Valid import on /api/project/handover with mode=new succeeds
	body, ct = buildMultipart(t, map[string]string{"mode": "new", "name": "Imported", "code": "imported"}, pkgDoc)
	req = httptest.NewRequest(http.MethodPost, "/api/project/handover", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var imported map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &imported); err != nil || imported["code"] != "imported" {
		t.Fatalf("imported response = %s err=%v", rec.Body.String(), err)
	}

	// 5. Oversized upload triggers *http.MaxBytesError -> 413 Request Entity Too Large
	origLimit := maxHandoverDocumentBytes
	maxHandoverDocumentBytes = 64
	t.Cleanup(func() { maxHandoverDocumentBytes = origLimit })
	body, ct = buildMultipart(t, map[string]string{"mode": "new", "name": "Big", "code": "big"}, bytes.Repeat([]byte("a"), 256))
	req = httptest.NewRequest(http.MethodPost, "/api/project/handover", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized import status=%d want 413 body=%s", rec.Code, rec.Body.String())
	}
}
