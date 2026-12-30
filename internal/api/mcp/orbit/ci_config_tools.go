package orbit

import (
	"context"

	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func memberScoped[Input any](c *core, handle func(context.Context, string, string, Input) (map[string]any, error)) toolHandler[Input] {
	return func(ctx context.Context, input Input) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		return handle(ctx, c.actorUserId(), projectId, input)
	}
}

func (c *core) registerRepositoryTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_repositories", "List shared repositories visible to members of the selected Project.", memberScoped(c, func(ctx context.Context, actor, project string, input ciListInput) (map[string]any, error) {
		page, err := c.deps.Repository.ListRepositories(ctx, actor, project, input.Page, input.PerPage, input.Search)
		if err != nil {
			return nil, err
		}
		return ciPageOutput("repositories", page, repositoryOutput), nil
	}))
	addReadTool(reg, "orbit_get_repository", "Read one shared repository and its configured variables.", memberScoped(c, func(ctx context.Context, actor, project string, input repositoryIdInput) (map[string]any, error) {
		detail, err := c.deps.Repository.RepositoryForUser(ctx, actor, project, input.RepositoryId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"repository": repositoryDetailOutput(detail)}, nil
	}))
	addWriteTool(reg, "orbit_create_repository", "Create a shared repository for use by pipelines across Projects.", memberScoped(c, func(ctx context.Context, actor, project string, input repositoryCreateInput) (map[string]any, error) {
		detail, err := c.deps.Repository.CreateRepository(ctx, actor, repositorydto.RepositoryCreateInput{
			ProjectId: project, Name: input.Name, Code: input.Code, RepositoryType: input.RepositoryType, RepositoryUrl: input.RepositoryUrl,
			GitCredentialId: input.GitCredentialId, DefaultBranch: input.DefaultBranch, VariableOverrides: mapItems(input.VariableOverrides, repositoryVariableFields.declaration),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_repository", map[string]string{"repository_id": detail.Repository.Id}, map[string]any{"repository": repositoryDetailOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_update_repository", "Update a shared repository. Supplied variable_overrides replace its overrides.", memberScoped(c, func(ctx context.Context, actor, project string, input repositoryUpdateInput) (map[string]any, error) {
		if input.Name == nil && input.RepositoryType == nil && input.RepositoryUrl == nil && input.GitCredentialId == nil && input.DefaultBranch == nil && input.VariableOverrides == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one repository field must be supplied")
		}
		detail, err := c.deps.Repository.UpdateRepository(ctx, actor, project, input.RepositoryId, repositorydto.RepositoryUpdateInput{
			Name: input.Name, RepositoryType: input.RepositoryType, RepositoryUrl: input.RepositoryUrl, GitCredentialId: input.GitCredentialId,
			DefaultBranch: input.DefaultBranch, VariableOverrides: mapOptionalItems(input.VariableOverrides, repositoryVariableFields.declaration),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_repository", map[string]string{"repository_id": detail.Repository.Id}, map[string]any{"repository": repositoryDetailOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_delete_repository", "Delete a shared repository.", memberScoped(c, func(ctx context.Context, actor, project string, input repositoryIdInput) (map[string]any, error) {
		if err := c.deps.Repository.DeleteRepository(ctx, actor, project, input.RepositoryId); err != nil {
			return nil, err
		}
		return writeResult("delete_repository", map[string]string{"repository_id": input.RepositoryId}, nil), nil
	}))
}

func (c *core) registerCredentialTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_credentials", "List shared credential metadata, optionally filtered by type.", memberScoped(c, func(ctx context.Context, actor, project string, input credentialListInput) (map[string]any, error) {
		page, err := c.deps.Credential.ListCredentials(ctx, actor, project, input.Page, input.PerPage, input.Search, input.Type)
		if err != nil {
			return nil, err
		}
		return ciPageOutput("credentials", page, credentialMetadata), nil
	}))
	addReadTool(reg, "orbit_get_credential", "Read shared credential metadata by ID.", memberScoped(c, func(ctx context.Context, actor, project string, input credentialIdInput) (map[string]any, error) {
		value, err := c.deps.Credential.CredentialForUser(ctx, actor, project, input.CredentialId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"credential": credentialMetadata(value)}, nil
	}))
}

func (c *core) registerArtifactRegistryTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_artifact_registries", "List shared artifact registries.", memberScoped(c, func(ctx context.Context, actor, project string, input ciListInput) (map[string]any, error) {
		page, err := c.deps.ArtifactRegistry.List(ctx, actor, project, input.Page, input.PerPage, input.Search)
		if err != nil {
			return nil, err
		}
		return ciPageOutput("artifact_registries", page, artifactRegistryOutput), nil
	}))
	addReadTool(reg, "orbit_get_artifact_registry", "Read one shared artifact registry.", memberScoped(c, func(ctx context.Context, actor, project string, input artifactRegistryIdInput) (map[string]any, error) {
		value, err := c.deps.ArtifactRegistry.Get(ctx, actor, project, input.RegistryId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"artifact_registry": artifactRegistryOutput(value)}, nil
	}))
	addWriteTool(reg, "orbit_create_artifact_registry", "Create a shared artifact registry with optional push and pull registry credential IDs.", memberScoped(c, func(ctx context.Context, actor, project string, input artifactRegistryCreateInput) (map[string]any, error) {
		value, err := c.deps.ArtifactRegistry.Create(ctx, actor, project, artifactregistrydto.CreateInput(input))
		if err != nil {
			return nil, err
		}
		return writeResult("create_artifact_registry", map[string]string{"registry_id": value.Id}, map[string]any{"artifact_registry": artifactRegistryOutput(value)}), nil
	}))
	addWriteTool(reg, "orbit_update_artifact_registry", "Update fields of a shared artifact registry. Pass an empty string for push_credential_id or pull_credential_id to clear it.", memberScoped(c, func(ctx context.Context, actor, project string, input artifactRegistryUpdateInput) (map[string]any, error) {
		if input.Name == nil && input.Host == nil && input.Namespace == nil && input.PushCredentialId == nil && input.PullCredentialId == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one artifact registry field must be supplied")
		}
		value, err := c.deps.ArtifactRegistry.Update(ctx, actor, project, input.RegistryId, artifactregistrydto.UpdateInput{
			Name:             input.Name,
			Host:             input.Host,
			Namespace:        input.Namespace,
			PushCredentialId: input.PushCredentialId,
			PullCredentialId: input.PullCredentialId,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_artifact_registry", map[string]string{"registry_id": value.Id}, map[string]any{"artifact_registry": artifactRegistryOutput(value)}), nil
	}))
	addWriteTool(reg, "orbit_delete_artifact_registry", "Delete a shared artifact registry.", memberScoped(c, func(ctx context.Context, actor, project string, input artifactRegistryIdInput) (map[string]any, error) {
		if err := c.deps.ArtifactRegistry.Delete(ctx, actor, project, input.RegistryId); err != nil {
			return nil, err
		}
		return writeResult("delete_artifact_registry", map[string]string{"registry_id": input.RegistryId}, nil), nil
	}))
}

