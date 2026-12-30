package pipelinesvc

import (
	"context"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (s Service) pipelineStageNodes(ctx context.Context, projectId string, pipeline model.Pipeline, opts pipelineDetailOptions) ([]pipelinedto.PipelineStageNodeDetail, []model.PipelineStageNode, error) {
	templateCache := opts.templateCache
	if templateCache == nil {
		templateCache = make(map[string]*model.PipelineStageTemplate)
	}
	storedNodes := opts.nodes
	if !opts.hasNodes {
		var err error
		storedNodes, err = s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
		if err != nil {
			return nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
		}
	}
	details := make([]pipelinedto.PipelineStageNodeDetail, 0, len(storedNodes))
	for _, node := range storedNodes {
		if node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" {
			return nil, nil, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadCachedPipelineStageTemplate(ctx, *node.SourceTemplateStageId, templateCache)
		if err != nil {
			return nil, nil, err
		}
		detail, err := stageNodeDetailWithTemplate(pipeline.Kind, node, template)
		if err != nil {
			return nil, nil, err
		}
		details = append(details, detail)
	}
	if pipeline.Kind == model.PipelineKindApplication {
		if err := s.populateArchiveRegistries(ctx, pipeline.Id, details); err != nil {
			return nil, nil, err
		}
	}
	return details, storedNodes, nil
}

func (s Service) loadCachedPipelineStageTemplate(ctx context.Context, templateId string, cache map[string]*model.PipelineStageTemplate) (*model.PipelineStageTemplate, error) {
	if cached, ok := cache[templateId]; ok {
		return cached, nil
	}
	template, err := s.loadOptionalPipelineStageTemplate(ctx, templateId)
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
			applyArchiveRegistry(output, registries)
		}
	}
	return nil
}

func applyArchiveRegistriesToNodes(nodes []pipelinedto.PipelineStageNodeDetail, registries map[string]model.ArtifactRegistry) {
	if len(registries) == 0 {
		return
	}
	for _, node := range nodes {
		for index := range node.Artifacts {
			applyArchiveRegistry(&node.Artifacts[index], registries)
		}
	}
}

func applyArchiveRegistry(output *pipelinedto.StageArtifactDetail, registries map[string]model.ArtifactRegistry) {
	if output.RegistryId == nil {
		return
	}
	if registry, ok := registries[*output.RegistryId]; ok {
		output.RegistryName, output.RegistryHost, output.RegistryNamespace = &registry.Name, &registry.Host, &registry.Namespace
	}
}

func stageNodeDetailWithTemplate(pipelineKind string, node model.PipelineStageNode, template *model.PipelineStageTemplate) (pipelinedto.PipelineStageNodeDetail, error) {
	if node.PipelineId == "" || node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" || node.SourceTemplateStageName == nil || node.SourceTemplateStageVersion == nil {
		return pipelinedto.PipelineStageNodeDetail{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
	}
	dependsOn, err := dependsOnFromJSON(node.DependsOn)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifacts, err := stageNodeArtifacts(node.Artifacts)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	nodeType := model.PipelineStageNodeTypeApplication
	artifactViews := make([]pipelinedto.StageArtifactDetail, 0, len(artifacts))
	if pipelineKind == model.PipelineKindTemplate {
		nodeType = model.PipelineStageNodeTypeTemplateReference
		for _, artifact := range artifacts {
			artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{
				ArtifactConfig: pipelinedto.ArtifactConfig{
					Name: artifact.Name, Collector: artifact.Collector, Reference: artifact.Reference, Command: artifact.Command, Format: artifact.Format,
				},
			})
		}
	} else {
		for _, artifact := range artifacts {
			artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{ArtifactConfig: artifact})
		}
	}
	return applyLatestTemplateStageVersion(pipelinedto.PipelineStageNodeDetail{
		Node:      node,
		NodeType:  nodeType,
		Artifacts: artifactViews,
		DependsOn: dependsOn,
	}, template), nil
}

func applyLatestTemplateStageVersion(detail pipelinedto.PipelineStageNodeDetail, template *model.PipelineStageTemplate) pipelinedto.PipelineStageNodeDetail {
	if template != nil && template.Version > valueOrZero(detail.Node.SourceTemplateStageVersion) {
		version := template.Version
		detail.LatestTemplateStageVersion = &version
	}
	return detail
}

func templateDifferences(node model.PipelineStageNode, template model.PipelineStageTemplate) []pipelinedto.PipelineStageTemplateFieldDifference {
	candidates := []pipelinedto.PipelineStageTemplateFieldDifference{
		{Field: "name", Current: stringOrEmpty(node.SourceTemplateStageName), Target: template.Name},
		{Field: "image", Current: node.Image, Target: template.Image},
		{Field: "script", Current: node.Script, Target: template.Script},
		{Field: "description", Current: stringOrEmpty(node.SourceTemplateStageDescription), Target: template.Description},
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

func artifactJSON(value string) string {
	if strings.TrimSpace(value) == "" {
		return "[]"
	}
	return value
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
