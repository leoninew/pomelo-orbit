package pipelinesvc

import (
	"context"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) batchPipelineDetails(ctx context.Context, projectId string, pipelines []model.Pipeline) ([]pipelinedto.PipelineDetail, error) {
	if len(pipelines) == 0 {
		return []pipelinedto.PipelineDetail{}, nil
	}

	pipelineIds := make([]string, 0, len(pipelines))
	repositoryIds := make([]string, 0)
	seenRepo := make(map[string]struct{})
	snapshotKeys := make([]repository.PipelineSnapshotVersionKey, 0)
	seenSnapshot := make(map[repository.PipelineSnapshotVersionKey]struct{})

	for _, pipeline := range pipelines {
		pipelineIds = append(pipelineIds, pipeline.Id)
		if pipeline.Kind != model.PipelineKindApplication {
			continue
		}
		if pipeline.RepositoryId != nil {
			if _, exists := seenRepo[*pipeline.RepositoryId]; !exists {
				seenRepo[*pipeline.RepositoryId] = struct{}{}
				repositoryIds = append(repositoryIds, *pipeline.RepositoryId)
			}
		}
		if pipeline.SourcePipelineId != nil && pipeline.SourceTemplateVersion != nil {
			key := repository.PipelineSnapshotVersionKey{
				PipelineId:      *pipeline.SourcePipelineId,
				PipelineVersion: *pipeline.SourceTemplateVersion,
			}
			if _, exists := seenSnapshot[key]; !exists {
				seenSnapshot[key] = struct{}{}
				snapshotKeys = append(snapshotKeys, key)
			}
		}
	}

	nodesByPipeline, err := s.pipeline.PipelineStageNodesByPipelineIds(ctx, projectId, pipelineIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}

	templateStageIds := make([]string, 0)
	seenTemplate := make(map[string]struct{})
	for _, pipeline := range pipelines {
		for _, node := range nodesByPipeline[pipeline.Id] {
			if node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" {
				return nil, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
			}
			id := *node.SourceTemplateStageId
			if _, exists := seenTemplate[id]; !exists {
				seenTemplate[id] = struct{}{}
				templateStageIds = append(templateStageIds, id)
			}
		}
	}

	var templatesById map[string]model.PipelineStageTemplate
	if len(templateStageIds) > 0 {
		templatesById, err = s.pipeline.PipelineStageTemplatesByIds(ctx, templateStageIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage templates", err)
		}
	}

	var reposById map[string]model.Repository
	if len(repositoryIds) > 0 {
		reposById, err = s.repository.RepositoriesByIds(ctx, repositoryIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline repositories", err)
		}
	}

	var snapshotsByKey map[repository.PipelineSnapshotVersionKey]model.PipelineSnapshot
	if len(snapshotKeys) > 0 {
		snapshotsByKey, err = s.pipeline.PipelineSnapshotsByVersions(ctx, projectId, snapshotKeys)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load adopted template snapshots", err)
		}
	}

	nodeDetailsByIndex := make([][]pipelinedto.PipelineStageNodeDetail, len(pipelines))
	registryIds := make([]string, 0)
	seenRegistry := make(map[string]struct{})
	for index, pipeline := range pipelines {
		storedNodes := nodesByPipeline[pipeline.Id]
		details := make([]pipelinedto.PipelineStageNodeDetail, 0, len(storedNodes))
		for _, node := range storedNodes {
			var templatePtr *model.PipelineStageTemplate
			if tpl, ok := templatesById[*node.SourceTemplateStageId]; ok {
				tplCopy := tpl
				templatePtr = &tplCopy
			}
			detail, err := stageNodeDetailWithTemplate(pipeline.Kind, node, templatePtr)
			if err != nil {
				return nil, err
			}
			if pipeline.Kind == model.PipelineKindApplication {
				for _, artifact := range detail.Artifacts {
					if artifact.RegistryId == nil {
						continue
					}
					if _, exists := seenRegistry[*artifact.RegistryId]; !exists {
						seenRegistry[*artifact.RegistryId] = struct{}{}
						registryIds = append(registryIds, *artifact.RegistryId)
					}
				}
			}
			details = append(details, detail)
		}
		nodeDetailsByIndex[index] = details
	}

	var registriesById map[string]model.ArtifactRegistry
	if len(registryIds) > 0 {
		registriesById, err = s.registries.ArtifactRegistriesByIds(ctx, registryIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline archive registries", err)
		}
	}

	items := make([]pipelinedto.PipelineDetail, 0, len(pipelines))
	for index, pipeline := range pipelines {
		details := nodeDetailsByIndex[index]
		if pipeline.Kind == model.PipelineKindApplication {
			applyArchiveRegistriesToNodes(details, registriesById)
		}
		var repoPtr *model.Repository
		if pipeline.Kind == model.PipelineKindApplication && pipeline.RepositoryId != nil {
			repoItem, ok := reposById[*pipeline.RepositoryId]
			if !ok {
				return nil, apperror.New(apperror.KindNotFound, "Repository "+*pipeline.RepositoryId+" not found")
			}
			repoPtr = &repoItem
		}
		var snapshotPtr *model.PipelineSnapshot
		if pipeline.Kind == model.PipelineKindApplication && pipeline.SourcePipelineId != nil && pipeline.SourceTemplateVersion != nil {
			key := repository.PipelineSnapshotVersionKey{
				PipelineId:      *pipeline.SourcePipelineId,
				PipelineVersion: *pipeline.SourceTemplateVersion,
			}
			if snap, ok := snapshotsByKey[key]; ok {
				snapCopy := snap
				snapshotPtr = &snapCopy
			}
		}
		detail, err := assemblePipelineDetail(pipeline, nodesByPipeline[pipeline.Id], details, repoPtr, snapshotPtr)
		if err != nil {
			return nil, err
		}
		items = append(items, detail)
	}
	return items, nil
}