func (c *core) registerPipelineStageTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_pipeline_stages", "List shared pipeline stage templates.", memberScoped(c, func(ctx context.Context, actor, project string, input ciListInput) (map[string]any, error) {
		page, err := c.deps.Pipeline.ListPipelineStageTemplates(ctx, actor, project, input.Page, input.PerPage, input.Search)
		if err != nil {
			return nil, err
		}
		return ciPageOutput("stages", page, stageTemplateOutput), nil
	}))
	addReadTool(reg, "orbit_get_pipeline_stage", "Read one shared pipeline stage template.", memberScoped(c, func(ctx context.Context, actor, project string, input stageIdInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.PipelineStageTemplateForUser(ctx, actor, project, input.StageId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"stage": stageTemplateOutput(detail)}, nil
	}))
	addWriteTool(reg, "orbit_create_pipeline_stage", "Create a shared pipeline stage template and declare its artifact outputs.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineStageCreateInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.CreatePipelineStageTemplate(ctx, actor, pipelinedto.PipelineStageTemplateCreateInput{
			ProjectId: project, Name: input.Name, Image: input.Image, Script: input.Script, Description: input.Description, Artifacts: mapItems(input.Artifacts, stageArtifactFields.config),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_pipeline_stage", map[string]string{"stage_id": detail.Stage.Id}, map[string]any{"stage": stageTemplateOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_update_pipeline_stage", "Update a shared stage template. Supplied artifacts replace its output declarations.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineStageUpdateInput) (map[string]any, error) {
		if input.Name == nil && input.Image == nil && input.Script == nil && input.Description == nil && input.Artifacts == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one stage template field must be supplied")
		}
		detail, err := c.deps.Pipeline.UpdatePipelineStageTemplate(ctx, actor, project, input.StageId, pipelinedto.PipelineStageTemplateUpdateInput{
			Name: input.Name, Image: input.Image, Script: input.Script, Description: input.Description, Artifacts: mapOptionalItems(input.Artifacts, stageArtifactFields.config),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_pipeline_stage", map[string]string{"stage_id": detail.Stage.Id}, map[string]any{"stage": stageTemplateOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_delete_pipeline_stage", "Delete a shared pipeline stage template.", memberScoped(c, func(ctx context.Context, actor, project string, input stageIdInput) (map[string]any, error) {
		if err := c.deps.Pipeline.DeletePipelineStageTemplate(ctx, actor, project, input.StageId); err != nil {
			return nil, err
		}
		return writeResult("delete_pipeline_stage", map[string]string{"stage_id": input.StageId}, nil), nil
	}))
}

