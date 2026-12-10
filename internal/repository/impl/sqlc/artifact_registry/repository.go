package artifactregistryrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	artifactregistrysqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/artifact_registry"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.ArtifactRegistryStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *artifactregistrysqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *artifactregistrysqlc.Queries {
		return artifactregistrysqlc.New(dbtx)
	})
}

func (r Repository) ListArtifactRegistries(ctx context.Context, page, perPage int, search string) (repository.Page[model.ArtifactRegistry], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	queries := r.q(ctx)
	total, err := queries.CountArtifactRegistries(ctx, artifactregistrysqlc.CountArtifactRegistriesParams{SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.ArtifactRegistry]{}, fmt.Errorf("count artifact registries: %w", err)
	}
	rows, err := queries.ListArtifactRegistries(ctx, artifactregistrysqlc.ListArtifactRegistriesParams{
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        int32((page - 1) * perPage),
	})
	if err != nil {
		return repository.Page[model.ArtifactRegistry]{}, fmt.Errorf("list artifact registries: %w", err)
	}
	items := make([]model.ArtifactRegistry, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ArtifactRegistry(row))
	}
	return repository.Page[model.ArtifactRegistry]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) ArtifactRegistry(ctx context.Context, id string) (model.ArtifactRegistry, error) {
	row, err := r.q(ctx).ArtifactRegistryById(ctx, id)
	if err != nil {
		return model.ArtifactRegistry{}, fmt.Errorf("load artifact registry: %w", sqlcommon.TranslateError(err))
	}
	return model.ArtifactRegistry(row), nil
}

func (r Repository) ArtifactRegistriesByPipeline(ctx context.Context, pipelineId string) (map[string]model.ArtifactRegistry, error) {
	rows, err := r.q(ctx).ArtifactRegistriesByPipeline(ctx, sql.NullString{String: pipelineId, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("load pipeline artifact registries: %w", err)
	}
	registries := make(map[string]model.ArtifactRegistry, len(rows))
	for _, row := range rows {
		registries[row.Id] = model.ArtifactRegistry{Id: row.Id, Name: row.Name, Host: row.Host, Namespace: row.Namespace}
	}
	return registries, nil
}

func (r Repository) ArtifactRegistryCredentialExists(ctx context.Context, id string) (bool, error) {
	count, err := r.q(ctx).ArtifactRegistryCredentialExists(ctx, id)
	return count > 0, err
}

func (r Repository) CreateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error {
	err := r.q(ctx).CreateArtifactRegistry(ctx, artifactregistrysqlc.CreateArtifactRegistryParams{
		Id: item.Id, Name: item.Name, Host: item.Host, Namespace: item.Namespace, CredentialId: item.CredentialId,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	})
	return translateWriteError(err)
}

func (r Repository) UpdateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error {
	affected, err := r.q(ctx).UpdateArtifactRegistry(ctx, artifactregistrysqlc.UpdateArtifactRegistryParams{
		Id: item.Id, Name: item.Name, Host: item.Host, Namespace: item.Namespace, CredentialId: item.CredentialId,
		UpdatedAt: item.UpdatedAt,
	})
	if err != nil {
		return translateWriteError(err)
	}
	if affected == 0 {
		return repository.ErrNotFound
	}
	return nil
}

func (r Repository) DeleteArtifactRegistry(ctx context.Context, id string) error {
	affected, err := r.q(ctx).DeleteArtifactRegistry(ctx, id)
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrReferenced, err)
	}
	if err != nil {
		return err
	}
	if affected == 0 {
		return repository.ErrNotFound
	}
	return nil
}

func translateWriteError(err error) error {
	switch {
	case sqlcommon.IsUniqueViolation(err):
		return errors.Join(repository.ErrDuplicate, err)
	case sqlcommon.IsForeignKeyViolation(err):
		return errors.Join(repository.ErrMissingReference, err)
	default:
		return err
	}
}
