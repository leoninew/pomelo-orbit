package pipelinerunsvc

import (
	"context"
	"errors"
	"strings"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ListArtifacts(ctx context.Context, userId string, input pipelinerundto.ArtifactListInput) (repository.Page[model.RegistryArtifact], error) {
	projectId := input.ProjectId
	if projectId == "" {
		return repository.Page[model.RegistryArtifact]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	storageType := strings.TrimSpace(input.StorageType)
	if storageType != "" && storageType != model.ArtifactStorageTypeRegistry && storageType != model.ArtifactStorageTypeLocal {
		return repository.Page[model.RegistryArtifact]{}, apperror.New(apperror.KindValidation, "storage_type must be registry or local")
	}
	if storageType == model.ArtifactStorageTypeLocal && strings.TrimSpace(input.ArtifactRegistryId) != "" {
		return repository.Page[model.RegistryArtifact]{}, apperror.New(apperror.KindValidation, "artifact_registry_id cannot be used with local storage_type")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return repository.Page[model.RegistryArtifact]{}, err
	}
	if err := s.ensureRunRepositoryFilter(ctx, input.RepositoryId); err != nil {
		return repository.Page[model.RegistryArtifact]{}, err
	}
	if err := s.ensureRunPipelineFilter(ctx, projectId, input.PipelineId); err != nil {
		return repository.Page[model.RegistryArtifact]{}, err
	}
	items, err := s.registryArtifacts.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{
		ProjectId:          projectId,
		StorageType:        storageType,
		ArtifactRegistryId: input.ArtifactRegistryId,
		RepositoryId:       input.RepositoryId,
		PipelineId:         input.PipelineId,
		ImageName:          input.ImageName,
		Search:             input.Search,
	}, input.Page, input.PerPage)
	if err != nil {
		return repository.Page[model.RegistryArtifact]{}, apperror.Wrap(apperror.KindInternal, "Failed to list artifacts", err)
	}
	return items, nil
}

func (s Service) ArtifactForUser(ctx context.Context, userId string, projectId string, artifactId string) (model.RegistryArtifact, error) {
	if projectId == "" {
		return model.RegistryArtifact{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return model.RegistryArtifact{}, err
	}
	item, err := s.registryArtifacts.RegistryArtifact(ctx, projectId, artifactId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.RegistryArtifact{}, apperror.New(apperror.KindNotFound, "Artifact "+artifactId+" not found")
		}
		return model.RegistryArtifact{}, apperror.Wrap(apperror.KindInternal, "Failed to load artifact", err)
	}
	return item, nil
}