func (c *core) registerPipelineTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_pipelines", "List shared pipeline templates and application pipelines in the selected Project. Filter by kind template or application.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineListInput) (map[string]any, error) {
		page, err := c.deps.Pipeline.ListPipelines(ctx, actor, project, input.Kind, input.Page, input.PerPage, input.Search)
		if err != nil {
			return nil, err
		}
		return ciPageOutput("pipelines", page, pipelineOutput), nil
	}))
	addReadTool(reg, "orbit_get_pipeline", "Read a pipeline definition, stage nodes and variable configuration.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineIdInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.PipelineForUser(ctx, actor, project, input.PipelineId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"pipeline": pipelineOutput(detail)}, nil
	}))
	addWriteTool(reg, "orbit_create_pipeline", "Create a shared pipeline template. Use orbit_instantiate_pipeline for a Project pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineCreateInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.CreatePipeline(ctx, actor, pipelinedto.PipelineCreateInput{
			ProjectId: project, Kind: input.Kind, Name: input.Name, Description: input.Description, VariableDeclarations: mapItems(input.VariableDeclarations, pipelineVariableFields.declaration),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_pipeline", map[string]string{"pipeline_id": detail.Pipeline.Id}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_update_pipeline", "Update pipeline fields. Supplied variable_declarations replace its declarations. application_id binds an unbound Project pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineUpdateInput) (map[string]any, error) {
		if input.Name == nil && input.Description == nil && input.ApplicationId == nil && input.VariableDeclarations == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one pipeline field must be supplied")
		}
		detail, err := c.deps.Pipeline.UpdatePipeline(ctx, actor, project, input.PipelineId, pipelinedto.PipelineUpdateInput{
			Name: input.Name, Description: input.Description, ApplicationId: input.ApplicationId, VariableDeclarations: mapOptionalItems(input.VariableDeclarations, pipelineVariableFields.declaration),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_pipeline", map[string]string{"pipeline_id": detail.Pipeline.Id}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_delete_pipeline", "Delete the specified pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineIdInput) (map[string]any, error) {
		if err := c.deps.Pipeline.DeletePipeline(ctx, actor, project, input.PipelineId); err != nil {
			return nil, err
		}
		return writeResult("delete_pipeline", map[string]string{"pipeline_id": input.PipelineId}, nil), nil
	}))
	addWriteTool(reg, "orbit_instantiate_pipeline", "Instantiate a shared pipeline template for a repository in the selected Project.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineInstantiateInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.InstantiatePipeline(ctx, actor, project, input.PipelineId, pipelinedto.PipelineInstantiateInput{
			Name: input.Name, Description: input.Description, ApplicationId: input.ApplicationId, RepositoryId: input.RepositoryId, VersionForkStrategy: input.VersionForkStrategy,
			FixedVersionId: input.FixedVersionId, ArtifactBindings: mapItems(input.ArtifactBindings, func(fields artifactBindingFields) pipelinedto.PipelineArtifactBinding {
				return pipelinedto.PipelineArtifactBinding(fields)
			}),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("instantiate_pipeline", map[string]string{"source_pipeline_id": input.PipelineId, "pipeline_id": detail.Pipeline.Id}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	c.registerPipelineNodeTools(reg)
	c.registerPipelineTemplateUpdateTools(reg)
	addReadTool(reg, "orbit_get_pipeline_snapshot", "Read an immutable pipeline snapshot by snapshot ID.", memberScoped(c, func(ctx context.Context, actor, project string, input snapshotIdInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.PipelineSnapshotForUser(ctx, actor, project, input.SnapshotId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"snapshot": pipelineSnapshotOutput(detail)}, nil
	}))
}

func (c *core) registerPipelineNodeTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_import_pipeline_stage", "Import a shared stage template as a node in a pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineStageImportInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.ImportPipelineStage(ctx, actor, project, input.PipelineId, pipelinedto.PipelineStageImportInput{
			SourceTemplateStageId: input.SourceTemplateStageId, Name: input.Name, Description: input.Description, DependsOn: input.DependsOn, SortOrder: input.SortOrder,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("import_pipeline_stage", map[string]string{"pipeline_id": detail.Pipeline.Id, "source_template_stage_id": input.SourceTemplateStageId}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_update_pipeline_stage_node", "Update a pipeline node. Supplied depends_on and archive_bindings lists replace their existing values.", memberScoped(c, func(ctx context.Context, actor, project string, input stageNodeUpdateInput) (map[string]any, error) {
		if input.Name == nil && input.Image == nil && input.Script == nil && input.Description == nil && input.DependsOn == nil && input.SortOrder == nil && input.ArchiveBindings == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one stage node field must be supplied")
		}
		detail, err := c.deps.Pipeline.UpdatePipelineStageNode(ctx, actor, project, input.PipelineId, input.StageId, pipelinedto.PipelineStageNodeUpdateInput{
			Name: input.Name, Image: input.Image, Script: input.Script, Description: input.Description, DependsOn: input.DependsOn, SortOrder: input.SortOrder,
			ArchiveBindings: mapOptionalItems(input.ArchiveBindings, func(fields archiveBindingFields) pipelinedto.ArchiveBinding {
				return pipelinedto.ArchiveBinding(fields)
			}),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_pipeline_stage_node", map[string]string{"pipeline_id": detail.Pipeline.Id, "stage_id": input.StageId}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	addWriteTool(reg, "orbit_delete_pipeline_stage_node", "Remove a node from its pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input stageNodeIdInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.DeletePipelineStageNode(ctx, actor, project, input.PipelineId, input.StageId)
		if err != nil {
			return nil, err
		}
		return writeResult("delete_pipeline_stage_node", map[string]string{"pipeline_id": detail.Pipeline.Id, "stage_id": input.StageId}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
}

func (c *core) registerPipelineTemplateUpdateTools(reg toolRegistry) {
	addReadTool(reg, "orbit_preview_pipeline_template_update", "Preview template changes, conflicts and version numbers for updating a Project pipeline.", memberScoped(c, func(ctx context.Context, actor, project string, input pipelineIdInput) (map[string]any, error) {
		preview, err := c.deps.Pipeline.PipelineTemplateUpdatePreviewForUser(ctx, actor, project, input.PipelineId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"preview": pipelineTemplatePreviewOutput(preview)}, nil
	}))
	addWriteTool(reg, "orbit_apply_pipeline_template_update", "Apply an update using the versions from orbit_preview_pipeline_template_update.", memberScoped(c, func(ctx context.Context, actor, project string, input applyPipelineTemplateInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.ApplyPipelineTemplateUpdate(ctx, actor, project, input.PipelineId, pipelinedto.PipelineTemplateApplyUpdateInput{
			ExpectedPipelineVersion: input.ExpectedPipelineVersion, ExpectedSourceTemplateVersion: input.ExpectedSourceTemplateVersion, TargetSourceTemplateVersion: input.TargetSourceTemplateVersion,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("apply_pipeline_template_update", map[string]string{"pipeline_id": detail.Pipeline.Id}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
	addReadTool(reg, "orbit_preview_pipeline_stage_template_update", "Preview changes and version numbers for updating one node from its stage template.", memberScoped(c, func(ctx context.Context, actor, project string, input stageNodeIdInput) (map[string]any, error) {
		preview, err := c.deps.Pipeline.PipelineStageTemplateUpdatePreview(ctx, actor, project, input.PipelineId, input.StageId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"preview": stageTemplatePreviewOutput(preview)}, nil
	}))
	addWriteTool(reg, "orbit_apply_pipeline_stage_template_update", "Apply an update using the versions from orbit_preview_pipeline_stage_template_update.", memberScoped(c, func(ctx context.Context, actor, project string, input applyStageTemplateInput) (map[string]any, error) {
		detail, err := c.deps.Pipeline.ApplyPipelineStageTemplateUpdate(ctx, actor, project, input.PipelineId, input.StageId, pipelinedto.PipelineStageTemplateApplyUpdateInput{
			ExpectedSourceTemplateStageVersion: input.ExpectedSourceTemplateStageVersion, TargetTemplateStageVersion: input.TargetTemplateStageVersion,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("apply_pipeline_stage_template_update", map[string]string{"pipeline_id": detail.Pipeline.Id, "stage_id": input.StageId}, map[string]any{"pipeline": pipelineOutput(detail)}), nil
	}))
}
