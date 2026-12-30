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

func (rec *ciRunRecorder) ListPipelineRunOutputs(ctx context.Context, actor, project, id string) (pipelinerundto.PipelineRunOutputs, error) {
	rec.record(ctx, actor, project, id)
	value, format := "0123456789abcdef0123456789abcdef01234567", "git_object_id"
	return pipelinerundto.PipelineRunOutputs{
		Artifacts: []model.RegistryArtifact{
			{Id: "artifact", ProjectId: project, StorageType: model.ArtifactStorageTypeRegistry, PipelineRunId: id, PipelineRunExists: true, ArtifactRegistryName: "Builds", ImageName: "api", Tag: "run-1", ImageRef: "reg.example/api:run-1"},
			{Id: "artifact-local", ProjectId: project, StorageType: model.ArtifactStorageTypeLocal, PipelineRunId: id, PipelineRunExists: true, ImageName: "worker", Tag: "dev", ImageRef: "worker:dev"},
		},
		Outputs: []model.PipelineRunOutput{{Id: "output", PipelineRunId: id, Collector: "command", Name: "commit", Value: &value, ValueFormat: &format}},
	}, nil
}

func (rec *ciRunRecorder) ListArtifacts(ctx context.Context, actor string, filter pipelinerundto.ArtifactListInput) (repository.Page[model.RegistryArtifact], error) {
	rec.record(ctx, actor, filter.ProjectId)
	rec.artifactFilter = filter
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	return repository.Page[model.RegistryArtifact]{
		Items:   []model.RegistryArtifact{{Id: "artifact", ProjectId: filter.ProjectId, StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryName: "Builds", ImageName: "api", Tag: "run-1", RemoteDigest: &digest, PipelineRunExists: false}},
		Page:    1,
		PerPage: 10,
		Total:   1,
	}, nil
}

func (rec *ciRunRecorder) ArtifactForUser(ctx context.Context, actor, project, id string) (model.RegistryArtifact, error) {
	rec.record(ctx, actor, project, id)
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	return model.RegistryArtifact{
		Id: id, ProjectId: project, StorageType: model.ArtifactStorageTypeRegistry, PipelineRunId: "run", PipelineRunExists: false,
		ArtifactRegistryName: "Builds", RegistryHost: "reg.example", RegistryNamespace: "team",
		ImageName: "api", Tag: "run-1", ImageRef: "reg.example/team/api:run-1", RemoteDigest: &digest,
	}, nil
}

