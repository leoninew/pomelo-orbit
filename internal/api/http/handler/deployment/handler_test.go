package deploymenthandler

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
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	deploymentsvc "github.com/leoninew/pomelo-orbit/internal/application/deployment/usecase"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/executionlog"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type deploymentHandlerAuthStore struct{ repository.UserStore }

func (deploymentHandlerAuthStore) UserById(context.Context, string) (model.User, error) {
	return model.User{Id: "user-1", Status: "enabled"}, nil
}
func (deploymentHandlerAuthStore) UserRoles(context.Context, string) ([]string, error) {
	return nil, nil
}
func (deploymentHandlerAuthStore) UserPermissions(context.Context, string) ([]string, error) {
	return nil, nil
}

type deploymentHandlerProjectStore struct{ repository.ProjectReader }

func (deploymentHandlerProjectStore) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project-1"}, nil
}
func (deploymentHandlerProjectStore) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type deploymentHandlerDeploymentStore struct {
	repository.DeploymentStore
	items      []model.Deployment
	deployment model.Deployment
	getErr     error
	deleteErr  error
	cancelOK   bool
	cancelErr  error
}

func (s *deploymentHandlerDeploymentStore) ListDeployments(_ context.Context, _ string, _ string, _ string, _ string, _ *time.Time, _ *time.Time, page int, perPage int) (repository.Page[model.Deployment], error) {
	return repository.Page[model.Deployment]{Items: s.items, Total: len(s.items), Page: page, PerPage: perPage}, nil
}
func (s *deploymentHandlerDeploymentStore) Deployment(context.Context, string, string) (model.Deployment, error) {
	if s.getErr != nil {
		return model.Deployment{}, s.getErr
	}
	return s.deployment, nil
}
func (s *deploymentHandlerDeploymentStore) DeleteDeployment(context.Context, string, string) error {
	return s.deleteErr
}
func (s *deploymentHandlerDeploymentStore) CancelDeployment(context.Context, string, string) (bool, error) {
	if s.cancelErr != nil {
		return false, s.cancelErr
	}
	if s.cancelOK {
		s.deployment.Status = status.WorkStatusCanceled
	}
	return s.cancelOK, nil
}

func newTestDeploymentHandler(t *testing.T, depStore *deploymentHandlerDeploymentStore) (Handler, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	authenticator := security.New(logger, authsvc.New(deploymentHandlerAuthStore{}, nil, tokens, logger, ""))
	service := deploymentsvc.NewCommandService(
		deploymentHandlerProjectStore{},
		nil,
		nil,
		depStore,
		nil,
		logger,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	return New(logger, service, authenticator), token
}

func performHandlerRequest(router *gin.Engine, method, target, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestDeploymentHandlerListGetDeleteCancelAndValidation(t *testing.T) {
	projectId := "project-1"
	dep := model.Deployment{
		Id:              "dep-1",
		ProjectId:       &projectId,
		ApplicationName: "Alpha",
		OperationType:   "deploy",
		TriggerType:     "manual",
		Status:          status.WorkStatusRanToCompletion,
		StartedAt:       time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC),
	}
	depStore := &deploymentHandlerDeploymentStore{items: []model.Deployment{dep}, deployment: dep, cancelOK: true}
	handler, token := newTestDeploymentHandler(t, depStore)

	router := gin.New()
	router.GET("/api/deployment", handler.ListDeployments)
	router.GET("/api/deployment/:deployment_id", handler.GetDeployment)
	router.DELETE("/api/deployment/:deployment_id", handler.DeleteDeployment)
	router.POST("/api/deployment/:deployment_id/cancel", handler.CancelDeployment)
	router.POST("/api/service/:service_id/deploy", handler.DeployService)
	router.POST("/api/service/:service_id/preview", handler.PreviewService)
	router.POST("/api/version/:version_id/preview", handler.PreviewVersion)

	if rec := performHandlerRequest(router, http.MethodGet, "/api/deployment?project_id=project-1", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	rec := performHandlerRequest(router, http.MethodGet, "/api/deployment?project_id=project-1&page=1&per_page=10", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("ListDeployments status = %d body=%s", rec.Code, rec.Body.String())
	}
	var listResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if items, _ := listResp["items"].([]any); len(items) != 1 {
		t.Fatalf("list items = %v", listResp)
	}

	rec = performHandlerRequest(router, http.MethodGet, "/api/deployment/dep-1?project_id=project-1", "", token)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"created_at"`) {
		t.Fatalf("GetDeployment status=%d body=%s", rec.Code, rec.Body.String())
	}

	depStore.getErr = repository.ErrNotFound
	rec = performHandlerRequest(router, http.MethodGet, "/api/deployment/missing?project_id=project-1", "", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GetDeployment missing status = %d, want 404", rec.Code)
	}
	depStore.getErr = nil

	depStore.deleteErr = repository.ErrReferenced
	rec = performHandlerRequest(router, http.MethodDelete, "/api/deployment/dep-1?project_id=project-1", "", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("DeleteDeployment referenced status = %d, want 409", rec.Code)
	}

	depStore.deleteErr = nil
	rec = performHandlerRequest(router, http.MethodDelete, "/api/deployment/dep-1?project_id=project-1", "", token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DeleteDeployment status = %d, want 204 body=%s", rec.Code, rec.Body.String())
	}

	depStore.deployment.Status = status.WorkStatusRunning
	rec = performHandlerRequest(router, http.MethodPost, "/api/deployment/dep-1/cancel?project_id=project-1", "{", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("CancelDeployment invalid JSON status = %d, want 400", rec.Code)
	}
	rec = performHandlerRequest(router, http.MethodPost, "/api/deployment/dep-1/cancel?project_id=project-1", "{}", token)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canceled"`) {
		t.Fatalf("CancelDeployment status=%d body=%s", rec.Code, rec.Body.String())
	}

	for _, target := range []string{
		"/api/service/svc-1/deploy?project_id=project-1",
		"/api/service/svc-1/preview?project_id=project-1",
		"/api/version/ver-1/preview?project_id=project-1",
	} {
		rec = performHandlerRequest(router, http.MethodPost, target, "{", token)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST %s invalid JSON status = %d, want 400", target, rec.Code)
		}
	}
}

