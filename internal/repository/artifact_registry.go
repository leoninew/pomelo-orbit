package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type ArtifactRegistryReader interface {
	ArtifactRegistry(ctx context.Context, id string) (model.ArtifactRegistry, error)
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
