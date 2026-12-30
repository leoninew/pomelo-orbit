package orbit

import (
	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func mapItems[From, To any](items []From, convert func(From) To) []To {
	result := make([]To, len(items))
	for index, item := range items {
		result[index] = convert(item)
	}
	return result
}

func mapOptionalItems[From, To any](items *[]From, convert func(From) To) *[]To {
	if items == nil {
		return nil
	}
	result := mapItems(*items, convert)
	return &result
}

func ciPageOutput[Item any](key string, page repository.Page[Item], output func(Item) map[string]any) map[string]any {
	return map[string]any{key: mapItems(page.Items, output), "page": page.Page, "per_page": page.PerPage, "total": page.Total}
}

func (fields repositoryVariableFields) declaration() map[string]any {
	return map[string]any{"name": fields.Name, "description": fields.Description, "default": fields.Default, "value": fields.Value, "secret": fields.Secret}
}

func (fields pipelineVariableFields) declaration() map[string]any {
	result := fields.repositoryVariableFields.declaration()
	result["stage_id"] = fields.StageId
	return result
}

func (fields stageArtifactFields) config() pipelinedto.ArtifactConfig {
	return pipelinedto.ArtifactConfig{Name: fields.Name, Collector: fields.Collector, Command: fields.Command, Format: fields.Format, Reference: fields.Reference}
}

func credentialMetadata(value model.Credential) map[string]any {
	return map[string]any{
		"id": value.Id, "name": value.Name, "type": value.Type, "subtype": value.Subtype,
		"revision": value.Revision, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt),
	}
}

func repositoryOutput(value model.Repository) map[string]any {
	return map[string]any{
		"id": value.Id, "name": value.Name, "code": value.Code, "repository_type": value.RepositoryType, "repository_url": value.RepositoryUrl,
		"git_credential_id": value.GitCredentialId, "git_credential_name": value.GitCredentialName, "default_branch": value.DefaultBranch, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt),
	}
}

func repositoryDetailOutput(detail repositorydto.RepositoryDetail) map[string]any {
	output := repositoryOutput(detail.Repository)
	output["git_credential_name"] = detail.GitCredentialName
	output["variables"] = mapItems(detail.Variables, ciVariableOutput)
	return output
}

func ciVariableOutput(value variableview.View) map[string]any {
	output := map[string]any{"name": value.Name, "kind": value.Kind, "scope": value.Scope, "editable": value.Editable}
	if binding := value.StageBinding; binding != nil {
		output["stage_binding"] = map[string]any{"stage_id": binding.StageId, "stage_name": binding.StageName}
	}
	for key, config := range map[string]*variableview.Configuration{"configuration": value.Configuration, "global_configuration": value.GlobalConfiguration, "stage_override": value.StageOverride, "template_configuration": value.TemplateConfiguration} {
		if config != nil {
			fields := map[string]any{"description": config.Description, "secret": config.Secret, "editable": config.Editable}
			if !config.Secret {
				fields["default"], fields["value"] = config.Default, config.Value
			}
			output[key] = fields
		}
	}
	return output
}

func artifactRegistryOutput(value model.ArtifactRegistry) map[string]any {
	return map[string]any{
		"id":                   value.Id,
		"name":                 value.Name,
		"host":                 value.Host,
		"namespace":            value.Namespace,
		"push_credential_id":   value.PushCredentialId,
		"push_credential_name": value.PushCredentialName,
		"pull_credential_id":   value.PullCredentialId,
		"pull_credential_name": value.PullCredentialName,
	}
}

func stageTemplateOutput(detail pipelinedto.PipelineStageTemplateDetail) map[string]any {
	stage := detail.Stage
	return map[string]any{
		"id": stage.Id, "kind": model.PipelineKindTemplate, "name": stage.Name, "image": stage.Image, "script": stage.Script,
		"description": stage.Description, "version": stage.Version, "artifacts": detail.Artifacts,
		"created_at": formatTime(stage.CreatedAt), "updated_at": formatTime(stage.UpdatedAt),
	}
}

func stageArtifactOutput(value pipelinedto.StageArtifactDetail) map[string]any {
	return map[string]any{
		"name": value.Name, "collector": value.Collector, "reference": value.Reference, "command": value.Command, "format": value.Format,
		"component_name": value.ComponentName, "registry_id": value.RegistryId, "image_name": value.ImageName,
		"registry_name": value.RegistryName, "registry_host": value.RegistryHost, "registry_namespace": value.RegistryNamespace,
	}
}

