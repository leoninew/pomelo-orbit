package pipelinerunsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func freezeArchiveTargets(ctx context.Context, registries repository.ArtifactRegistryReader, runId string, stages []model.PipelineStage) ([]model.RunArchiveTarget, error) {
	var targets []model.RunArchiveTarget
	cache := map[string]model.ArtifactRegistry{}
	destinations := map[string]bool{}
	for _, stage := range stages {
		if stage.Artifacts == nil {
			continue
		}
		var outputs []model.ArtifactConfig
		if err := json.Unmarshal([]byte(*stage.Artifacts), &outputs); err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load stage outputs", err)
		}
		for _, output := range outputs {
			if output.RegistryId == nil {
				continue
			}
			id := *output.RegistryId
			registry, ok := cache[id]
			if !ok {
				var err error
				registry, err = registries.ArtifactRegistry(ctx, id)
				if errors.Is(err, repository.ErrNotFound) {
					return nil, apperror.New(apperror.KindValidation, "Archive registry no longer exists")
				}
				if err != nil {
					return nil, apperror.Wrap(apperror.KindInternal, "Failed to resolve archive registry", err)
				}
				cache[id] = registry
			}
			path := *output.ImageName
			if registry.Namespace != "" {
				path = registry.Namespace + "/" + path
			}
			host := strings.ToLower(registry.Host)
			if host == "index.docker.io" {
				host = "docker.io"
			}
			if host == "docker.io" && !strings.Contains(path, "/") {
				path = "library/" + path
			}
			address := host + "/" + path
			if len(address) > 255 {
				return nil, apperror.New(apperror.KindValidation, "Archive image address exceeds 255 characters")
			}
			if destinations[address] {
				return nil, apperror.New(apperror.KindValidation, "Duplicate archive image address: "+address)
			}
			destinations[address] = true
			targets = append(targets, model.RunArchiveTarget{StageId: stage.Id, ArtifactName: output.Name, RegistryId: id, Host: registry.Host, Namespace: registry.Namespace, ImageName: *output.ImageName, CredentialId: registry.CredentialId, Tag: "run-" + runId})
		}
	}
	return targets, nil
}
