package orbit

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type ciRunRecorder struct {
	portCall
	runFilter      pipelinerundto.PipelineRunListInput
	artifactFilter pipelinerundto.ArtifactListInput
	timeout        *time.Duration
	offset         int64
	maxBytes       int
}

func runDetail(id, state string) pipelinerundto.PipelineRunDetail {
	return pipelinerundto.PipelineRunDetail{
		Run:               model.PipelineRun{Id: id, PipelineId: "pipeline", Status: state},
		PipelineStageRuns: []model.PipelineStageRun{{Id: "stage-run", StageId: "build", PipelineRunId: id, Status: state}},
	}
}

func (rec *ciRunRecorder) ListPipelineRuns(ctx context.Context, actor string, filter pipelinerundto.PipelineRunListInput) (repository.Page[pipelinerundto.PipelineRunDetail], error) {
	rec.record(ctx, actor, filter.ProjectId)
	rec.runFilter = filter
	return repository.Page[pipelinerundto.PipelineRunDetail]{Items: []pipelinerundto.PipelineRunDetail{runDetail("run", status.WorkStatusRunning)}, Page: 2, PerPage: 3, Total: 4}, nil
}

func (rec *ciRunRecorder) PipelineRunForUser(ctx context.Context, actor, project, id string) (pipelinerundto.PipelineRunDetail, error) {
	rec.record(ctx, actor, project, id)
	return runDetail(id, status.WorkStatusRunning), nil
}

func (rec *ciRunRecorder) ListPipelineRunArtifacts(ctx context.Context, actor, project, id string) ([]model.Artifact, error) {
	rec.record(ctx, actor, project, id)
	return []model.Artifact{{Id: "artifact", PipelineRunId: id}}, nil
}

func (rec *ciRunRecorder) ListArtifacts(ctx context.Context, actor string, filter pipelinerundto.ArtifactListInput) (repository.Page[model.Artifact], error) {
	rec.record(ctx, actor, filter.ProjectId)
	rec.artifactFilter = filter
	return repository.Page[model.Artifact]{Items: []model.Artifact{{Id: "artifact"}}, Page: 1, PerPage: 10, Total: 1}, nil
}

func (rec *ciRunRecorder) ArtifactForUser(ctx context.Context, actor, project, id string) (model.Artifact, error) {
	rec.record(ctx, actor, project, id)
	return model.Artifact{Id: id, PipelineRunId: "run"}, nil
}

func (rec *ciRunRecorder) DeletePipelineRun(ctx context.Context, actor, project, id string) error {
	rec.record(ctx, actor, project, id)
	return nil
}

func (rec *ciRunRecorder) TriggerPipeline(ctx context.Context, actor, project, pipeline, ref string) (pipelinerundto.PipelineRunDetail, error) {
	rec.record(ctx, actor, project, pipeline, ref)
	return runDetail("run", status.WorkStatusWaitingToRun), nil
}

func (rec *ciRunRecorder) RetryPipelineRun(ctx context.Context, actor, project, id string) (pipelinerundto.PipelineRunDetail, error) {
	rec.record(ctx, actor, project, id)
	return runDetail("retry", status.WorkStatusWaitingToRun), nil
}

func (rec *ciRunRecorder) CancelPipelineRun(ctx context.Context, actor, project, id string) (pipelinerundto.PipelineRunDetail, error) {
	rec.record(ctx, actor, project, id)
	return runDetail(id, status.WorkStatusCanceled), nil
}

func (rec *ciRunRecorder) WaitPipelineRun(ctx context.Context, actor, project, id string, timeout *time.Duration) (pipelinerundto.PipelineRunWaitResult, error) {
	rec.record(ctx, actor, project, id)
	rec.timeout = timeout
	return pipelinerundto.PipelineRunWaitResult{Run: runDetail(id, status.WorkStatusRunning), TimedOut: true}, nil
}

func (rec *ciRunRecorder) StageLog(ctx context.Context, actor, project, runId, stageRunId string, offset int64, maxBytes int) (pipelinerundto.StageLog, error) {
	rec.record(ctx, actor, project, runId, stageRunId)
	rec.offset, rec.maxBytes = offset, maxBytes
	return pipelinerundto.StageLog{Logs: "日志", Offset: 10, Truncated: true, IsComplete: true, Status: status.WorkStatusFaulted}, nil
}

func ciRunSession(t *testing.T, environment EnvironmentService, runs PipelineRunService) *mcp.ClientSession {
	t.Helper()
	server, err := NewServer(Dependencies{ActorUserId: "actor", SelectedProjectId: "project-1", Project: &readyProjectService{},
		TransactionRunner: markedTransaction{}, PipelineRun: runs, Environment: environment}, SessionOptions{Toolsets: []Toolset{ToolsetCIRun}})
	if err != nil {
		t.Fatal(err)
	}
	return connectInMemory(t, server)
}