func stageNodeOutput(detail pipelinedto.PipelineStageNodeDetail) map[string]any {
	node := detail.Node
	return map[string]any{
		"id": node.Id, "node_type": detail.NodeType, "pipeline_id": node.PipelineId, "name": node.Name, "image": node.Image, "script": node.Script,
		"description": node.Description, "depends_on": detail.DependsOn, "sort_order": node.SortOrder, "artifacts": mapItems(detail.Artifacts, stageArtifactOutput),
		"source_template_stage_id": stringOrEmpty(node.SourceTemplateStageId), "source_template_stage_name": stringOrEmpty(node.SourceTemplateStageName),
		"source_template_stage_version": intOrZero(node.SourceTemplateStageVersion), "source_template_stage_description": stringOrEmpty(node.SourceTemplateStageDescription),
		"latest_template_stage_version": detail.LatestTemplateStageVersion, "created_at": formatTime(node.CreatedAt), "updated_at": formatTime(node.UpdatedAt),
	}
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func pipelineOutput(detail pipelinedto.PipelineDetail) map[string]any {
	value := detail.Pipeline
	return map[string]any{
		"id": value.Id, "project_id": value.ProjectId, "kind": value.Kind, "name": value.Name, "description": value.Description, "version": value.Version,
		"source_pipeline_id": value.SourcePipelineId, "source_template_name": value.SourceTemplateName, "source_template_version": value.SourceTemplateVersion,
		"application_id": value.ApplicationId, "application_name": value.ApplicationName, "repository_id": value.RepositoryId, "repository_name": value.RepositoryName,
		"version_fork_strategy": value.VersionForkStrategy, "fixed_version_id": value.FixedVersionId, "fixed_version_label": value.FixedVersionLabel,
		"stage_nodes": mapItems(detail.StageNodes, stageNodeOutput), "variables": mapItems(detail.Variables, ciVariableOutput),
		"created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt),
	}
}

func pipelineSnapshotOutput(detail pipelinedto.PipelineSnapshotDetail) map[string]any {
	value := detail.Snapshot
	return map[string]any{
		"id": value.Id, "project_id": value.ProjectId, "pipeline_id": value.PipelineId, "pipeline_name": value.PipelineName, "pipeline_version": value.PipelineVersion,
		"source_pipeline_id": value.SourcePipelineId, "source_template_name": value.SourceTemplateName, "source_template_version": value.SourceTemplateVersion,
		"application_id": value.ApplicationId, "application_name": value.ApplicationName, "repository_id": value.RepositoryId, "repository_name": value.RepositoryName,
		"version_fork_strategy": value.VersionForkStrategy, "fixed_version_id": value.FixedVersionId, "fixed_version_label": value.FixedVersionLabel,
		"stages_snapshot": detail.StagesSnapshot, "variables": mapItems(detail.Variables, ciVariableOutput), "created_at": formatTime(value.CreatedAt),
	}
}

func stageDifferenceOutput(diff pipelinedto.PipelineStageTemplateFieldDifference) map[string]any {
	return map[string]any{"field": diff.Field, "current": diff.Current, "target": diff.Target}
}

func pipelineRunOutput(detail pipelinerundto.PipelineRunDetail) map[string]any {
	run := detail.Run
	output := map[string]any{
		"id": run.Id, "project_id": run.ProjectId, "repository_id": run.RepositoryId, "repository_name": run.RepositoryName,
		"snapshot_id": run.SnapshotId, "pipeline_id": run.PipelineId, "pipeline_name": run.PipelineName, "pipeline_version": run.PipelineVersion,
		"trigger": run.Trigger, "repository_ref": run.RepositoryRef, "status": run.Status, "retry_of": run.RetryOf,
		"created_at": formatTime(run.CreatedAt), "started_at": formatTimePointer(run.StartedAt), "finished_at": formatTimePointer(run.FinishedAt),
		"error_message": run.ErrorMessage, "environment_id": run.EnvironmentId, "environment_target_type": run.EnvironmentTargetType,
		"variables": mapItems(detail.Variables, ciVariableOutput), "stages": mapItems(detail.PipelineStageRuns, stageRunOutput),
		"archive_targets": mapItems(run.ArchiveTargets, func(target model.RunArchiveTarget) map[string]any {
			return map[string]any{"stage_id": target.StageId, "artifact_name": target.ArtifactName, "registry_id": target.RegistryId,
				"registry_name": target.RegistryName, "host": target.Host, "namespace": target.Namespace, "image_name": target.ImageName, "tag": target.Tag}
		}),
	}
	if binding := detail.VersionBinding; binding != nil {
		output["version_binding"] = map[string]any{"application_id": binding.ApplicationId, "application_name": binding.ApplicationName,
			"source_version_id": binding.SourceVersionId, "source_version_label": binding.SourceVersionLabel,
			"generated_version_id": binding.GeneratedVersionId, "generated_version_label": binding.GeneratedVersionLabel}
	}
	return output
}

func stageRunOutput(stage model.PipelineStageRun) map[string]any {
	return map[string]any{
		"id": stage.Id, "pipeline_run_id": stage.PipelineRunId, "stage_id": stage.StageId, "stage_name": stage.StageName,
		"status": stage.Status, "started_at": formatTimePointer(stage.StartedAt), "finished_at": formatTimePointer(stage.FinishedAt),
		"exit_code": stage.ExitCode, "error_message": stage.ErrorMessage,
	}
}

func ciArtifactOutput(item model.RegistryArtifact) map[string]any {
	return map[string]any{
		"id": item.Id, "project_id": item.ProjectId, "storage_type": item.StorageType, "artifact_registry_id": item.ArtifactRegistryId, "artifact_registry_name": item.ArtifactRegistryName,
		"registry_host": item.RegistryHost, "registry_namespace": item.RegistryNamespace, "image_name": item.ImageName, "tag": item.Tag,
		"image_ref": item.ImageRef, "remote_digest": item.RemoteDigest, "local_image_sha256": item.LocalImageSha256, "name": item.Name,
		"pipeline_run_id": item.PipelineRunId, "pipeline_run_exists": item.PipelineRunExists, "repository_id": item.RepositoryId,
		"repository_name": item.RepositoryName, "pipeline_id": item.PipelineId, "pipeline_name": item.PipelineName,
		"pipeline_stage_id": item.PipelineStageId, "stage_name": item.StageName, "source_commit_sha": item.SourceCommitSha,
		"application_id": item.ApplicationId, "application_name": item.ApplicationName, "source_version_id": item.SourceVersionId,
		"source_version_label": item.SourceVersionLabel, "generated_version_id": item.GeneratedVersionId, "generated_version_label": item.GeneratedVersionLabel,
		"version_component_id": item.VersionComponentId, "version_component_name": item.VersionComponentName, "created_at": formatTime(item.CreatedAt),
	}
}

func ciPipelineRunOutputItem(item model.PipelineRunOutput) map[string]any {
	return map[string]any{
		"id": item.Id, "project_id": item.ProjectId, "pipeline_run_id": item.PipelineRunId, "repository_id": item.RepositoryId,
		"repository_name": item.RepositoryName, "pipeline_id": item.PipelineId, "pipeline_name": item.PipelineName,
		"pipeline_stage_id": item.PipelineStageId, "stage_name": item.StageName, "collector": item.Collector, "name": item.Name,
		"location": item.Location, "value": item.Value, "value_format": item.ValueFormat,
		"created_at": formatTime(item.CreatedAt),
	}
}

func stageTemplatePreviewOutput(preview pipelinedto.PipelineStageTemplateUpdatePreview) map[string]any {
	return map[string]any{
		"available": preview.Available, "node": stageNodeOutput(preview.Node), "differences": mapItems(preview.Differences, stageDifferenceOutput),
		"expected_source_template_stage_version": preview.ExpectedSourceTemplateVersion, "target_template_stage_version": preview.TargetTemplateVersion,
	}
}

func pipelineTemplatePreviewOutput(preview pipelinedto.PipelineTemplateUpdatePreview) map[string]any {
	stages := mapItems(preview.Stages, func(stage pipelinedto.PipelineTemplateStageUpdate) map[string]any {
		return map[string]any{
			"stage_id": stage.StageId, "source_template_stage_id": stage.SourceTemplateStageId, "status": stage.Status,
			"current_version": stage.CurrentVersion, "target_version": stage.TargetVersion, "differences": mapItems(stage.Differences, stageDifferenceOutput),
		}
	})
	variables := mapItems(preview.Variables, func(variable pipelinedto.PipelineTemplateVariableUpdate) map[string]any {
		return map[string]any{"name": variable.Name, "stage_id": variable.StageId, "status": variable.Status}
	})
	return map[string]any{
		"available": preview.Available, "expected_pipeline_version": preview.ExpectedPipelineVersion, "expected_source_template_version": preview.ExpectedSourceTemplateVersion,
		"target_source_template_version": preview.TargetSourceTemplateVersion, "source_template_name": preview.SourceTemplateName,
		"stages": stages, "variables": variables, "conflicts": preview.Conflicts,
	}
}
