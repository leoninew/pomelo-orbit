package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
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

func marshalPipelineStageArtifacts(input []pipelinedto.ArtifactConfig) (*string, error) {
	artifacts := make([]model.ArtifactConfig, 0, len(input))
	for _, artifact := range input {
		componentName, err := optionalComponentName(artifact.ComponentName)
		if err != nil {
			return nil, err
		}
		artifact.Name, artifact.Collector, artifact.Reference, artifact.Command, artifact.Format, artifact.ComponentName = strings.TrimSpace(artifact.Name), strings.TrimSpace(artifact.Collector), strings.TrimSpace(artifact.Reference), strings.TrimSpace(artifact.Command), strings.TrimSpace(artifact.Format), componentName
		if err := validateArtifact(artifact); err != nil {
			return nil, err
		}
		artifacts = append(artifacts, artifact)
	}
	seen := map[string]struct{}{}
	for _, artifact := range artifacts {
		if _, exists := seen[artifact.Name]; exists {
			return nil, apperror.New(apperror.KindValidation, "Pipeline stage artifact names must be unique")
		}
		seen[artifact.Name] = struct{}{}
	}
	if len(artifacts) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(artifacts)
	if err != nil {
		return nil, apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
	}
	value := string(data)
	return &value, nil
}

func validateArtifact(artifact pipelinedto.ArtifactConfig) error {
	if artifact.Name == "" || artifact.Collector == "" {
		return apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
	}
	switch artifact.Collector {
	case "file":
		if artifact.Reference == "" || artifact.Command != "" || artifact.Format != "" || artifact.ComponentName != nil {
			return apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
		}
	case "command":
		if artifact.Reference != "" || artifact.Command == "" || (artifact.Format != "text" && artifact.Format != "git_object_id") || artifact.ComponentName != nil {
			return apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
		}
	case "docker_image":
		if artifact.Reference == "" || artifact.Command != "" || artifact.Format != "" {
			return apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
		}
	default:
		return apperror.New(apperror.KindValidation, "Unknown artifact collector")
	}
	return nil
}

func optionalComponentName(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*value)
	if name == "" {
		return nil, nil
	}
	for index, runeValue := range name {
		if (runeValue < 'a' || runeValue > 'z') && (runeValue < '0' || runeValue > '9') && runeValue != '-' || (index == 0 && (runeValue < 'a' || runeValue > 'z')) {
			return nil, apperror.New(apperror.KindValidation, "Invalid component_name")
		}
	}
	return &name, nil
}

func marshalDependsOn(dependsOn []string) (string, error) {
	if dependsOn == nil {
		dependsOn = []string{}
	}
	data, err := json.Marshal(dependsOn)
	if err != nil {
		return "", apperror.New(apperror.KindValidation, "Invalid pipeline stage dependencies")
	}
	return string(data), nil
}

func dependsOnFromJSON(value string) ([]string, error) {
	if err := validateJSONArray(value, "depends_on"); err != nil {
		return nil, err
	}
	var result []string
	if err := json.Unmarshal([]byte(value), &result); err != nil {
		return nil, apperror.New(apperror.KindValidation, "Invalid pipeline stage dependencies")
	}
	return result, nil
}

func pipelineStageArtifacts(stage model.PipelineStage) ([]model.ArtifactConfig, error) {
	if stage.Artifacts == nil {
		return nil, apperror.New(apperror.KindValidation, "application pipeline stage artifacts are required")
	}
	if err := validateJSONArray(*stage.Artifacts, "artifacts"); err != nil {
		return nil, err
	}
	var artifacts []model.ArtifactConfig
	if err := json.Unmarshal([]byte(*stage.Artifacts), &artifacts); err != nil {
		return nil, apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
	}
	seen := map[string]struct{}{}
	for _, artifact := range artifacts {
		if err := validateArtifact(artifact); err != nil {
			return nil, err
		}
		if _, exists := seen[artifact.Name]; exists {
			return nil, apperror.New(apperror.KindValidation, "Pipeline stage artifact names must be unique")
		}
		seen[artifact.Name] = struct{}{}
	}
	return artifacts, nil
}

