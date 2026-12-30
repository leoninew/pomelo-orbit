package pipelinesvc

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const imagePathComponent = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`

var imagePath = regexp.MustCompile(`^` + imagePathComponent + `(?:/` + imagePathComponent + `)*$`)

func applyArchiveBindings(node *model.PipelineStageNode, bindings []pipelinedto.ArchiveBinding) (bool, error) {
	artifacts, err := stageNodeArtifacts(node.Artifacts)
	if err != nil {
		return false, err
	}
	byName := make(map[string]pipelinedto.ArchiveBinding, len(bindings))
	for _, binding := range bindings {
		if _, exists := byName[binding.ArtifactName]; exists {
			return false, apperror.New(apperror.KindValidation, "Duplicate archive binding for output: "+binding.ArtifactName)
		}
		if strings.TrimSpace(binding.RegistryId) == "" || len(binding.ImageName) > 255 || !imagePath.MatchString(binding.ImageName) {
			return false, apperror.New(apperror.KindValidation, "Archive binding requires a registry and a lowercase image path without a tag or digest")
		}
		byName[binding.ArtifactName] = binding
	}
	for index := range artifacts {
		artifact := &artifacts[index]
		artifact.RegistryId, artifact.ImageName = nil, nil
		if binding, ok := byName[artifact.Name]; ok && artifact.Collector == "docker_image" {
			artifact.RegistryId, artifact.ImageName = &binding.RegistryId, &binding.ImageName
			delete(byName, artifact.Name)
		}
	}
	if len(byName) > 0 {
		return false, apperror.New(apperror.KindValidation, "Archive bindings must refer to this stage's docker_image outputs")
	}
	data, err := json.Marshal(artifacts)
	if err != nil {
		return false, err
	}
	updated := string(data)
	if node.Artifacts == updated {
		return false, nil
	}
	node.Artifacts = updated
	return true, nil
}

func (s Service) validateArchiveRegistryCredentials(ctx context.Context, definitions []model.StageDefinition) error {
	idSet := make(map[string]struct{})
	ids := make([]string, 0)
	for _, stage := range definitions {
		for _, artifact := range stage.Artifacts {
			if artifact.RegistryId == nil {
				continue
			}
			id := strings.TrimSpace(*artifact.RegistryId)
			if id == "" {
				continue
			}
			if _, exists := idSet[id]; exists {
				continue
			}
			idSet[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if s.registries == nil {
		return apperror.New(apperror.KindInternal, "artifact registry reader is not configured")
	}
	registries, err := s.registries.ArtifactRegistriesByIds(ctx, ids)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load archive registries", err)
	}
	for _, id := range ids {
		registry, exists := registries[id]
		if !exists {
			return apperror.New(apperror.KindValidation, "Archive registry does not exist")
		}
		if registry.PushCredentialId == nil || strings.TrimSpace(*registry.PushCredentialId) == "" {
			return apperror.New(apperror.KindValidation, "Archive registry "+registry.Name+" has no push credential configured")
		}
	}
	return nil
}