func TestCIRunMemberToolsWithoutEnvironment(t *testing.T) {
	rec := &ciRunRecorder{}
	session := ciRunSession(t, missingEnvironmentService{}, rec)
	runId := map[string]any{"run_id": "run"}
	list := callToolOutput(t, session, "orbit_list_pipeline_runs", map[string]any{"pipeline_id": "pipeline", "repository_id": "repo", "date_from": "2026-01-01T00:00:00Z", "date_to": "2026-12-01T00:00:00Z", "page": 2, "per_page": 3})
	rec.check(t, false)
	wantFilter := pipelinerundto.PipelineRunListInput{ProjectId: "project-1", PipelineId: "pipeline", RepositoryId: "repo", DateFrom: "2026-01-01T00:00:00Z", DateTo: "2026-12-01T00:00:00Z", Page: 2, PerPage: 3}
	if rec.runFilter != wantFilter || list["page"] != float64(2) || list["per_page"] != float64(3) || list["total"] != float64(4) || list["runs"].([]any)[0].(map[string]any)["id"] != "run" {
		t.Fatalf("run list = %#v, filter = %+v", list, rec.runFilter)
	}
	run := callToolOutput(t, session, "orbit_get_pipeline_run", runId)["run"].(map[string]any)
	rec.check(t, false, "run")
	stage := run["stages"].([]any)[0].(map[string]any)
	if run["pipeline_id"] != "pipeline" || run["status"] != status.WorkStatusRunning || stage["id"] != "stage-run" || stage["stage_id"] != "build" {
		t.Fatalf("run detail = %#v", run)
	}
	items := callToolOutput(t, session, "orbit_list_pipeline_run_artifacts", runId)["artifacts"].([]any)
	rec.check(t, false, "run")
	if items[0].(map[string]any)["pipeline_run_id"] != "run" {
		t.Fatalf("run artifacts = %#v", items)
	}
	list = callToolOutput(t, session, "orbit_list_artifacts", map[string]any{"pipeline_id": "pipeline", "repository_id": "repo", "page": 1, "per_page": 10, "search": "image"})
	rec.check(t, false)
	wantArtifacts := pipelinerundto.ArtifactListInput{ProjectId: "project-1", PipelineId: "pipeline", RepositoryId: "repo", Search: "image", Page: 1, PerPage: 10}
	if rec.artifactFilter != wantArtifacts || list["artifacts"].([]any)[0].(map[string]any)["id"] != "artifact" || list["total"] != float64(1) {
		t.Fatalf("artifact list = %#v, filter = %+v", list, rec.artifactFilter)
	}
	artifact := callToolOutput(t, session, "orbit_get_artifact", map[string]any{"artifact_id": "artifact"})["artifact"].(map[string]any)
	rec.check(t, false, "artifact")
	if artifact["id"] != "artifact" || artifact["pipeline_run_id"] != "run" {
		t.Fatalf("artifact = %#v", artifact)
	}
	deleted := callToolOutput(t, session, "orbit_delete_pipeline_run", runId)
	rec.check(t, false, "run")
	checkWriteOutput(t, deleted, "delete_pipeline_run", runId)
}

func TestCIRunExecutionWithoutGateway(t *testing.T) {
	rec := &ciRunRecorder{}
	session := ciRunSession(t, &environmentToolService{environment: readyEnvironmentView("project-1")}, rec)
	runId := map[string]any{"run_id": "run"}
	started := callToolOutput(t, session, "orbit_trigger_pipeline", map[string]any{"pipeline_id": "pipeline", "repository_ref": "main"})
	rec.check(t, false, "pipeline", "main")
	checkWriteOutput(t, started, "trigger_pipeline", map[string]any{"run_id": "run", "pipeline_id": "pipeline"})
	retried := callToolOutput(t, session, "orbit_retry_pipeline_run", runId)
	rec.check(t, false, "run")
	checkWriteOutput(t, retried, "retry_pipeline_run", map[string]any{"source_run_id": "run", "run_id": "retry", "pipeline_id": "pipeline"})
	if started["run"].(map[string]any)["id"] != "run" || retried["run"].(map[string]any)["id"] != "retry" {
		t.Fatalf("start/retry run = %#v / %#v", started, retried)
	}
	waited := callToolOutput(t, session, "orbit_wait_pipeline_run", map[string]any{"run_id": "retry", "timeout_seconds": 12})
	rec.check(t, false, "retry")
	if rec.timeout == nil || *rec.timeout != 12*time.Second || len(waited) != 4 || waited["run_id"] != "retry" || waited["timed_out"] != true || waited["status"] != status.WorkStatusRunning || waited["run"].(map[string]any)["id"] != "retry" {
		t.Fatalf("wait = %#v, timeout = %v", waited, rec.timeout)
	}
	log := callToolOutput(t, session, "orbit_pipeline_stage_log", map[string]any{"run_id": "retry", "stage_run_id": "stage-run", "offset": 4, "max_bytes": 8})
	rec.check(t, false, "retry", "stage-run")
	if rec.offset != 4 || rec.maxBytes != 8 || !maps.Equal(log, map[string]any{"logs": "日志", "offset": float64(10), "truncated": true, "is_complete": true, "status": status.WorkStatusFaulted}) {
		t.Fatalf("stage log = %#v, requested offset/limit = %d/%d", log, rec.offset, rec.maxBytes)
	}
	canceled := callToolOutput(t, session, "orbit_cancel_pipeline_run", runId)
	rec.check(t, false, "run")
	checkWriteOutput(t, canceled, "cancel_pipeline_run", runId)
}

func TestCIRunExecutionRequiresEnvironment(t *testing.T) {
	session := ciRunSession(t, missingEnvironmentService{}, nil)
	for name, args := range map[string]map[string]any{
		"orbit_trigger_pipeline": {"pipeline_id": "pipeline"}, "orbit_retry_pipeline_run": {"run_id": "run"},
		"orbit_cancel_pipeline_run": {"run_id": "run"}, "orbit_wait_pipeline_run": {"run_id": "run"},
		"orbit_pipeline_stage_log": {"run_id": "run", "stage_run_id": "stage-run"},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, codeProjectNotReady) {
			t.Fatalf("%s without environment = %+v, %v", name, result, err)
		}
	}
}
