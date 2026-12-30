package artifactregistrysvc

import (
	"context"
	"errors"
	"strings"
	"time"

	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	projects  repository.ProjectReader
	store     repository.ArtifactRegistryStore
	artifacts repository.RegistryArtifactStore
}

func New(projects repository.ProjectReader, store repository.ArtifactRegistryStore) Service {
	return Service{projects: projects, store: store}
}

func (s Service) WithArtifacts(artifacts repository.RegistryArtifactStore) Service {
	s.artifacts = artifacts
	return s
}

func (s Service) List(ctx context.Context, userId, projectId string, page, perPage int, search string) (repository.Page[model.ArtifactRegistry], error) {
	if err := s.ensureProjectMembership(ctx, userId, projectId); err != nil {
		return repository.Page[model.ArtifactRegistry]{}, err
	}
	items, err := s.store.ListArtifactRegistries(ctx, page, perPage, search)
	if err != nil {
		return repository.Page[model.ArtifactRegistry]{}, apperror.Wrap(apperror.KindInternal, "Failed to list artifact registries", err)
	}
	return items, nil
}

func (s Service) Get(ctx context.Context, userId, projectId, id string) (model.ArtifactRegistry, error) {
	if err := s.ensureProjectMembership(ctx, userId, projectId); err != nil {
		return model.ArtifactRegistry{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return model.ArtifactRegistry{}, apperror.New(apperror.KindValidation, "registry_id is required")
	}
	return s.load(ctx, id)
}

func (s Service) ListArtifacts(ctx context.Context, userId, projectId, registryId string, input artifactregistrydto.ArtifactListInput) (repository.Page[model.RegistryArtifact], error) {
	if err := s.ensureProjectMembership(ctx, userId, projectId); err != nil {
		return repository.Page[model.RegistryArtifact]{}, err
	}
	registryId = strings.TrimSpace(registryId)
	if registryId == "" {
		return repository.Page[model.RegistryArtifact]{}, apperror.New(apperror.KindValidation, "registry_id is required")
	}
	if _, err := s.load(ctx, registryId); err != nil {
		return repository.Page[model.RegistryArtifact]{}, err
	}
	if s.artifacts == nil {
		return repository.Page[model.RegistryArtifact]{}, apperror.New(apperror.KindInternal, "artifact store is not configured")
	}
	items, err := s.artifacts.ListSharedRegistryArtifacts(ctx, repository.SharedRegistryArtifactFilter{
		UserId:             userId,
		ArtifactRegistryId: registryId,
		RepositoryId:       input.RepositoryId,
		PipelineId:         input.PipelineId,
		ImageName:          input.ImageName,
		Search:             input.Search,
	}, input.Page, input.PerPage)
	if err != nil {
		return repository.Page[model.RegistryArtifact]{}, apperror.Wrap(apperror.KindInternal, "Failed to list registry artifacts", err)
	}
	return items, nil
}

func (s Service) Create(ctx context.Context, userId, projectId string, input artifactregistrydto.CreateInput) (model.ArtifactRegistry, error) {
	if err := s.ensureProjectMembership(ctx, userId, projectId); err != nil {
		return model.ArtifactRegistry{}, err
	}
	now := time.Now().UTC()
	item := model.ArtifactRegistry{Id: idutil.NewId(), CreatedAt: now, UpdatedAt: now}
	fields := artifactregistrydto.UpdateInput{
		Name:             &input.Name,
		Host:             &input.Host,
		Namespace:        &input.Namespace,
		PushCredentialId: input.PushCredentialId,
		PullCredentialId: input.PullCredentialId,
	}
	if _, err := s.applyInput(ctx, &item, fields); err != nil {
		return model.ArtifactRegistry{}, err
	}
	if err := s.store.CreateArtifactRegistry(ctx, item); err != nil {
		return model.ArtifactRegistry{}, writeError("Failed to create artifact registry", err)
	}
	return s.load(ctx, item.Id)
}

func (s Service) Update(ctx context.Context, userId, projectId, id string, input artifactregistrydto.UpdateInput) (model.ArtifactRegistry, error) {
	item, err := s.Get(ctx, userId, projectId, id)
	if err != nil {
		return model.ArtifactRegistry{}, err
	}
	credentialChanged, err := s.applyInput(ctx, &item, input)
	if err != nil {
		return model.ArtifactRegistry{}, err
	}
	item.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateArtifactRegistry(ctx, item); err != nil {
		return model.ArtifactRegistry{}, writeError("Failed to update artifact registry", err)
	}
	if !credentialChanged {
		return item, nil
	}
	return s.load(ctx, item.Id)
}

func (s Service) Delete(ctx context.Context, userId, projectId, id string) error {
	if err := s.ensureProjectMembership(ctx, userId, projectId); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return apperror.New(apperror.KindValidation, "registry_id is required")
	}
	if err := s.store.DeleteArtifactRegistry(ctx, id); err != nil {
		return writeError("Failed to delete artifact registry", err)
	}
	return nil
}

func (s Service) load(ctx context.Context, id string) (model.ArtifactRegistry, error) {
	item, err := s.store.ArtifactRegistry(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return model.ArtifactRegistry{}, apperror.New(apperror.KindNotFound, "Artifact registry not found")
	}
	if err != nil {
		return model.ArtifactRegistry{}, apperror.Wrap(apperror.KindInternal, "Failed to load artifact registry", err)
	}
	return item, nil
}

func (s Service) applyInput(ctx context.Context, item *model.ArtifactRegistry, input artifactregistrydto.UpdateInput) (bool, error) {
	if err := applyFields(item, input); err != nil {
		return false, err
	}
	pushChanged, err := s.applyCredential(ctx, input.PushCredentialId, &item.PushCredentialId, &item.PushCredentialName, "push_credential_id")
	if err != nil {
		return false, err
	}
	pullChanged, err := s.applyCredential(ctx, input.PullCredentialId, &item.PullCredentialId, &item.PullCredentialName, "pull_credential_id")
	if err != nil {
		return false, err
	}
	return pushChanged || pullChanged, nil
}

func (s Service) applyCredential(ctx context.Context, raw *string, target **string, targetName *string, field string) (bool, error) {
	if raw == nil {
		return false, nil
	}
	id := strings.TrimSpace(*raw)
	if id == "" {
		if *target == nil {
			return false, nil
		}
		*target = nil
		*targetName = ""
		return false, nil
	}
	if *target != nil && **target == id {
		return false, nil
	}
	exists, err := s.store.ArtifactRegistryCredentialExists(ctx, id)
	if err != nil {
		return false, apperror.Wrap(apperror.KindInternal, "Failed to check registry credential", err)
	}
	if !exists {
		return false, apperror.New(apperror.KindValidation, field+" must reference a shared registry credential")
	}
	*target = &id
	return true, nil
}

func (s Service) ensureProjectMembership(ctx context.Context, userId, projectId string) error {
	return projectaccess.EnsureMember(ctx, s.projects, projectId, userId)
}

func writeError(message string, err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return apperror.New(apperror.KindNotFound, "Artifact registry not found")
	case errors.Is(err, repository.ErrDuplicate):
		return apperror.New(apperror.KindConflict, "Artifact registry name already exists")
	case errors.Is(err, repository.ErrMissingReference):
		return apperror.New(apperror.KindValidation, "Registry credential no longer exists")
	case errors.Is(err, repository.ErrReferenced):
		return apperror.New(apperror.KindConflict, "Artifact registry is still in use. Remove its references before deleting it.")
	default:
		return apperror.Wrap(apperror.KindInternal, message, err)
	}
}
