package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type ArtifactRegistryReader interface {
	ArtifactRegistry(ctx context.Context, id string) (model.ArtifactRegistry, error)
	ArtifactRegistriesByIds(ctx context.Context, ids []string) (map[string]model.ArtifactRegistry, error)
	ArtifactRegistriesByPipeline(ctx context.Context, pipelineId string) (map[string]model.ArtifactRegistry, error)
}

type ArtifactRegistryStore interface {
	ArtifactRegistryReader
	ListArtifactRegistries(ctx context.Context, page, perPage int, search string) (Page[model.ArtifactRegistry], error)
	ArtifactRegistryCredentialExists(ctx context.Context, id string) (bool, error)
	CreateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error
	UpdateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error
	DeleteArtifactRegistry(ctx context.Context, id string) error
}

type RegistryArtifactFilter struct {
	ProjectId          string
	StorageType        string
	ArtifactRegistryId string
	RepositoryId       string
	PipelineId         string
	ImageName          string
	Search             string
}

type SharedRegistryArtifactFilter struct {
	UserId             string
	ArtifactRegistryId string
	RepositoryId       string
	PipelineId         string
	ImageName          string
	Search             string
}

// RegistryArtifactStore persists and queries container image artifacts (both
// registry-pushed and locally built).
// Artifacts are append-only historical records and do not expose deletion.
type RegistryArtifactStore interface {
	ListRegistryArtifacts(ctx context.Context, filter RegistryArtifactFilter, page, perPage int) (Page[model.RegistryArtifact], error)
	ListRegistryArtifactsByRun(ctx context.Context, projectId string, runId string) ([]model.RegistryArtifact, error)
	RegistryArtifact(ctx context.Context, projectId string, artifactId string) (model.RegistryArtifact, error)
	ListSharedRegistryArtifacts(ctx context.Context, filter SharedRegistryArtifactFilter, page, perPage int) (Page[model.RegistryArtifact], error)
	SharedRegistryArtifact(ctx context.Context, userId string, artifactId string) (model.RegistryArtifact, error)
	CreateRegistryArtifact(ctx context.Context, item model.RegistryArtifact) error
}
