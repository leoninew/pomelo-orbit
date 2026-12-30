package pipelinesvc

import (
	"context"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (s Service) pipelineStageNodes(ctx context.Context, projectId string, pipeline model.Pipeline, opts pipelineDetailOptions) ([]pipelinedto.PipelineStageNodeDetail, []model.PipelineStage, error) {
	templateCache := opts.templateCache
	if templateCache == nil {
		templateCache = make(map[string]*model.PipelineStage)
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		references := opts.references
		if !opts.hasReferences {
			var err error
			references, err = s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
			if err != nil {
				return nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
			}
		}
		nodes := make([]pipelinedto.PipelineStageNodeDetail, 0, len(references))
		stageViews := make([]model.PipelineStage, 0, len(references))
		for _, reference := range references {
			template, err := s.loadCachedPipelineStageTemplate(ctx, projectId, reference.SourceTemplateStageId, templateCache)
			if err != nil {
				return nil, nil, err
			}
			node, err := referenceNodeDetailWithTemplate(reference, template)
			if err != nil {
				return nil, nil, err
			}
			nodes = append(nodes, node)
			artifacts := reference.Artifacts
			stageViews = append(stageViews, model.PipelineStage{Id: reference.Id, Name: reference.Name, Image: reference.Image, Script: reference.Script, Artifacts: &artifacts})
		}
		return nodes, stageViews, nil
	}
	stages := opts.stages
	if !opts.hasStages {
		var err error
		stages, err = s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
		if err != nil {
			return nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
		}
	}
	nodes := make([]pipelinedto.PipelineStageNodeDetail, 0, len(stages))
	for _, stage := range stages {
		if stage.SourceTemplateStageId == nil {
			return nil, nil, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadCachedPipelineStageTemplate(ctx, projectId, *stage.SourceTemplateStageId, templateCache)
		if err != nil {
			return nil, nil, err
		}
		node, err := applicationNodeDetailWithTemplate(stage, template)
		if err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, node)
	}
	if err := s.populateArchiveRegistries(ctx, pipeline.Id, nodes); err != nil {
		return nil, nil, err
	}
	return nodes, stages, nil
}

func (s Service) loadCachedPipelineStageTemplate(ctx context.Context, projectId string, templateId string, cache map[string]*model.PipelineStage) (*model.PipelineStage, error) {
	if cached, ok := cache[templateId]; ok {
		return cached, nil
	}
	template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, templateId)
	if err != nil {
		return nil, err
	}
	cache[templateId] = template
	return template, nil
}

func (s Service) populateArchiveRegistries(ctx context.Context, pipelineId string, nodes []pipelinedto.PipelineStageNodeDetail) error {
	var registries map[string]model.ArtifactRegistry
	for _, node := range nodes {
		for index := range node.Artifacts {
			output := &node.Artifacts[index]
			if output.RegistryId == nil {
				continue
			}
			if registries == nil {
				var err error
				registries, err = s.registries.ArtifactRegistriesByPipeline(ctx, pipelineId)
				if err != nil {
					return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline archive registries", err)
				}
			}
			if registry, ok := registries[*output.RegistryId]; ok {
				output.RegistryName, output.RegistryHost, output.RegistryNamespace = &registry.Name, &registry.Host, &registry.Namespace
			}
		}
	}
	return nil
}

