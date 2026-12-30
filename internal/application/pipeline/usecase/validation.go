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
	repo          *model.Repository
	references    []model.PipelineStageReference
	hasReferences bool
	stages        []model.PipelineStage
	hasStages     bool
}

func (s Service) validateStoredPipelineConfiguration(ctx context.Context, projectId string, pipeline model.Pipeline) (validatedPipelineResources, error) {
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return validatedPipelineResources{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return validatedPipelineResources{}, err
		}
		return validatedPipelineResources{references: references, hasReferences: true}, nil
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return validatedPipelineResources{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return validatedPipelineResources{}, err
	}
	return validatedPipelineResources{repo: repo, stages: stages, hasStages: true}, nil
}

func (s Service) validatePipelineConfiguration(ctx context.Context, projectId string, pipeline model.Pipeline, stages []model.PipelineStage) error {
	_, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	return err
}

func (s Service) validatePipelineConfigurationWithOptions(ctx context.Context, projectId string, pipeline model.Pipeline, stages []model.PipelineStage, opts pipelineValidationOptions) (*model.Repository, error) {
	definitions, err := pipelineStageDefinitions(stages)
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
		if pipeline.ApplicationId != nil || pipeline.RepositoryId != nil || pipeline.SourcePipelineId != nil || pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
			return nil, apperror.New(apperror.KindValidation, "template pipeline cannot have application bindings")
		}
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
			if err := s.populateFixedVersionLabel(ctx, projectId, &pipeline); err != nil {
				return nil, err
			}
		}
	default:
		return nil, apperror.New(apperror.KindValidation, "version_fork_strategy must be latest or fixed")
	}
	seen := map[string]struct{}{}
	for _, mapping := range mappings {
		if _, exists := seen[mapping.ComponentName]; exists {
			return nil, apperror.New(apperror.KindValidation, "component_name may only be mapped by one image artifact")
		}
		seen[mapping.ComponentName] = struct{}{}
		if _, err := sourceCommitArtifactForStage(mapping.Stage, definitions); err != nil {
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

func validateTemplatePipelineConfiguration(pipeline model.Pipeline, references []model.PipelineStageReference) error {
	if pipeline.Kind != model.PipelineKindTemplate || pipeline.ApplicationId != nil || pipeline.RepositoryId != nil || pipeline.SourcePipelineId != nil || pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
		return apperror.New(apperror.KindValidation, "template pipeline cannot have application bindings")
	}
	definitions := make([]model.StageDefinition, 0, len(references))
	for _, reference := range references {
		if err := validatePipelineStageReference(pipeline, reference); err != nil {
			return err
		}
		artifacts := reference.Artifacts
		artifactDefinitions, err := templateStageArtifacts(model.PipelineStage{Artifacts: &artifacts})
		if err != nil {
			return err
		}
		dependsOn, err := dependsOnFromJSON(reference.DependsOn)
		if err != nil {
			return err
		}
		definitions = append(definitions, model.StageDefinition{Id: reference.Id, Name: reference.Name, Image: reference.Image, Script: reference.Script, Description: reference.Description, Artifacts: artifactDefinitions, DependsOn: dependsOn, SortOrder: reference.SortOrder})
	}
	if err := validatePipelineDAG(definitions); err != nil {
		return apperror.New(apperror.KindValidation, err.Error())
	}
	return pipelinevariable.ValidateNestedVariableValues(nil, pipeline, definitions)
}

func validatePipelineStageReference(pipeline model.Pipeline, reference model.PipelineStageReference) error {
	if reference.Id == "" || reference.PipelineId != pipeline.Id || reference.SourceTemplateStageId == "" || strings.TrimSpace(reference.SourceTemplateStageName) == "" || reference.SourceTemplateStageVersion <= 0 || strings.TrimSpace(reference.Name) == "" || strings.TrimSpace(reference.Image) == "" || strings.TrimSpace(reference.Artifacts) == "" || reference.SortOrder < 0 {
		return apperror.New(apperror.KindValidation, "invalid template pipeline stage reference")
	}
	if err := validateJSONArray(reference.DependsOn, "depends_on"); err != nil {
		return err
	}
	artifacts := reference.Artifacts
	_, err := templateStageArtifacts(model.PipelineStage{Artifacts: &artifacts})
	return err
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

func validatePipelineStageTemplate(stage model.PipelineStage) error {
	if stage.Id == "" || stage.Kind != model.PipelineStageKindTemplate || strings.TrimSpace(stage.Name) == "" || strings.TrimSpace(stage.Image) == "" || stage.Version == nil || *stage.Version <= 0 || stage.SortOrder < 0 {
		return apperror.New(apperror.KindValidation, "invalid pipeline stage template")
	}
	if stage.PipelineId != nil || stage.SourceTemplateStageId != nil || stage.SourceTemplateStageName != nil || stage.SourceTemplateStageVersion != nil || stage.SourceTemplateStageDescription != nil || stage.DependsOn != nil {
		return apperror.New(apperror.KindValidation, "pipeline stage templates cannot contain pipeline configuration")
	}
	_, err := templateStageArtifacts(stage)
	return err
}

func validateApplicationPipelineStage(stage model.PipelineStage) error {
	if stage.Id == "" || stage.ProjectId == "" || stage.Kind != model.PipelineStageKindApplication || stage.PipelineId == nil || *stage.PipelineId == "" || strings.TrimSpace(stage.Name) == "" || strings.TrimSpace(stage.Image) == "" || stage.Version != nil || stage.Artifacts == nil || stage.DependsOn == nil || stage.SortOrder < 0 {
		return apperror.New(apperror.KindValidation, "invalid application pipeline stage")
	}
	if stage.SourceTemplateStageId == nil || *stage.SourceTemplateStageId == "" || stage.SourceTemplateStageName == nil || strings.TrimSpace(*stage.SourceTemplateStageName) == "" || stage.SourceTemplateStageVersion == nil || *stage.SourceTemplateStageVersion <= 0 || stage.SourceTemplateStageDescription == nil {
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
