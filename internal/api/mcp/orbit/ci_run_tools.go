package orbit

import (
	"context"
	"time"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

type runIdInput struct {
	RunId string `json:"run_id"`
}

func environmentScoped[Input any](c *core, handle func(context.Context, string, string, Input) (map[string]any, error)) toolHandler[Input] {
	return func(ctx context.Context, input Input) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		return handle(ctx, c.actorUserId(), projectId, input)
	}
}

func (c *core) registerPipelineRunTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_pipeline_runs", "List Project pipeline runs by pipeline, repository and ISO 8601 date range.", memberScoped(c, func(ctx context.Context, actor, project string, input struct {
		Page         int    `json:"page,omitempty"`
		PerPage      int    `json:"per_page,omitempty"`
		PipelineId   string `json:"pipeline_id,omitempty"`
		RepositoryId string `json:"repository_id,omitempty"`
		DateFrom     string `json:"date_from,omitempty"`
		DateTo       string `json:"date_to,omitempty"`
	}) (map[string]any, error) {
		page, err := c.deps.PipelineRun.ListPipelineRuns(ctx, actor, pipelinerundto.PipelineRunListInput{
			ProjectId: project, PipelineId: input.PipelineId, RepositoryId: input.RepositoryId,
			DateFrom: input.DateFrom, DateTo: input.DateTo, Page: input.Page, PerPage: input.PerPage,
		})
		if err != nil {
			return nil, err
		}
		return ciPageOutput("runs", page, pipelineRunOutput), nil
	}))
	addReadTool(reg, "orbit_get_pipeline_run", "Read a Project pipeline run, including its pipeline ID and stage run IDs.", memberScoped(c, func(ctx context.Context, actor, project string, input runIdInput) (map[string]any, error) {
		detail, err := c.deps.PipelineRun.PipelineRunForUser(ctx, actor, project, input.RunId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"run": pipelineRunOutput(detail)}, nil
	}))
	addWriteTool(reg, "orbit_delete_pipeline_run", "Delete a terminal Project pipeline run and its run files.", memberScoped(c, func(ctx context.Context, actor, project string, input runIdInput) (map[string]any, error) {
		if err := c.deps.PipelineRun.DeletePipelineRun(ctx, actor, project, input.RunId); err != nil {
			return nil, err
		}
		return writeResult("delete_pipeline_run", map[string]string{"run_id": input.RunId}, nil), nil
	}))
	c.registerRunArtifactTools(reg)
	c.registerRunExecutionTools(reg)
}

func (c *core) registerRunArtifactTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_pipeline_run_artifacts", "List container image artifacts (registry-pushed and local) and run outputs (command/file) produced by one Project pipeline run.", memberScoped(c, func(ctx context.Context, actor, project string, input runIdInput) (map[string]any, error) {
		result, err := c.deps.PipelineRun.ListPipelineRunOutputs(ctx, actor, project, input.RunId)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"artifacts": mapItems(result.Artifacts, ciArtifactOutput),
			"outputs":   mapItems(result.Outputs, ciPipelineRunOutputItem),
		}, nil
	}))
	addReadTool(reg, "orbit_list_artifacts", "List container image artifacts (registry-pushed and local) with pagination, scope (project or shared), storage_type (registry or local), artifact registry, repository, pipeline, image name and search filters. scope=shared returns only registry artifacts across projects where the user is a member.", memberScoped(c, func(ctx context.Context, actor, project string, input struct {
		ciListInput
		Scope              string `json:"scope,omitempty"`
		StorageType        string `json:"storage_type,omitempty"`
		ArtifactRegistryId string `json:"artifact_registry_id,omitempty"`
		RepositoryId       string `json:"repository_id,omitempty"`
		PipelineId         string `json:"pipeline_id,omitempty"`
		ImageName          string `json:"image_name,omitempty"`
	}) (map[string]any, error) {
		page, err := c.deps.PipelineRun.ListArtifacts(ctx, actor, pipelinerundto.ArtifactListInput{
			ProjectId: project, Scope: input.Scope, StorageType: input.StorageType, ArtifactRegistryId: input.ArtifactRegistryId,
			RepositoryId: input.RepositoryId, PipelineId: input.PipelineId, ImageName: input.ImageName,
			Search: input.Search, Page: input.Page, PerPage: input.PerPage,
		})
		if err != nil {
			return nil, err
		}
		return ciPageOutput("artifacts", page, ciArtifactOutput), nil
	}))
	addReadTool(reg, "orbit_get_artifact", "Read a container image artifact (registry-pushed or local) and its provenance. Pass scope=shared to read a registry artifact from another project you belong to.", memberScoped(c, func(ctx context.Context, actor, project string, input struct {
		ArtifactId string `json:"artifact_id"`
		Scope      string `json:"scope,omitempty"`
	}) (map[string]any, error) {
		switch input.Scope {
		case "shared":
			item, err := c.deps.PipelineRun.SharedArtifactForUser(ctx, actor, input.ArtifactId)
			if err != nil {
				return nil, err
			}
			return map[string]any{"artifact": ciArtifactOutput(item)}, nil
		case "", "project":
		default:
			return nil, apperror.New(apperror.KindValidation, "scope must be project or shared")
		}
		item, err := c.deps.PipelineRun.ArtifactForUser(ctx, actor, project, input.ArtifactId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"artifact": ciArtifactOutput(item)}, nil
	}))
}