func (rec *ciRunRecorder) SharedArtifactForUser(ctx context.Context, actor, id string) (model.RegistryArtifact, error) {
	rec.record(ctx, actor, id)
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	return model.RegistryArtifact{
		Id: id, ProjectId: "proj-other", StorageType: model.ArtifactStorageTypeRegistry, PipelineRunId: "run", PipelineRunExists: false,
		ArtifactRegistryName: "Builds", RegistryHost: "reg.example", RegistryNamespace: "team",
		ImageName: "api", Tag: "run-1", ImageRef: "reg.example/team/api:run-1", RemoteDigest: &digest,
	}, nil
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
		PipelineRun: runs, Environment: environment}, SessionOptions{Toolsets: []Toolset{ToolsetCIRun}})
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
	rec.check(t)
	wantFilter := pipelinerundto.PipelineRunListInput{ProjectId: "project-1", PipelineId: "pipeline", RepositoryId: "repo", DateFrom: "2026-01-01T00:00:00Z", DateTo: "2026-12-01T00:00:00Z", Page: 2, PerPage: 3}
	if rec.runFilter != wantFilter || list["page"] != float64(2) || list["per_page"] != float64(3) || list["total"] != float64(4) || list["runs"].([]any)[0].(map[string]any)["id"] != "run" {
		t.Fatalf("run list = %#v, filter = %+v", list, rec.runFilter)
	}
	run := callToolOutput(t, session, "orbit_get_pipeline_run", runId)["run"].(map[string]any)
	rec.check(t, "run")
	stage := run["stages"].([]any)[0].(map[string]any)
	if run["pipeline_id"] != "pipeline" || run["status"] != status.WorkStatusRunning || stage["id"] != "stage-run" || stage["stage_id"] != "build" {
		t.Fatalf("run detail = %#v", run)
	}
	runOutputs := callToolOutput(t, session, "orbit_list_pipeline_run_artifacts", runId)
	rec.check(t, "run")
	items := runOutputs["artifacts"].([]any)
	outputs := runOutputs["outputs"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["pipeline_run_id"] != "run" || items[0].(map[string]any)["pipeline_run_exists"] != true ||
		items[0].(map[string]any)["storage_type"] != model.ArtifactStorageTypeRegistry || items[1].(map[string]any)["storage_type"] != model.ArtifactStorageTypeLocal ||
		len(outputs) != 1 || outputs[0].(map[string]any)["id"] != "output" || outputs[0].(map[string]any)["collector"] != "command" {
		t.Fatalf("run artifacts/outputs = %#v", runOutputs)
	}
	outputMap := outputs[0].(map[string]any)
	for _, removedKey := range []string{"image_ref", "local_image_sha256", "source_output_id", "source_commit_sha"} {
		if _, exists := outputMap[removedKey]; exists {
			t.Fatalf("run output unexpectedly included removed image key %q: %#v", removedKey, outputMap)
		}
	}
	list = callToolOutput(t, session, "orbit_list_artifacts", map[string]any{"storage_type": "registry", "artifact_registry_id": "reg-1", "pipeline_id": "pipeline", "repository_id": "repo", "image_name": "api", "page": 1, "per_page": 10, "search": "image"})
	rec.check(t)
	wantArtifacts := pipelinerundto.ArtifactListInput{ProjectId: "project-1", StorageType: "registry", ArtifactRegistryId: "reg-1", PipelineId: "pipeline", RepositoryId: "repo", ImageName: "api", Search: "image", Page: 1, PerPage: 10}
	listedArtifact := list["artifacts"].([]any)[0].(map[string]any)
	if rec.artifactFilter != wantArtifacts || listedArtifact["id"] != "artifact" || listedArtifact["storage_type"] != model.ArtifactStorageTypeRegistry ||
		listedArtifact["pipeline_run_exists"] != false ||
		listedArtifact["remote_digest"] != "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" || list["total"] != float64(1) {
		t.Fatalf("artifact list = %#v, filter = %+v", list, rec.artifactFilter)
	}
	artifact := callToolOutput(t, session, "orbit_get_artifact", map[string]any{"artifact_id": "artifact"})["artifact"].(map[string]any)
	rec.check(t, "artifact")
	if artifact["id"] != "artifact" || artifact["storage_type"] != model.ArtifactStorageTypeRegistry || artifact["pipeline_run_id"] != "run" || artifact["pipeline_run_exists"] != false ||
		artifact["registry_host"] != "reg.example" || artifact["registry_namespace"] != "team" || artifact["image_name"] != "api" || artifact["tag"] != "run-1" {
		t.Fatalf("artifact = %#v", artifact)
	}
	if result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_artifact", Arguments: map[string]any{"artifact_id": "artifact", "scope": "invalid"}}); err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "scope must be project or shared") {
		t.Fatalf("invalid scope result = %+v, err = %v", result, err)
	}
	deleted := callToolOutput(t, session, "orbit_delete_pipeline_run", runId)
	rec.check(t, "run")
	checkWriteOutput(t, deleted, "delete_pipeline_run", runId)
}

func TestCIRunExecutionWithoutGateway(t *testing.T) {
	rec := &ciRunRecorder{}
	session := ciRunSession(t, &environmentToolService{environment: readyEnvironmentView("project-1")}, rec)
	runId := map[string]any{"run_id": "run"}
	started := callToolOutput(t, session, "orbit_trigger_pipeline", map[string]any{"pipeline_id": "pipeline", "repository_ref": "main"})
	rec.check(t, "pipeline", "main")
	checkWriteOutput(t, started, "trigger_pipeline", map[string]any{"run_id": "run", "pipeline_id": "pipeline"})
	retried := callToolOutput(t, session, "orbit_retry_pipeline_run", runId)
	rec.check(t, "run")
	checkWriteOutput(t, retried, "retry_pipeline_run", map[string]any{"source_run_id": "run", "run_id": "retry", "pipeline_id": "pipeline"})
	if started["run"].(map[string]any)["id"] != "run" || retried["run"].(map[string]any)["id"] != "retry" {
		t.Fatalf("start/retry run = %#v / %#v", started, retried)
	}
	waited := callToolOutput(t, session, "orbit_wait_pipeline_run", map[string]any{"run_id": "retry", "timeout_seconds": 12})
	rec.check(t, "retry")
	if rec.timeout == nil || *rec.timeout != 12*time.Second || len(waited) != 4 || waited["run_id"] != "retry" || waited["timed_out"] != true || waited["status"] != status.WorkStatusRunning || waited["run"].(map[string]any)["id"] != "retry" {
		t.Fatalf("wait = %#v, timeout = %v", waited, rec.timeout)
	}
	log := callToolOutput(t, session, "orbit_pipeline_stage_log", map[string]any{"run_id": "retry", "stage_run_id": "stage-run", "offset": 4, "max_bytes": 8})
	rec.check(t, "retry", "stage-run")
	if rec.offset != 4 || rec.maxBytes != 8 || !maps.Equal(log, map[string]any{"logs": "日志", "offset": float64(10), "truncated": true, "is_complete": true, "status": status.WorkStatusFaulted}) {
		t.Fatalf("stage log = %#v, requested offset/limit = %d/%d", log, rec.offset, rec.maxBytes)
	}
	canceled := callToolOutput(t, session, "orbit_cancel_pipeline_run", runId)
	rec.check(t, "run")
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
