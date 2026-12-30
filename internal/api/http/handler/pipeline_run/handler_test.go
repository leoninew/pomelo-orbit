package pipelinerunhandler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	pipelinerunsvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/executionlog"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubAuthStore struct{ repository.UserStore }

func (stubAuthStore) UserById(context.Context, string) (model.User, error) {
	return model.User{Id: "user-1", Status: "enabled"}, nil
}
func (stubAuthStore) UserRoles(context.Context, string) ([]string, error)       { return nil, nil }
func (stubAuthStore) UserPermissions(context.Context, string) ([]string, error) { return nil, nil }

type stubProjectReader struct{ repository.ProjectReader }

func (stubProjectReader) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "proj-1"}, nil
}
func (stubProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type stubPipelineStore struct {
	repository.PipelineStore
	snapshot model.PipelineSnapshot
}

func (s stubPipelineStore) PipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return s.snapshot, nil
}

type stubPipelineRunStore struct {
	repository.PipelineRunStore
	lastSearch string
	lastFrom   *time.Time
	lastTo     *time.Time
	runs       []model.PipelineRun
	run        model.PipelineRun
	outputs    []model.PipelineRunOutput
	canceled   bool
	deleted    bool
}

func (s *stubPipelineRunStore) ListPipelineRuns(_ context.Context, _, _, _ string, from, to *time.Time, search string, page, perPage int) (repository.Page[model.PipelineRun], error) {
	s.lastSearch = search
	s.lastFrom = from
	s.lastTo = to
	return repository.Page[model.PipelineRun]{Items: s.runs, Total: len(s.runs), Page: page, PerPage: perPage}, nil
}
func (s *stubPipelineRunStore) PipelineRun(context.Context, string, string) (model.PipelineRun, error) {
	if s.run.Id == "" {
		return model.PipelineRun{}, repository.ErrNotFound
	}
	return s.run, nil
}
func (s *stubPipelineRunStore) ListPipelineStageRuns(context.Context, string, string) ([]model.PipelineStageRun, error) {
	return nil, nil
}
func (s *stubPipelineRunStore) PipelineRunVersionBinding(context.Context, string, string) (model.PipelineRunVersionBinding, error) {
	return model.PipelineRunVersionBinding{}, repository.ErrNotFound
}
func (s *stubPipelineRunStore) ListPipelineRunOutputsByRun(context.Context, string, string) ([]model.PipelineRunOutput, error) {
	return s.outputs, nil
}
func (s *stubPipelineRunStore) DeletePipelineRun(context.Context, string, string) error {
	s.deleted = true
	return nil
}
func (s *stubPipelineRunStore) CancelPipelineRun(context.Context, string, string) (bool, error) {
	if !s.canceled {
		return false, nil
	}
	s.run.Status = status.WorkStatusCanceled
	return true, nil
}

type stubRegistryArtifactStore struct {
	repository.RegistryArtifactStore
	items  []model.RegistryArtifact
	detail model.RegistryArtifact
}

func (s stubRegistryArtifactStore) ListRegistryArtifactsByRun(context.Context, string, string) ([]model.RegistryArtifact, error) {
	return s.items, nil
}
func (s stubRegistryArtifactStore) ListRegistryArtifacts(_ context.Context, _ repository.RegistryArtifactFilter, page, perPage int) (repository.Page[model.RegistryArtifact], error) {
	return repository.Page[model.RegistryArtifact]{Items: s.items, Total: len(s.items), Page: page, PerPage: perPage}, nil
}
func (s stubRegistryArtifactStore) RegistryArtifact(context.Context, string, string) (model.RegistryArtifact, error) {
	return s.detail, nil
}

type stubTargetResolver struct{ target environmentport.Target }

func (r stubTargetResolver) ResolveProjectTarget(context.Context, string) (environmentport.Target, error) {
	return r.target, nil
}

type stubWorkspace struct{ pipelinerunport.Workspace }

func (w stubWorkspace) WorkspaceForTarget(context.Context, environmentport.Target) (pipelinerunport.Workspace, error) {
	return w, nil
}
func (stubWorkspace) RemoveRunFiles(string) error { return nil }

func newTestHandler(t *testing.T, svc pipelinerunsvc.Service) (Handler, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	authenticator := security.New(logger, authsvc.New(stubAuthStore{}, nil, tokens, logger, ""))
	return New(logger, svc, authenticator), token
}