func referenceNodeDetailWithTemplate(reference model.PipelineStageReference, template *model.PipelineStage) (pipelinedto.PipelineStageNodeDetail, error) {
	dependsOn, err := dependsOnFromJSON(reference.DependsOn)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactData := reference.Artifacts
	artifacts, err := pipelineStageArtifacts(model.PipelineStage{Artifacts: &artifactData})
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactViews := make([]pipelinedto.StageArtifactDetail, 0, len(artifacts))
	for _, artifact := range artifacts {
		artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{ArtifactConfig: pipelinedto.ArtifactConfig{Name: artifact.Name, Collector: artifact.Collector, Reference: artifact.Reference, Command: artifact.Command, Format: artifact.Format}})
	}
	node := model.PipelineStageNode{Id: reference.Id, NodeType: model.PipelineStageNodeTypeTemplateReference, PipelineId: reference.PipelineId, Name: reference.Name, Image: reference.Image, Script: reference.Script, Description: reference.Description, DependsOn: reference.DependsOn, SortOrder: reference.SortOrder, SourceTemplateStageId: reference.SourceTemplateStageId, SourceTemplateStageName: reference.SourceTemplateStageName, SourceTemplateStageVersion: reference.SourceTemplateStageVersion, SourceTemplateStageDescription: reference.SourceTemplateStageDescription, Artifacts: &artifactData, CreatedAt: reference.CreatedAt, UpdatedAt: reference.UpdatedAt}
	return applyLatestTemplateStageVersion(pipelinedto.PipelineStageNodeDetail{Node: node, Artifacts: artifactViews, DependsOn: dependsOn}, template), nil
}

func applicationNodeDetailWithTemplate(stage model.PipelineStage, template *model.PipelineStage) (pipelinedto.PipelineStageNodeDetail, error) {
	if stage.PipelineId == nil || stage.SourceTemplateStageId == nil || stage.SourceTemplateStageName == nil || stage.SourceTemplateStageVersion == nil || stage.SourceTemplateStageDescription == nil || stage.DependsOn == nil {
		return pipelinedto.PipelineStageNodeDetail{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
	}
	dependsOn, err := dependsOnFromJSON(*stage.DependsOn)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifacts, err := pipelineStageArtifacts(stage)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactViews := make([]pipelinedto.StageArtifactDetail, 0, len(artifacts))
	for _, artifact := range artifacts {
		artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{ArtifactConfig: artifact})
	}
	node := model.PipelineStageNode{Id: stage.Id, NodeType: model.PipelineStageNodeTypeApplication, PipelineId: *stage.PipelineId, Name: stage.Name, Image: stage.Image, Script: stage.Script, Description: stage.Description, DependsOn: *stage.DependsOn, SortOrder: stage.SortOrder, SourceTemplateStageId: *stage.SourceTemplateStageId, SourceTemplateStageName: *stage.SourceTemplateStageName, SourceTemplateStageVersion: *stage.SourceTemplateStageVersion, SourceTemplateStageDescription: *stage.SourceTemplateStageDescription, Artifacts: stage.Artifacts, CreatedAt: stage.CreatedAt, UpdatedAt: stage.UpdatedAt}
	return applyLatestTemplateStageVersion(pipelinedto.PipelineStageNodeDetail{Node: node, Artifacts: artifactViews, DependsOn: dependsOn}, template), nil
}

func applyLatestTemplateStageVersion(node pipelinedto.PipelineStageNodeDetail, template *model.PipelineStage) pipelinedto.PipelineStageNodeDetail {
	if template != nil && template.Version != nil && *template.Version > node.Node.SourceTemplateStageVersion {
		version := *template.Version
		node.LatestTemplateStageVersion = &version
	}
	return node
}

func templateDifferences(node model.PipelineStageNode, template model.PipelineStage) []pipelinedto.PipelineStageTemplateFieldDifference {
	candidates := []pipelinedto.PipelineStageTemplateFieldDifference{
		{Field: "name", Current: node.SourceTemplateStageName, Target: template.Name},
		{Field: "image", Current: node.Image, Target: template.Image},
		{Field: "script", Current: node.Script, Target: template.Script},
		{Field: "description", Current: node.SourceTemplateStageDescription, Target: template.Description},
		{Field: "artifacts", Current: artifactJSON(node.Artifacts), Target: artifactJSON(template.Artifacts)},
	}
	differences := make([]pipelinedto.PipelineStageTemplateFieldDifference, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Current != candidate.Target {
			differences = append(differences, candidate)
		}
	}
	return differences
}

func artifactJSON(value *string) string {
	if value == nil {
		return "[]"
	}
	return *value
}