func stageDependsOn(stage model.PipelineStage) ([]string, error) {
	if stage.DependsOn == nil {
		return nil, apperror.New(apperror.KindValidation, "application pipeline stage dependencies are required")
	}
	if err := validateJSONArray(*stage.DependsOn, "depends_on"); err != nil {
		return nil, err
	}
	var dependsOn []string
	if err := json.Unmarshal([]byte(*stage.DependsOn), &dependsOn); err != nil {
		return nil, apperror.New(apperror.KindValidation, "Invalid pipeline stage dependencies")
	}
	return dependsOn, nil
}

type componentMapping struct {
	Stage         model.StageDefinition
	Artifact      model.ArtifactConfig
	ComponentName string
}

func componentMappings(stages []model.StageDefinition) []componentMapping {
	result := make([]componentMapping, 0)
	for _, stage := range stages {
		for _, artifact := range stage.Artifacts {
			if artifact.Collector == "docker_image" && artifact.ComponentName != nil {
				result = append(result, componentMapping{Stage: stage, Artifact: artifact, ComponentName: *artifact.ComponentName})
			}
		}
	}
	return result
}

func dockerImageArtifacts(stages []model.StageDefinition) []model.ArtifactConfig {
	result := make([]model.ArtifactConfig, 0)
	for _, stage := range stages {
		for _, artifact := range stage.Artifacts {
			if artifact.Collector == "docker_image" {
				result = append(result, artifact)
			}
		}
	}
	return result
}

func componentMappingsForStages(stages []model.PipelineStage) ([]componentMapping, error) {
	definitions, err := pipelineStageDefinitions(stages)
	if err != nil {
		return nil, err
	}
	return componentMappings(definitions), nil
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

func pipelineStageDefinitions(stages []model.PipelineStage) ([]model.StageDefinition, error) {
	definitions := make([]model.StageDefinition, 0, len(stages))
	for _, stage := range stages {
		if err := validateApplicationPipelineStage(stage); err != nil {
			return nil, err
		}
		artifacts, err := pipelineStageArtifacts(stage)
		if err != nil {
			return nil, err
		}
		dependsOn, err := stageDependsOn(stage)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, model.StageDefinition{Id: stage.Id, Name: stage.Name, Image: stage.Image, Script: stage.Script, Artifacts: artifacts, DependsOn: dependsOn, SortOrder: stage.SortOrder, Description: stage.Description, SourceTemplateStageId: *stage.SourceTemplateStageId, SourceTemplateStageName: *stage.SourceTemplateStageName, SourceTemplateStageVersion: *stage.SourceTemplateStageVersion, SourceTemplateStageDescription: *stage.SourceTemplateStageDescription})
	}
	return definitions, nil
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

func sourceCommitArtifactForStage(stage model.StageDefinition, stages []model.StageDefinition) (model.ArtifactConfig, error) {
	byId := make(map[string]model.StageDefinition, len(stages))
	for _, item := range stages {
		byId[item.Id] = item
	}
	seen := map[string]bool{}
	candidates := make([]model.ArtifactConfig, 0, 1)
	var visit func(string) error
	visit = func(id string) error {
		if seen[id] {
			return nil
		}
		seen[id] = true
		current, exists := byId[id]
		if !exists {
			return fmt.Errorf("dependency %s does not exist", id)
		}
		for _, artifact := range current.Artifacts {
			if artifact.Collector == "command" && artifact.Format == "git_object_id" {
				candidates = append(candidates, artifact)
			}
		}
		for _, dependency := range current.DependsOn {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		return nil
	}
	for _, dependency := range stage.DependsOn {
		if err := visit(dependency); err != nil {
			return model.ArtifactConfig{}, err
		}
	}
	if len(candidates) != 1 {
		return model.ArtifactConfig{}, fmt.Errorf("requires exactly one transitive git_object_id artifact, found %d", len(candidates))
	}
	return candidates[0], nil
}

func versionHasComponent(components []model.VersionComponent, name string) bool {
	for _, component := range components {
		if component.Name == name {
			return true
		}
	}
	return false
}