func performRequest(router *gin.Engine, method, target, body, token string) *httptest.ResponseRecorder {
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

func TestHandlerListPipelineRunsForwardsSearchAndDateFilters(t *testing.T) {
	projectId := "proj-1"
	runStore := &stubPipelineRunStore{
		runs: []model.PipelineRun{{
			Id: "run-1", ProjectId: &projectId, PipelineId: "pipe-1", PipelineName: "Build",
			SnapshotId: "snap-1", VariablesSnapshot: `[]`, Status: status.WorkStatusRanToCompletion,
			CreatedAt: time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC),
		}},
	}
	svc := pipelinerunsvc.New(
		nil, stubRegistryArtifactStore{}, stubProjectReader{}, nil,
		stubPipelineStore{snapshot: model.PipelineSnapshot{StagesSnapshot: `[]`}},
		runStore, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	handler, token := newTestHandler(t, svc)
	router := gin.New()
	router.GET("/api/pipeline-run", handler.ListPipelineRuns)

	rec := performRequest(router, http.MethodGet, "/api/pipeline-run?project_id=proj-1&search=build&date_from=2026-12-17T08:00:00%2B08:00&page=2&per_page=10", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if runStore.lastSearch != "build" {
		t.Fatalf("search = %q, want %q", runStore.lastSearch, "build")
	}
	if runStore.lastFrom == nil || runStore.lastFrom.Location() != time.UTC || runStore.lastFrom.Hour() != 0 {
		t.Fatalf("date_from = %v, want 00:00 UTC", runStore.lastFrom)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	items, _ := payload["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", payload["items"])
	}

	// Unauthenticated request returns 401
	unauth := performRequest(router, http.MethodGet, "/api/pipeline-run?project_id=proj-1", "", "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", unauth.Code)
	}
}

func TestHandlerDeletePipelineRunPreservesConflictStatus(t *testing.T) {
	envId, targetType, rev1 := "env-1", model.EnvironmentTargetTypeLocal, int64(1)
	runStore := &stubPipelineRunStore{
		run: model.PipelineRun{
			Id: "run-1", Status: status.WorkStatusRanToCompletion,
			EnvironmentId: &envId, EnvironmentTargetType: &targetType, EnvironmentTargetRevision: &rev1,
		},
	}
	target := environmentport.Target{
		Environment: model.Environment{Id: envId, ProjectId: "proj-1", WorkspaceRoot: "/srv/orbit", TargetRevision: 2},
		Access:      model.EnvironmentAccess{Id: "acc-1", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1},
	}
	svc := pipelinerunsvc.New(nil, nil, stubProjectReader{}, nil, nil, runStore, nil, nil, stubTargetResolver{target: target}, nil, nil, stubWorkspace{}, nil, nil)
	handler, token := newTestHandler(t, svc)
	router := gin.New()
	router.DELETE("/api/pipeline-run/:run_id", handler.DeletePipelineRun)

	rec := performRequest(router, http.MethodDelete, "/api/pipeline-run/run-1?project_id=proj-1", "", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 Conflict; body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerOutputsArtifactsAndBadJSON(t *testing.T) {
	val, fmtName := "abc", "text"
	runStore := &stubPipelineRunStore{
		run:     model.PipelineRun{Id: "run-1", Status: status.WorkStatusRanToCompletion, SnapshotId: "snap-1", VariablesSnapshot: `[]`},
		outputs: []model.PipelineRunOutput{{Id: "out-1", PipelineRunId: "run-1", Collector: "command", Name: "msg", Value: &val, ValueFormat: &fmtName}},
	}
	artStore := stubRegistryArtifactStore{
		items:  []model.RegistryArtifact{{Id: "art-1", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal, ImageRef: "app:dev"}},
		detail: model.RegistryArtifact{Id: "art-1", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal, ImageRef: "app:dev"},
	}
	svc := pipelinerunsvc.New(
		nil, artStore, stubProjectReader{}, nil,
		stubPipelineStore{snapshot: model.PipelineSnapshot{StagesSnapshot: `[]`}},
		runStore, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	handler, token := newTestHandler(t, svc)
	router := gin.New()
	router.GET("/api/pipeline-run/:run_id/output", handler.ListPipelineRunOutputs)
	router.GET("/api/artifact", handler.ListArtifacts)
	router.GET("/api/artifact/:artifact_id", handler.GetArtifact)
	router.POST("/api/pipeline/:pipeline_id/trigger", handler.TriggerPipeline)

	for _, tc := range []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodGet, "/api/pipeline-run/run-1/output?project_id=proj-1", "", http.StatusOK},
		{http.MethodGet, "/api/artifact?project_id=proj-1", "", http.StatusOK},
		{http.MethodGet, "/api/artifact/art-1?project_id=proj-1", "", http.StatusOK},
		{http.MethodPost, "/api/pipeline/pipe-1/trigger?project_id=proj-1", "{bad", http.StatusBadRequest},
	} {
		rec := performRequest(router, tc.method, tc.path, tc.body, token)
		if rec.Code != tc.want {
			t.Fatalf("%s %s status = %d, want %d; body = %s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

type sseStageRunStore struct {
	*stubPipelineRunStore
	stage model.PipelineStageRun
}

func (s *sseStageRunStore) ListPipelineStageRuns(context.Context, string, string) ([]model.PipelineStageRun, error) {
	return []model.PipelineStageRun{s.stage}, nil
}

func (s *sseStageRunStore) PipelineStageRun(context.Context, string, string) (model.PipelineStageRun, error) {
	return s.stage, nil
}

type ssePipelineWorkspace struct {
	stubWorkspace
	logPath string
}

func (w ssePipelineWorkspace) WorkspaceForTarget(context.Context, environmentport.Target) (pipelinerunport.Workspace, error) {
	return w, nil
}

func (w ssePipelineWorkspace) StageLogPath(string, string) string {
	return w.logPath
}

func TestHandlerStreamStageLogAuthValidationAndSSE(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "stage.log")
	if err := os.WriteFile(logPath, []byte("stage-hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envId, targetType, rev1 := "env-1", model.EnvironmentTargetTypeLocal, int64(1)
	runStore := &sseStageRunStore{
		stubPipelineRunStore: &stubPipelineRunStore{
			run: model.PipelineRun{
				Id:                        "run-1",
				Status:                    status.WorkStatusRunning,
				EnvironmentId:             &envId,
				EnvironmentTargetType:     &targetType,
				EnvironmentTargetRevision: &rev1,
			},
		},
		stage: model.PipelineStageRun{Id: "stage-1", PipelineRunId: "run-1", StageId: "s-1", Status: status.WorkStatusRunning},
	}
	target := environmentport.Target{
		Environment: model.Environment{Id: envId, ProjectId: "proj-1", WorkspaceRoot: t.TempDir(), TargetRevision: rev1},
		Access:      model.EnvironmentAccess{Id: "acc-1", TargetType: targetType, Revision: 1},
	}
	svc := pipelinerunsvc.New(nil, nil, stubProjectReader{}, nil, nil, runStore, nil, nil, stubTargetResolver{target: target}, nil, nil, ssePipelineWorkspace{logPath: logPath}, nil, executionlog.Store{})
	handler, token := newTestHandler(t, svc)
	router := gin.New()
	router.GET("/api/pipeline-run/:run_id/stage/:stage_run_id/log/stream", handler.StreamStageLog)

	url := "/api/pipeline-run/run-1/stage/stage-1/log/stream?project_id=proj-1"
	if rec := performRequest(router, http.MethodGet, url, "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", rec.Code)
	}
	if rec := performRequest(router, http.MethodGet, url+"&cursor=!!!bad!!!", "", token); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad cursor status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	req := httptest.NewRequest(http.MethodGet, url, nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	cancel()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stage SSE status=%d ct=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"type":"ready"`) || !strings.Contains(rec.Body.String(), `"type":"chunk"`) {
		t.Fatalf("missing ready/chunk events: %s", rec.Body.String())
	}
}

func TestGetArtifactRejectsInvalidScope(t *testing.T) {
	svc := pipelinerunsvc.New(nil, nil, stubProjectReader{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, executionlog.Store{})
	handler, token := newTestHandler(t, svc)
	router := gin.New()
	router.GET("/api/artifact/:artifact_id", handler.GetArtifact)

	rec := performRequest(router, http.MethodGet, "/api/artifact/art-1?project_id=proj-1&scope=invalid", "", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}
}
