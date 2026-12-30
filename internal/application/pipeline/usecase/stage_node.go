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
	if pipeline.Kind != model.PipelineKindTemplate && pipeline.Kind != model.PipelineKindApplication {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "unknown pipeline kind")
	}
	template, err := s.loadPipelineStageTemplate(ctx, input.SourceTemplateStageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	name, description, dependsOn, err := importNodeFields(template, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	artifacts, err := templateStageArtifactsJSON(template)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	nodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	sourceId, sourceName, sourceDescription, sourceVersion := template.Id, template.Name, template.Description, template.Version
	nodes = append(nodes, model.PipelineStageNode{
		Id:                             idutil.NewId(),
		PipelineId:                     pipeline.Id,
		SourceTemplateStageId:          &sourceId,
		SourceTemplateStageName:        &sourceName,
		SourceTemplateStageVersion:     &sourceVersion,
		SourceTemplateStageDescription: &sourceDescription,
		Name:                           name,
		Image:                          template.Image,
		Script:                         template.Script,
		Description:                    description,
		Artifacts:                      artifacts,
		DependsOn:                      dependsOn,
		SortOrder:                      input.SortOrder,
	})
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdatePipelineWithStageNodes(ctx, projectId, pipeline, nodes); err != nil {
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
		nodes:         nodes,
		hasNodes:      true,
		templateCache: map[string]*model.PipelineStageTemplate{template.Id: &template},
	})
}

func (s Service) UpdatePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindTemplate && (input.Image != nil || input.Script != nil || input.ArchiveBindings != nil) {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "template pipeline stage references only accept name, description, dependencies, and sort order")
	}
	nodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	changed, found, err := applyStageNodeUpdate(nodes, stageId, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if changed {
		pipeline.Version++
		if err := s.pipeline.UpdatePipelineWithStageNodes(ctx, projectId, pipeline, nodes); err != nil {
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
		repo:     repo,
		nodes:    nodes,
		hasNodes: true,
	})
}

func (s Service) DeletePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	nodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	stageName, dependentStageName, err := stageNodeDeletionDependency(nodes, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if stageName == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	if dependentStageName != "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Cannot delete stage "+stageName+" because stage "+dependentStageName+" depends on it")
	}
	remaining, found := removeStageNode(nodes, stageId)
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	pipeline.VariableDeclarations, err = removePipelineVariablesForStage(pipeline.VariableDeclarations, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindApplication {
		mappings, err := componentMappingsForStageNodes(pipeline, remaining)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if len(mappings) == 0 {
			pipeline.VersionForkStrategy, pipeline.FixedVersionId, pipeline.FixedVersionLabel = nil, nil, nil
		}
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, remaining, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdatePipelineWithStageNodes(ctx, projectId, pipeline, remaining); err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:     repo,
		nodes:    remaining,
		hasNodes: true,
	})
}