func (c *core) registerRunExecutionTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_trigger_pipeline", "Start a Project pipeline run, optionally at a specific repository ref.", environmentScoped(c, func(ctx context.Context, actor, project string, input struct {
		pipelineIdInput
		RepositoryRef string `json:"repository_ref,omitempty"`
	}) (map[string]any, error) {
		run, err := c.deps.PipelineRun.TriggerPipeline(ctx, actor, project, input.PipelineId, input.RepositoryRef)
		if err != nil {
			return nil, err
		}
		return writeResult("trigger_pipeline", map[string]string{"pipeline_id": run.Run.PipelineId, "run_id": run.Run.Id}, map[string]any{"run": pipelineRunOutput(run)}), nil
	}))
	addWriteTool(reg, "orbit_retry_pipeline_run", "Start a new run from the specified source run.", environmentScoped(c, func(ctx context.Context, actor, project string, input runIdInput) (map[string]any, error) {
		run, err := c.deps.PipelineRun.RetryPipelineRun(ctx, actor, project, input.RunId)
		if err != nil {
			return nil, err
		}
		return writeResult("retry_pipeline_run", map[string]string{"source_run_id": input.RunId, "run_id": run.Run.Id, "pipeline_id": run.Run.PipelineId}, map[string]any{"run": pipelineRunOutput(run)}), nil
	}))
	addWriteTool(reg, "orbit_cancel_pipeline_run", "Cancel a queued or running pipeline run.", environmentScoped(c, func(ctx context.Context, actor, project string, input runIdInput) (map[string]any, error) {
		run, err := c.deps.PipelineRun.CancelPipelineRun(ctx, actor, project, input.RunId)
		if err != nil {
			return nil, err
		}
		return writeResult("cancel_pipeline_run", map[string]string{"run_id": run.Run.Id}, map[string]any{"run": pipelineRunOutput(run)}), nil
	}))
	addReadTool(reg, "orbit_wait_pipeline_run", "Wait for a run to reach a terminal status. timeout_seconds defaults to 300 and accepts 1 to 1800.", environmentScoped(c, func(ctx context.Context, actor, project string, input struct {
		runIdInput
		TimeoutSeconds *int32 `json:"timeout_seconds,omitempty"`
	}) (map[string]any, error) {
		var timeout *time.Duration
		if input.TimeoutSeconds != nil {
			duration := time.Duration(*input.TimeoutSeconds) * time.Second
			timeout = &duration
		}
		stopProgress := startWaitProgress(ctx, c.progressInterval)
		defer stopProgress()
		result, err := c.deps.PipelineRun.WaitPipelineRun(ctx, actor, project, input.RunId, timeout)
		if err != nil {
			return nil, err
		}
		return map[string]any{"run_id": input.RunId, "timed_out": result.TimedOut, "status": result.Run.Run.Status, "run": pipelineRunOutput(result.Run)}, nil
	}))
	addReadTool(reg, "orbit_pipeline_stage_log", "Read a bounded UTF-8 log page. Pass the returned byte offset to continue.", environmentScoped(c, func(ctx context.Context, actor, project string, input struct {
		runIdInput
		StageRunId string `json:"stage_run_id"`
		Offset     int64  `json:"offset,omitempty"`
		MaxBytes   int    `json:"max_bytes,omitempty"`
	}) (map[string]any, error) {
		page, err := c.deps.PipelineRun.StageLog(ctx, actor, project, input.RunId, input.StageRunId, input.Offset, input.MaxBytes)
		if err != nil {
			return nil, err
		}
		return map[string]any{"logs": page.Logs, "offset": page.Offset, "truncated": page.Truncated, "is_complete": page.IsComplete, "status": page.Status}, nil
	}))
}
