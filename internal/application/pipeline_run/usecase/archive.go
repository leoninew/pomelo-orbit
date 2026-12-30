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

type stageOutput struct {
	stageId string
	index   int
}

func bindArchiveTargets(stages []model.StageDefinition, targets []model.RunArchiveTarget) map[stageOutput]*model.RunArchiveTarget {
	byStage := make(map[string]map[string]*model.RunArchiveTarget)
	for index := range targets {
		target := &targets[index]
		if byStage[target.StageId] == nil {
			byStage[target.StageId] = make(map[string]*model.RunArchiveTarget)
		}
		byStage[target.StageId][target.ArtifactName] = target
	}
	bound := make(map[stageOutput]*model.RunArchiveTarget, len(targets))
	for _, stage := range stages {
		for index, artifact := range stage.Artifacts {
			if target := byStage[stage.Id][artifact.Name]; target != nil {
				bound[stageOutput{stage.Id, index}] = target
			}
		}
	}
	return bound
}

func archiveRegistryHost(host string) string {
	return model.NormalizedRegistryHost(host)
}

func archiveImageAddress(host, namespace, imageName string) string {
	host = archiveRegistryHost(host)
	path := imageName
	if namespace != "" {
		path = namespace + "/" + path
	}
	if host == "docker.io" && !strings.Contains(path, "/") {
		path = "library/" + path
	}
	return host + "/" + path
}

func ArchiveImageRef(target model.RunArchiveTarget) string {
	return archiveImageAddress(target.Host, target.Namespace, target.ImageName) + ":" + target.Tag
}

func freezeArchiveTargets(ctx context.Context, registries repository.ArtifactRegistryReader, tag string, stages []model.PipelineStageNode) ([]model.RunArchiveTarget, error) {
	var targets []model.RunArchiveTarget
	cache := map[string]model.ArtifactRegistry{}
	destinations := map[string]bool{}
	for _, stage := range stages {
		if strings.TrimSpace(stage.Artifacts) == "" {
			continue
		}
		var outputs []model.ArtifactConfig
		if err := json.Unmarshal([]byte(stage.Artifacts), &outputs); err != nil {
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
			if registry.PushCredentialId == nil || strings.TrimSpace(*registry.PushCredentialId) == "" {
				return nil, apperror.New(apperror.KindValidation, "Archive registry has no push credential configured")
			}
			address := archiveImageAddress(registry.Host, registry.Namespace, *output.ImageName)
			if len(address) > 255 {
				return nil, apperror.New(apperror.KindValidation, "Archive image address exceeds 255 characters")
			}
			if destinations[address] {
				return nil, apperror.New(apperror.KindValidation, "Duplicate archive image address: "+address)
			}
			destinations[address] = true
			targets = append(targets, model.RunArchiveTarget{StageId: stage.Id, ArtifactName: output.Name, RegistryId: id, RegistryName: registry.Name, Host: registry.Host, Namespace: registry.Namespace, ImageName: *output.ImageName, CredentialId: *registry.PushCredentialId, Tag: tag})
		}
	}
	return targets, nil
}
