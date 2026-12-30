package pipelinesvc

import (
	"context"
	"errors"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ImportPipelineStage(ctx context.Context, userId string, projectId string, pipelineId string, input pipelinedto.PipelineStageImportInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	template, err := s.loadPipelineStageTemplate(ctx, projectId, input.SourceTemplateStageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	name, description, dependsOn, err := importNodeFields(template, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	templateCache := map[string]*model.PipelineStage{template.Id: &template}
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		artifacts, err := templateStageArtifactsJSON(template)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		references = append(references, model.PipelineStageReference{Id: idutil.NewId(), PipelineId: pipeline.Id, SourceTemplateStageId: template.Id, SourceTemplateStageName: template.Name, SourceTemplateStageVersion: requiredStageVersion(template), SourceTemplateStageDescription: template.Description, Name: name, Image: template.Image, Script: template.Script, Description: description, Artifacts: artifacts, DependsOn: dependsOn, SortOrder: input.SortOrder})
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+name+"' already exists")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to import pipeline stage", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
			templateCache: templateCache,
		})
	}
	if pipeline.Kind != model.PipelineKindApplication {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "unknown pipeline kind")
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	pipelineIdCopy, sourceId, sourceName, sourceDescription := pipeline.Id, template.Id, template.Name, template.Description
	version := requiredStageVersion(template)
	artifacts, err := templateStageArtifactsJSON(template)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	stages = append(stages, model.PipelineStage{Id: idutil.NewId(), ProjectId: projectId, Kind: model.PipelineStageKindApplication, PipelineId: &pipelineIdCopy, Name: name, Image: template.Image, Script: template.Script, Description: description, SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageVersion: &version, SourceTemplateStageDescription: &sourceDescription, Artifacts: &artifacts, DependsOn: &dependsOn, SortOrder: input.SortOrder})
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+name+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to import pipeline stage", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:          repo,
		stages:        stages,
		hasStages:     true,
		templateCache: templateCache,
	})
}

func (s Service) UpdatePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		if input.Image != nil || input.Script != nil || input.ArchiveBindings != nil {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "template pipeline stage references only accept name, description, dependencies, and sort order")
		}
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		changed, found, err := applyTemplateReferenceUpdate(references, stageId, input)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if !found {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if changed {
			pipeline.Version++
			if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
				if errors.Is(err, repository.ErrDuplicate) {
					return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
				}
				return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage", err)
			}
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
		})
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	changed, found, err := applyApplicationStageUpdate(stages, stageId, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if changed {
		pipeline.Version++
		if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
			}
			if errors.Is(err, repository.ErrMissingReference) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage", err)
		}
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:      repo,
		stages:    stages,
		hasStages: true,
	})
}

func (s Service) DeletePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		stageName, dependentStageName, err := templateStageDeletionDependency(references, stageId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if stageName == "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		if dependentStageName != "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Cannot delete stage "+stageName+" because stage "+dependentStageName+" depends on it")
		}
		remaining, found := removeTemplateReference(references, stageId)
		if !found {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		pipeline.VariableDeclarations, err = removePipelineVariablesForStage(pipeline.VariableDeclarations, stageId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if err := validateTemplatePipelineConfiguration(pipeline, remaining); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, remaining); err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    remaining,
			hasReferences: true,
		})
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	stageName, dependentStageName, err := applicationStageDeletionDependency(stages, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if stageName == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	if dependentStageName != "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Cannot delete stage "+stageName+" because stage "+dependentStageName+" depends on it")
	}
	remaining, found := removeApplicationStage(stages, stageId)
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	pipeline.VariableDeclarations, err = removePipelineVariablesForStage(pipeline.VariableDeclarations, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	mappings, err := componentMappingsForStages(remaining)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if len(mappings) == 0 {
		pipeline.VersionForkStrategy, pipeline.FixedVersionId, pipeline.FixedVersionLabel = nil, nil, nil
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, remaining, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, remaining); err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:      repo,
		stages:    remaining,
		hasStages: true,
	})
}
