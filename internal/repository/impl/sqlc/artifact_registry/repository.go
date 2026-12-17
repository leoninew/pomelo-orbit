package artifactregistryrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	artifactregistrysqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/artifact_registry"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var (
	_ repository.ArtifactRegistryStore = Repository{}
	_ repository.RegistryArtifactStore = Repository{}
)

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
		return repository.Page[model.ArtifactRegistry]{}, fmt.Errorf("count artifact registries: %w", sqlcommon.TranslateError(err))
	}
	offset, inRange := boundedPageOffset(page, perPage, total)
	if !inRange {
		return repository.Page[model.ArtifactRegistry]{Items: []model.ArtifactRegistry{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := queries.ListArtifactRegistries(ctx, artifactregistrysqlc.ListArtifactRegistriesParams{
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        offset,
	})
	if err != nil {
		return repository.Page[model.ArtifactRegistry]{}, fmt.Errorf("list artifact registries: %w", sqlcommon.TranslateError(err))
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
		return model.ArtifactRegistry{}, fmt.Errorf("load artifact registry %s: %w", id, sqlcommon.TranslateError(err))
	}
	return model.ArtifactRegistry(row), nil
}

func (r Repository) ArtifactRegistriesByPipeline(ctx context.Context, pipelineId string) (map[string]model.ArtifactRegistry, error) {
	rows, err := r.q(ctx).ArtifactRegistriesByPipeline(ctx, sql.NullString{String: pipelineId, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("load pipeline artifact registries %s: %w", pipelineId, sqlcommon.TranslateError(err))
	}
	registries := make(map[string]model.ArtifactRegistry, len(rows))
	for _, row := range rows {
		registries[row.Id] = model.ArtifactRegistry{Id: row.Id, Name: row.Name, Host: row.Host, Namespace: row.Namespace}
	}
	return registries, nil
}

func (r Repository) ArtifactRegistryCredentialExists(ctx context.Context, id string) (bool, error) {
	count, err := r.q(ctx).ArtifactRegistryCredentialExists(ctx, id)
	if err != nil {
		return false, fmt.Errorf("check artifact registry credential %s: %w", id, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) CreateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error {
	now := time.Now().UTC()
	createdAt := normalizeUTC(item.CreatedAt, now)
	updatedAt := normalizeUTC(item.UpdatedAt, now)
	err := r.q(ctx).CreateArtifactRegistry(ctx, artifactregistrysqlc.CreateArtifactRegistryParams{
		Id: item.Id, Name: item.Name, Host: item.Host, Namespace: item.Namespace, CredentialId: item.CredentialId,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	})
	if err != nil {
		return fmt.Errorf("create artifact registry %s: %w", item.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateArtifactRegistry(ctx context.Context, item model.ArtifactRegistry) error {
	updatedAt := normalizeUTC(item.UpdatedAt, time.Now().UTC())
	affected, err := r.q(ctx).UpdateArtifactRegistry(ctx, artifactregistrysqlc.UpdateArtifactRegistryParams{
		Id: item.Id, Name: item.Name, Host: item.Host, Namespace: item.Namespace, CredentialId: item.CredentialId,
		UpdatedAt: updatedAt,
	})
	if err != nil {
		return fmt.Errorf("update artifact registry %s: %w", item.Id, translateWriteError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update artifact registry %s: %w", item.Id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) DeleteArtifactRegistry(ctx context.Context, id string) error {
	affected, err := r.q(ctx).DeleteArtifactRegistry(ctx, id)
	if sqlcommon.IsForeignKeyViolation(err) {
		return fmt.Errorf("delete artifact registry %s: %w", id, errors.Join(repository.ErrReferenced, err))
	}
	if err != nil {
		return fmt.Errorf("delete artifact registry %s: %w", id, sqlcommon.TranslateError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete artifact registry %s: %w", id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) ListRegistryArtifacts(ctx context.Context, filter repository.RegistryArtifactFilter, page, perPage int) (repository.Page[model.RegistryArtifact], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	rawSearch, pattern := dbmodel.LowerSearchPattern(filter.Search)
	searchPattern := sql.NullString{String: pattern, Valid: rawSearch != ""}
	projectId := strings.TrimSpace(filter.ProjectId)
	storageType := nullableArgument(filter.StorageType)
	registryId := nullableArgument(filter.ArtifactRegistryId)
	repositoryId := nullableArgument(filter.RepositoryId)
	pipelineId := nullableArgument(filter.PipelineId)
	imageName := nullableArgument(filter.ImageName)
	queries := r.q(ctx)
	total, err := queries.CountRegistryArtifacts(ctx, artifactregistrysqlc.CountRegistryArtifactsParams{
		ProjectId:          projectId,
		StorageType:        storageType,
		ArtifactRegistryId: registryId,
		RepositoryId:       repositoryId,
		PipelineId:         pipelineId,
		ImageName:          imageName,
		SearchPattern:      searchPattern,
	})
	if err != nil {
		return repository.Page[model.RegistryArtifact]{}, fmt.Errorf("count registry artifacts: %w", sqlcommon.TranslateError(err))
	}
	offset, inRange := boundedPageOffset(page, perPage, total)
	if !inRange {
		return repository.Page[model.RegistryArtifact]{Items: []model.RegistryArtifact{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := queries.ListRegistryArtifacts(ctx, artifactregistrysqlc.ListRegistryArtifactsParams{
		ProjectId:          projectId,
		StorageType:        storageType,
		ArtifactRegistryId: registryId,
		RepositoryId:       repositoryId,
		PipelineId:         pipelineId,
		ImageName:          imageName,
		SearchPattern:      searchPattern,
		Limit:              int32(perPage),
		Offset:             offset,
	})
	if err != nil {
		return repository.Page[model.RegistryArtifact]{}, fmt.Errorf("list registry artifacts: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.RegistryArtifact, 0, len(rows))
	for _, row := range rows {
		items = append(items, registryArtifactModel(artifactregistrysqlc.RegistryArtifactByIdRow(row)))
	}
	return repository.Page[model.RegistryArtifact]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) ListRegistryArtifactsByRun(ctx context.Context, projectId string, runId string) ([]model.RegistryArtifact, error) {
	rows, err := r.q(ctx).ListRegistryArtifactsByRun(ctx, artifactregistrysqlc.ListRegistryArtifactsByRunParams{
		PipelineRunId: runId,
		ProjectId:     strings.TrimSpace(projectId),
	})
	if err != nil {
		return nil, fmt.Errorf("list registry artifacts by run: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.RegistryArtifact, 0, len(rows))
	for _, row := range rows {
		items = append(items, registryArtifactModel(artifactregistrysqlc.RegistryArtifactByIdRow(row)))
	}
	return items, nil
}

func (r Repository) RegistryArtifact(ctx context.Context, projectId string, artifactId string) (model.RegistryArtifact, error) {
	row, err := r.q(ctx).RegistryArtifactById(ctx, artifactregistrysqlc.RegistryArtifactByIdParams{
		Id:        artifactId,
		ProjectId: strings.TrimSpace(projectId),
	})
	if err != nil {
		return model.RegistryArtifact{}, fmt.Errorf("load registry artifact: %w", sqlcommon.TranslateError(err))
	}
	return registryArtifactModel(row), nil
}

func (r Repository) CreateRegistryArtifact(ctx context.Context, item model.RegistryArtifact) error {
	createdAt := normalizeUTC(item.CreatedAt, time.Now().UTC())
	err := r.q(ctx).InsertRegistryArtifact(ctx, artifactregistrysqlc.InsertRegistryArtifactParams{
		Id:                   item.Id,
		ProjectId:            item.ProjectId,
		StorageType:          item.StorageType,
		ArtifactRegistryId:   optionalStringPtr(item.ArtifactRegistryId),
		ArtifactRegistryName: item.ArtifactRegistryName,
		RegistryHost:         item.RegistryHost,
		RegistryNamespace:    item.RegistryNamespace,
		ImageName:            item.ImageName,
		Tag:                  item.Tag,
		ImageRef:             item.ImageRef,
		RemoteDigest:         optionalStringPtr(item.RemoteDigest),
		LocalImageSha256:     item.LocalImageSha256,
		Name:                 item.Name,
		PipelineRunId:        item.PipelineRunId,
		RepositoryId:         item.RepositoryId,
		RepositoryName:       item.RepositoryName,
		PipelineId:           item.PipelineId,
		PipelineName:         item.PipelineName,
		PipelineStageId:      item.PipelineStageId,
		StageName:            item.StageName,
		SourceCommitSha:      optionalStringPtr(item.SourceCommitSha),
		CreatedAt:            createdAt,
	})
	if err != nil {
		return fmt.Errorf("create registry artifact %s: %w", item.Id, translateWriteError(err))
	}
	return nil
}

func registryArtifactModel(row artifactregistrysqlc.RegistryArtifactByIdRow) model.RegistryArtifact {
	return model.RegistryArtifact{
		Id:                    row.Id,
		ProjectId:             row.ProjectId,
		StorageType:           row.StorageType,
		ArtifactRegistryId:    dbmodel.StringPtr(row.ArtifactRegistryId),
		ArtifactRegistryName:  row.ArtifactRegistryName,
		RegistryHost:          row.RegistryHost,
		RegistryNamespace:     row.RegistryNamespace,
		ImageName:             row.ImageName,
		Tag:                   row.Tag,
		ImageRef:              row.ImageRef,
		RemoteDigest:          dbmodel.StringPtr(row.RemoteDigest),
		LocalImageSha256:      row.LocalImageSha256,
		Name:                  row.Name,
		PipelineRunId:         row.PipelineRunId,
		PipelineRunExists:     row.PipelineRunExists != 0,
		RepositoryId:          row.RepositoryId,
		RepositoryName:        row.RepositoryName,
		PipelineId:            row.PipelineId,
		PipelineName:          row.PipelineName,
		PipelineStageId:       row.PipelineStageId,
		StageName:             row.StageName,
		SourceCommitSha:       dbmodel.StringPtr(row.SourceCommitSha),
		ApplicationId:         dbmodel.StringPtr(row.ApplicationId),
		ApplicationName:       dbmodel.StringPtr(row.ApplicationName),
		SourceVersionId:       dbmodel.StringPtr(row.SourceVersionId),
		SourceVersionLabel:    dbmodel.StringPtr(row.SourceVersionLabel),
		GeneratedVersionId:    dbmodel.StringPtr(row.GeneratedVersionId),
		GeneratedVersionLabel: dbmodel.StringPtr(row.GeneratedVersionLabel),
		VersionComponentId:    dbmodel.StringPtr(row.VersionComponentId),
		VersionComponentName:  dbmodel.StringPtr(row.VersionComponentName),
		CreatedAt:             row.CreatedAt,
	}
}

func boundedPageOffset(page, perPage int, total int64) (int32, bool) {
	if total <= 0 {
		return 0, false
	}
	pageIndex := int64(page - 1)
	if pageIndex < 0 || pageIndex > math.MaxInt32/int64(perPage) {
		return 0, false
	}
	offset := pageIndex * int64(perPage)
	if offset < 0 || offset > math.MaxInt32 || offset >= total {
		return 0, false
	}
	return int32(offset), true
}

func normalizeUTC(value time.Time, fallback time.Time) time.Time {
	if value.IsZero() {
		return fallback.UTC()
	}
	return value.UTC()
}

func nullableArgument(value string) sql.NullString {
	value = strings.TrimSpace(value)
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func optionalStringPtr(value *string) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: trimmed, Valid: true}
}

func isUniqueOrPrimaryKeyViolation(err error) bool {
	if sqlcommon.IsUniqueViolation(err) {
		return true
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func translateWriteError(err error) error {
	switch {
	case isUniqueOrPrimaryKeyViolation(err):
		return errors.Join(repository.ErrDuplicate, err)
	case sqlcommon.IsForeignKeyViolation(err):
		return errors.Join(repository.ErrMissingReference, err)
	default:
		return sqlcommon.TranslateError(err)
	}
}
