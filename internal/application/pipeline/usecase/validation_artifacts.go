package pipelinesvc

import (
	"encoding/json"
	"fmt"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func marshalPipelineStageArtifacts(input []pipelinedto.ArtifactConfig) (string, error) {
	artifacts := make([]model.ArtifactConfig, 0, len(input))
	for _, artifact := range input {
		componentName, err := optionalComponentName(artifact.ComponentName)
		if err != nil {
			return "", err
		}
		artifact.Name, artifact.Collector, artifact.Reference, artifact.Command, artifact.Format, artifact.ComponentName = strings.TrimSpace(artifact.Name), strings.TrimSpace(artifact.Collector), strings.TrimSpace(artifact.Reference), strings.TrimSpace(artifact.Command), strings.TrimSpace(artifact.Format), componentName
		if err := validateArtifact(artifact); err != nil {
			return "", err
		}
		artifacts = append(artifacts, artifact)
	}
	seen := map[string]struct{}{}
	for _, artifact := range artifacts {
		if _, exists := seen[artifact.Name]; exists {
			return "", apperror.New(apperror.KindValidation, "Pipeline stage artifact names must be unique")
		}
		seen[artifact.Name] = struct{}{}
	}
	if len(artifacts) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(artifacts)
	if err != nil {
		return "", apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
	}
	return string(data), nil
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

func stageNodeArtifacts(value string) ([]model.ArtifactConfig, error) {
	if strings.TrimSpace(value) == "" {
		return nil, apperror.New(apperror.KindValidation, "application pipeline stage artifacts are required")
	}
	if err := validateJSONArray(value, "artifacts"); err != nil {
		return nil, err
	}
	var artifacts []model.ArtifactConfig
	if err := json.Unmarshal([]byte(value), &artifacts); err != nil {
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

func componentMappingsForStageNodes(pipeline model.Pipeline, nodes []model.PipelineStageNode) ([]componentMapping, error) {
	definitions, err := pipelineStageNodeDefinitions(pipeline, nodes)
	if err != nil {
		return nil, err
	}
	return componentMappings(definitions), nil
}

func pipelineStageNodeDefinitions(pipeline model.Pipeline, nodes []model.PipelineStageNode) ([]model.StageDefinition, error) {
	definitions := make([]model.StageDefinition, 0, len(nodes))
	for _, node := range nodes {
		if err := validateStageNode(pipeline, node); err != nil {
			return nil, err
		}
		var artifacts []model.ArtifactConfig
		var err error
		if pipeline.Kind == model.PipelineKindTemplate {
			artifacts, err = templateStageArtifacts(node.Artifacts)
		} else {
			artifacts, err = stageNodeArtifacts(node.Artifacts)
		}
		if err != nil {
			return nil, err
		}
		dependsOn, err := dependsOnFromJSON(node.DependsOn)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, model.StageDefinition{
			Id:                             node.Id,
			Name:                           node.Name,
			Image:                          node.Image,
			Script:                         node.Script,
			Artifacts:                      artifacts,
			DependsOn:                      dependsOn,
			SortOrder:                      node.SortOrder,
			Description:                    node.Description,
			SourceTemplateStageId:          stringOrEmpty(node.SourceTemplateStageId),
			SourceTemplateStageName:        stringOrEmpty(node.SourceTemplateStageName),
			SourceTemplateStageVersion:     valueOrZero(node.SourceTemplateStageVersion),
			SourceTemplateStageDescription: stringOrEmpty(node.SourceTemplateStageDescription),
		})
	}
	return definitions, nil
}

func stageDefinitionsById(stages []model.StageDefinition) map[string]model.StageDefinition {
	byId := make(map[string]model.StageDefinition, len(stages))
	for _, item := range stages {
		byId[item.Id] = item
	}
	return byId
}

func sourceCommitArtifactForStage(stage model.StageDefinition, byId map[string]model.StageDefinition) (model.ArtifactConfig, error) {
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
