package pipelinesvc

import (
	"context"
	"errors"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) PipelineStageTemplateUpdatePreview(ctx context.Context, userId string, projectId string, pipelineId string, stageId string) (pipelinedto.PipelineStageTemplateUpdatePreview, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
	}
	target, err := s.loadStageNodeTarget(ctx, projectId, pipeline, stageId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
	}
	if target.template == nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{Available: false, Node: target.node}, nil
	}
	template := *target.template
	if template.Version == nil || *template.Version <= target.node.Node.SourceTemplateStageVersion {
		return pipelinedto.PipelineStageTemplateUpdatePreview{Available: false, Node: target.node, CurrentTemplate: template}, nil
	}
	differences := templateDifferences(target.node.Node, template)
	if pipeline.Kind == model.PipelineKindApplication {
		if _, err := mergeTemplateStageArtifacts(template, target.node.Node.Artifacts); err != nil {
			return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
		}
	}
	return pipelinedto.PipelineStageTemplateUpdatePreview{
		Available:                     true,
		Node:                          target.node,
		CurrentTemplate:               template,
		ExpectedSourceTemplateVersion: target.node.Node.SourceTemplateStageVersion,
		TargetTemplateVersion:         *template.Version,
		Differences:                   differences,
	}, nil
}

func (s Service) ApplyPipelineStageTemplateUpdate(ctx context.Context, userId string, projectId string, pipelineId string, stageId string, input pipelinedto.PipelineStageTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	target, err := s.loadStageNodeTarget(ctx, projectId, pipeline, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if target.node.Node.SourceTemplateStageVersion != input.ExpectedSourceTemplateStageVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage source version changed; reload the template update preview")
	}
	if target.template == nil {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage template not found")
	}
	template := *target.template
	if template.Version == nil || *template.Version != input.TargetTemplateStageVersion || *template.Version <= target.node.Node.SourceTemplateStageVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage template version changed; reload the template update preview")
	}
	templateCache := map[string]*model.PipelineStage{template.Id: &template}
	if pipeline.Kind == model.PipelineKindTemplate {
		references := target.references
		artifacts, err := templateStageArtifactsJSON(template)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		references[target.index].Image = template.Image
		references[target.index].Script = template.Script
		references[target.index].Artifacts = artifacts
		references[target.index].SourceTemplateStageName = template.Name
		references[target.index].SourceTemplateStageDescription = template.Description
		references[target.index].SourceTemplateStageVersion = *template.Version
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage template", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
			templateCache: templateCache,
		})
	}
	stages := target.stages
	artifacts, err := mergeTemplateStageArtifacts(template, stages[target.index].Artifacts)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	stages[target.index].Image = template.Image
	stages[target.index].Script = template.Script
	stages[target.index].Artifacts = artifacts
	stages[target.index].SourceTemplateStageName = stringPtr(template.Name)
	stages[target.index].SourceTemplateStageDescription = stringPtr(template.Description)
	version := *template.Version
	stages[target.index].SourceTemplateStageVersion = &version
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
		if errors.Is(err, repository.ErrMissingReference) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
		}
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage template", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:          repo,
		stages:        stages,
		hasStages:     true,
		templateCache: templateCache,
	})
}

type stageNodeTarget struct {
	node       pipelinedto.PipelineStageNodeDetail
	template   *model.PipelineStage
	index      int
	references []model.PipelineStageReference
	stages     []model.PipelineStage
}

func (s Service) loadStageNodeTarget(ctx context.Context, projectId string, pipeline model.Pipeline, stageId string) (stageNodeTarget, error) {
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return stageNodeTarget{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		for index, reference := range references {
			if reference.Id != stageId {
				continue
			}
			template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, reference.SourceTemplateStageId)
			if err != nil {
				return stageNodeTarget{}, err
			}
			node, err := referenceNodeDetailWithTemplate(reference, template)
			if err != nil {
				return stageNodeTarget{}, err
			}
			return stageNodeTarget{node: node, template: template, index: index, references: references}, nil
		}
		return stageNodeTarget{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return stageNodeTarget{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	for index, stage := range stages {
		if stage.Id != stageId {
			continue
		}
		if stage.SourceTemplateStageId == nil {
			return stageNodeTarget{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, *stage.SourceTemplateStageId)
		if err != nil {
			return stageNodeTarget{}, err
		}
		node, err := applicationNodeDetailWithTemplate(stage, template)
		if err != nil {
			return stageNodeTarget{}, err
		}
		singleNode := []pipelinedto.PipelineStageNodeDetail{node}
		if err := s.populateArchiveRegistries(ctx, pipeline.Id, singleNode); err != nil {
			return stageNodeTarget{}, err
		}
		return stageNodeTarget{node: singleNode[0], template: template, index: index, stages: stages}, nil
	}
	return stageNodeTarget{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
}

func (s Service) loadOptionalPipelineStageTemplate(ctx context.Context, projectId string, templateId string) (*model.PipelineStage, error) {
	template, err := s.pipeline.PipelineStageTemplate(ctx, projectId, templateId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage template", err)
	}
	return &template, nil
}
