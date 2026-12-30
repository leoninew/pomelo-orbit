package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type pipelineValidationOptions struct {
	repo                  *model.Repository
	fixedVersionValidated bool
}

type validatedPipelineResources struct {
	repo     *model.Repository
	nodes    []model.PipelineStageNode
	hasNodes bool
}

func (s Service) validateStoredPipelineConfiguration(ctx context.Context, projectId string, pipeline model.Pipeline) (validatedPipelineResources, error) {
	nodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return validatedPipelineResources{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	if err != nil {
		return validatedPipelineResources{}, err
	}
	return validatedPipelineResources{repo: repo, nodes: nodes, hasNodes: true}, nil
}

func (s Service) validatePipelineConfiguration(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode) error {
	_, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	return err
}

func (s Service) validatePipelineConfigurationWithOptions(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode, opts pipelineValidationOptions) (*model.Repository, error) {
	if pipeline.Kind == model.PipelineKindTemplate {
		if pipeline.ApplicationId != nil || pipeline.RepositoryId != nil || pipeline.SourcePipelineId != nil || pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
			return nil, apperror.New(apperror.KindValidation, "template pipeline cannot have application bindings")
		}
	}
	definitions, err := pipelineStageNodeDefinitions(pipeline, nodes)
	if err != nil {
		return nil, err
	}
	if err := validatePipelineDAG(definitions); err != nil {
		return nil, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := validatePipelineVariableScopes(pipeline, definitions); err != nil {
		return nil, err
	}
	mappings := componentMappings(definitions)
	if pipeline.Kind == model.PipelineKindTemplate {
		if len(mappings) != 0 {
			return nil, apperror.New(apperror.KindValidation, "template artifact component_name must be empty")
		}
		return nil, pipelinevariable.ValidateNestedVariableValues(nil, pipeline, definitions)
	}
	if pipeline.Kind != model.PipelineKindApplication || pipeline.RepositoryId == nil || pipeline.RepositoryName == nil || pipeline.SourcePipelineId == nil || pipeline.SourceTemplateName == nil || pipeline.SourceTemplateVersion == nil {
		return nil, apperror.New(apperror.KindValidation, "application pipeline requires template and repository bindings")
	}
	if (pipeline.ApplicationId == nil) != (pipeline.ApplicationName == nil) {
		return nil, apperror.New(apperror.KindValidation, "application pipeline application binding is incomplete")
	}
	repo := opts.repo
	if repo == nil && s.repository != nil {
		value, err := s.repository.Repository(ctx, *pipeline.RepositoryId)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline repository", err)
		}
		if err == nil {
			repo = &value
		}
	}
	if err := pipelinevariable.ValidateNestedVariableValues(repo, pipeline, definitions); err != nil {
		return nil, err
	}
	if err := s.validateArchiveRegistryCredentials(ctx, definitions); err != nil {
		return nil, err
	}
	dockerArtifacts := dockerImageArtifacts(definitions)
	if pipeline.ApplicationId == nil {
		if len(mappings) != 0 {
			return nil, apperror.New(apperror.KindValidation, "component mappings require an application binding")
		}
		if pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
			return nil, apperror.New(apperror.KindValidation, "version strategy requires an application binding")
		}
		return repo, nil
	}
	if len(dockerArtifacts) == 0 {
		if pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
			return nil, apperror.New(apperror.KindValidation, "version strategy requires a Docker image artifact")
		}
		return repo, nil
	}
	if len(mappings) != len(dockerArtifacts) {
		return nil, apperror.New(apperror.KindValidation, "every Docker image artifact requires a component binding")
	}
	if pipeline.VersionForkStrategy == nil {
		return nil, apperror.New(apperror.KindValidation, "Docker image artifacts require a version strategy")
	}
	switch *pipeline.VersionForkStrategy {
	case model.VersionForkStrategyLatest:
		if pipeline.FixedVersionId != nil {
			return nil, apperror.New(apperror.KindValidation, "latest version strategy cannot set fixed_version_id")
		}
	case model.VersionForkStrategyFixed:
		if pipeline.FixedVersionId == nil || *pipeline.FixedVersionId == "" {
			return nil, apperror.New(apperror.KindValidation, "fixed version strategy requires fixed_version_id")
		}
		if !opts.fixedVersionValidated {
			if _, err := s.validateFixedVersion(ctx, projectId, pipeline); err != nil {
				return nil, err
			}
		}
	default:
		return nil, apperror.New(apperror.KindValidation, "version_fork_strategy must be latest or fixed")
	}
	stagesById := stageDefinitionsById(definitions)
	seen := map[string]struct{}{}
	for _, mapping := range mappings {
		if _, exists := seen[mapping.ComponentName]; exists {
			return nil, apperror.New(apperror.KindValidation, "component_name may only be mapped by one image artifact")
		}
		seen[mapping.ComponentName] = struct{}{}
		if _, err := sourceCommitArtifactForStage(mapping.Stage, stagesById); err != nil {
			return nil, apperror.New(apperror.KindValidation, fmt.Sprintf("stage %s artifact %s: %v", mapping.Stage.Name, mapping.Artifact.Name, err))
		}
	}
	if pipeline.FixedVersionId != nil {
		components, err := s.application.VersionComponentsByVersion(ctx, projectId, *pipeline.FixedVersionId)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load fixed version components", err)
		}
		for componentName := range seen {
			if !versionHasComponent(components, componentName) {
				return nil, apperror.New(apperror.KindValidation, "fixed version does not contain component "+componentName)
			}
		}
	}
	return repo, nil
}