type sseAppStore struct{ repository.ApplicationStore }

func (sseAppStore) Application(context.Context, string, string) (model.Application, error) {
	projectId := "project-1"
	return model.Application{Id: "app-1", ProjectId: &projectId, Name: "Demo", Code: "demo"}, nil
}

type sseServiceStore struct{ repository.ServiceStore }

func (sseServiceStore) Service(context.Context, string, string) (model.Service, error) {
	return model.Service{Id: "svc-1", ProjectId: "project-1", ApplicationId: "app-1", Code: "demo-default"}, nil
}

type sseTargetResolver struct{ target environmentport.Target }

func (r sseTargetResolver) ResolveProjectTarget(context.Context, string) (environmentport.Target, error) {
	return r.target, nil
}

type sseContainerLogs struct{}

func (sseContainerLogs) ContainerIds(context.Context, environmentport.Target, string, string) ([]string, error) {
	return []string{"c-1"}, nil
}

func (sseContainerLogs) ContainerStates(context.Context, environmentport.Target, string, string) ([]string, bool, error) {
	return []string{"c-1"}, false, nil
}

func (sseContainerLogs) Follow(_ context.Context, _ environmentport.Target, _ deploymentport.ContainerLogRequest, output io.Writer) error {
	_, err := io.WriteString(output, "web | 2026-09-30T00:00:00Z container-hello\n")
	return err
}

func TestDeploymentSSEHandlersAuthValidationAndStreaming(t *testing.T) {
	gin.SetMode(gin.TestMode)
	appId, svcId := "app-1", "svc-1"
	envId, targetType, targetRev, accessId, accessRev := "env-1", model.EnvironmentTargetTypeLocal, int64(1), "acc-1", int64(1)
	opts := "{}"
	depStore := &deploymentHandlerDeploymentStore{
		deployment: model.Deployment{
			Id:                        "dep-1",
			ApplicationId:             &appId,
			ServiceId:                 &svcId,
			Status:                    status.WorkStatusRunning,
			OperationType:             "deploy",
			OptionsJSON:               &opts,
			EnvironmentId:             &envId,
			EnvironmentTargetType:     &targetType,
			EnvironmentTargetRevision: &targetRev,
			EnvironmentAccessId:       &accessId,
			EnvironmentAccessRevision: &accessRev,
		},
	}
	logStore := executionlog.NewDeploymentStore(t.TempDir())
	writer, err := logStore.Writer("demo-default", "dep-1")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = writer.Write([]byte("deploy-line\n"))
	_ = writer.Close()

	target := environmentport.Target{
		Environment: model.Environment{Id: envId, ProjectId: "project-1", TargetRevision: targetRev, WorkspaceRoot: t.TempDir()},
		Access:      model.EnvironmentAccess{Id: accessId, TargetType: targetType, Revision: accessRev},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(deploymentHandlerAuthStore{}, nil, tokens, logger, ""))
	svc := deploymentsvc.NewCommandService(
		deploymentHandlerProjectStore{},
		sseAppStore{},
		sseServiceStore{},
		depStore,
		nil,
		logger,
		sseTargetResolver{target: target},
		nil,
		logStore,
		sseContainerLogs{},
		nil, nil, nil, nil, nil,
	)
	h := New(logger, svc, auth)

	router := gin.New()
	router.GET("/api/deployment/:deployment_id/log/stream", h.StreamDeploymentLog)
	router.GET("/api/deployment/:deployment_id/container-log/stream", h.StreamDeploymentContainerLog)
	router.GET("/api/application/:app_id/log/stream", h.StreamApplicationLog)

	endpoints := []string{
		"/api/deployment/dep-1/log/stream?project_id=project-1",
		"/api/deployment/dep-1/container-log/stream?project_id=project-1",
		"/api/application/app-1/log/stream?project_id=project-1&service_id=svc-1",
	}

	for _, url := range endpoints {
		// Unauthenticated -> 401.
		rec := performHandlerRequest(router, http.MethodGet, url, "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s unauth status = %d, want 401", url, rec.Code)
		}
		// Invalid cursor -> 400.
		rec = performHandlerRequest(router, http.MethodGet, url+"&cursor=!!!invalid!!!", "", token)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s bad cursor status = %d, want 400 body=%s", url, rec.Code, rec.Body.String())
		}
		// Valid SSE stream -> 200 text/event-stream with ready & chunk events.
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		req := httptest.NewRequest(http.MethodGet, url, nil).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		cancel()
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
			t.Fatalf("%s stream status=%d ct=%q body=%s", url, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"type":"ready"`) || !strings.Contains(rec.Body.String(), `"type":"chunk"`) {
			t.Fatalf("%s missing ready/chunk events: %s", url, rec.Body.String())
		}
	}
}
