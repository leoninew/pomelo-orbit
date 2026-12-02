package pipelinesvc

import (
	"encoding/json"
	"regexp"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const imagePathComponent = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`

var imagePath = regexp.MustCompile(`^` + imagePathComponent + `(?:/` + imagePathComponent + `)*$`)

func applyArchiveBindings(stage *model.PipelineStage, bindings []pipelinedto.ArchiveBinding) (bool, error) {
	artifacts, err := pipelineStageArtifacts(*stage)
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
	if *stage.Artifacts == updated {
		return false, nil
	}
	stage.Artifacts = &updated
	return true, nil
}