func validatePipelineVariableScopes(pipeline model.Pipeline, stages []model.StageDefinition) error {
	variables, err := pipelinevariable.PipelineVariables(pipeline.VariableDeclarations)
	if err != nil {
		return err
	}
	variables, err = pipelinevariable.NormalizePipelineVariables(variables)
	if err != nil {
		return err
	}
	return pipelinevariable.ValidatePipelineVariableScopes(variables, stages)
}

func validatePipelineStageTemplate(template model.PipelineStageTemplate) error {
	if template.Id == "" || strings.TrimSpace(template.Name) == "" || strings.TrimSpace(template.Image) == "" || template.Version <= 0 {
		return apperror.New(apperror.KindValidation, "invalid pipeline stage template")
	}
	_, err := templateStageArtifacts(template.Artifacts)
	return err
}

func validateStageNode(pipeline model.Pipeline, node model.PipelineStageNode) error {
	if pipeline.Kind == model.PipelineKindTemplate {
		if node.Id == "" || node.PipelineId != pipeline.Id || node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" || node.SourceTemplateStageName == nil || strings.TrimSpace(*node.SourceTemplateStageName) == "" || node.SourceTemplateStageVersion == nil || *node.SourceTemplateStageVersion <= 0 || strings.TrimSpace(node.Name) == "" || strings.TrimSpace(node.Image) == "" || strings.TrimSpace(node.Artifacts) == "" || node.SortOrder < 0 {
			return apperror.New(apperror.KindValidation, "invalid template pipeline stage reference")
		}
		return nil
	}
	if node.Id == "" || node.PipelineId == "" || strings.TrimSpace(node.Name) == "" || strings.TrimSpace(node.Image) == "" || strings.TrimSpace(node.Artifacts) == "" || strings.TrimSpace(node.DependsOn) == "" || node.SortOrder < 0 {
		return apperror.New(apperror.KindValidation, "invalid application pipeline stage")
	}
	if node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" || node.SourceTemplateStageName == nil || strings.TrimSpace(*node.SourceTemplateStageName) == "" || node.SourceTemplateStageVersion == nil || *node.SourceTemplateStageVersion <= 0 {
		return apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
	}
	return nil
}

func validateJSONArray(value, field string) error {
	var items []json.RawMessage
	if strings.TrimSpace(value) == "" || json.Unmarshal([]byte(value), &items) != nil || items == nil {
		return apperror.New(apperror.KindValidation, field+" must be a JSON array")
	}
	return nil
}

func validatePipelineDAG(stages []model.StageDefinition) error {
	byId := make(map[string]model.StageDefinition, len(stages))
	names := map[string]struct{}{}
	for _, stage := range stages {
		if stage.Id == "" || stage.Name == "" {
			return errors.New("pipeline stage id and name are required")
		}
		if _, exists := byId[stage.Id]; exists {
			return fmt.Errorf("duplicate pipeline stage %s", stage.Id)
		}
		if _, exists := names[stage.Name]; exists {
			return fmt.Errorf("duplicate pipeline stage name %s", stage.Name)
		}
		byId[stage.Id], names[stage.Name] = stage, struct{}{}
	}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visiting[id] {
			return errors.New("pipeline stage dependencies contain a cycle")
		}
		if visited[id] {
			return nil
		}
		stage, exists := byId[id]
		if !exists {
			return fmt.Errorf("pipeline stage dependency %s does not exist", id)
		}
		visiting[id] = true
		for _, dependency := range stage.DependsOn {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		visiting[id], visited[id] = false, true
		return nil
	}
	for _, stage := range stages {
		if err := visit(stage.Id); err != nil {
			return err
		}
	}
	return nil
}
