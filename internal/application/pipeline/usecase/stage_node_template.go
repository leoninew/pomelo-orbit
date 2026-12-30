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
	sourceVersion := valueOrZero(target.node.Node.SourceTemplateStageVersion)
	if template.Version <= sourceVersion {
		return pipelinedto.PipelineStageTemplateUpdatePreview{Available: false, Node: target.node, CurrentTemplate: template}, nil
	}
	differences := templateDifferences(target.node.Node, template)
	if pipeline.Kind == model.PipelineKindApplication {
		if _, err := mergeTemplateStageArtifacts(template.Artifacts, target.node.Node.Artifacts); err != nil {
			return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
		}
	}
	return pipelinedto.PipelineStageTemplateUpdatePreview{
		Available:                     true,
		Node:                          target.node,
		CurrentTemplate:               template,
		ExpectedSourceTemplateVersion: sourceVersion,
		TargetTemplateVersion:         template.Version,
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
	sourceVersion := valueOrZero(target.node.Node.SourceTemplateStageVersion)
	if sourceVersion != input.ExpectedSourceTemplateStageVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage source version changed; reload the template update preview")
	}
	if target.template == nil {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage template not found")
	}
	template := *target.template
	if template.Version != input.TargetTemplateStageVersion || template.Version <= sourceVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage template version changed; reload the template update preview")
	}
	nodes := target.nodes
	var artifacts string
	if pipeline.Kind == model.PipelineKindTemplate {
		artifacts, err = templateStageArtifactsJSON(template)
	} else {
		artifacts, err = mergeTemplateStageArtifacts(template.Artifacts, nodes[target.index].Artifacts)
	}
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	nodes[target.index].Image = template.Image
	nodes[target.index].Script = template.Script
	nodes[target.index].Artifacts = artifacts
	nodes[target.index].SourceTemplateStageName = stringPtr(template.Name)
	nodes[target.index].SourceTemplateStageDescription = stringPtr(template.Description)
	nodes[target.index].SourceTemplateStageVersion = intPtr(template.Version)

	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdatePipelineWithStageNodes(ctx, projectId, pipeline, nodes); err != nil {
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
		nodes:         nodes,
		hasNodes:      true,
		templateCache: map[string]*model.PipelineStageTemplate{template.Id: &template},
	})
}

type stageNodeTarget struct {
	node     pipelinedto.PipelineStageNodeDetail
	template *model.PipelineStageTemplate
	index    int
	nodes    []model.PipelineStageNode
}

func (s Service) loadStageNodeTarget(ctx context.Context, projectId string, pipeline model.Pipeline, stageId string) (stageNodeTarget, error) {
	nodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return stageNodeTarget{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	for index, node := range nodes {
		if node.Id != stageId {
			continue
		}
		if node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" {
			return stageNodeTarget{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadOptionalPipelineStageTemplate(ctx, *node.SourceTemplateStageId)
		if err != nil {
			return stageNodeTarget{}, err
		}
		detail, err := stageNodeDetailWithTemplate(pipeline.Kind, node, template)
		if err != nil {
			return stageNodeTarget{}, err
		}
		if pipeline.Kind == model.PipelineKindApplication {
			singleNode := []pipelinedto.PipelineStageNodeDetail{detail}
			if err := s.populateArchiveRegistries(ctx, pipeline.Id, singleNode); err != nil {
				return stageNodeTarget{}, err
			}
			detail = singleNode[0]
		}
		return stageNodeTarget{node: detail, template: template, index: index, nodes: nodes}, nil
	}
	return stageNodeTarget{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
}

func (s Service) loadOptionalPipelineStageTemplate(ctx context.Context, templateId string) (*model.PipelineStageTemplate, error) {
	template, err := s.pipeline.PipelineStageTemplate(ctx, templateId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage template", err)
	}
	return &template, nil
}
