package vcsrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	reposqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/repository"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.RepositoryStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *reposqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *reposqlc.Queries {
		return reposqlc.New(dbtx)
	})
}

func (r Repository) ListRepositories(ctx context.Context, page int, perPage int, search string) (repository.Page[model.Repository], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	q := r.q(ctx)
	params := reposqlc.CountRepositoriesParams{
		SearchPattern: searchPattern,
	}
	total, err := q.CountRepositories(ctx, params)
	if err != nil {
		return repository.Page[model.Repository]{}, fmt.Errorf("count repositories: %w", err)
	}
	if total == 0 {
		return repository.Page[model.Repository]{Items: []model.Repository{}, Total: 0, Page: page, PerPage: perPage}, nil
	}
	pageIndex := int64(page - 1)
	if pageIndex > math.MaxInt32/int64(perPage) {
		return repository.Page[model.Repository]{Items: []model.Repository{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	offset := pageIndex * int64(perPage)
	if offset >= total {
		return repository.Page[model.Repository]{Items: []model.Repository{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListRepositories(ctx, reposqlc.ListRepositoriesParams{
		SearchPattern: searchPattern,
		Offset:        int32(offset),
		Limit:         int32(perPage),
	})
	if err != nil {
		return repository.Page[model.Repository]{}, fmt.Errorf("list repositories: %w", err)
	}
	items := make([]model.Repository, 0, len(rows))
	for _, row := range rows {
		items = append(items, repositoryFrom(row.Id, row.Name, row.Code, row.RepositoryType, row.RepositoryUrl, row.GitCredentialId, row.GitCredentialName, row.VariableOverrides, row.DefaultBranch, row.CreatedAt, row.UpdatedAt))
	}
	return repository.Page[model.Repository]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) Repository(ctx context.Context, id string) (model.Repository, error) {
	row, err := r.q(ctx).RepositoryById(ctx, id)
	if err != nil {
		return model.Repository{}, fmt.Errorf("load repository %s: %w", id, sqlcommon.TranslateError(err))
	}
	return repositoryFrom(row.Id, row.Name, row.Code, row.RepositoryType, row.RepositoryUrl, row.GitCredentialId, row.GitCredentialName, row.VariableOverrides, row.DefaultBranch, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) RepositoryByCode(ctx context.Context, code string) (model.Repository, error) {
	row, err := r.q(ctx).RepositoryByCode(ctx, code)
	if err != nil {
		return model.Repository{}, fmt.Errorf("load repository by code %s: %w", code, sqlcommon.TranslateError(err))
	}
	return repositoryFrom(row.Id, row.Name, row.Code, row.RepositoryType, row.RepositoryUrl, row.GitCredentialId, row.GitCredentialName, row.VariableOverrides, row.DefaultBranch, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) CreateRepository(ctx context.Context, repo model.Repository) error {
	now := time.Now().UTC()
	createdAt, updatedAt := repo.CreatedAt, repo.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	err := r.q(ctx).CreateRepository(ctx, reposqlc.CreateRepositoryParams{
		Id:                repo.Id,
		Name:              repo.Name,
		Code:              repo.Code,
		RepositoryType:    repo.RepositoryType,
		RepositoryUrl:     repo.RepositoryUrl,
		GitCredentialId:   dbmodel.NullString(repo.GitCredentialId),
		VariableOverrides: repo.VariableOverrides,
		DefaultBranch:     repo.DefaultBranch,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
	})
	if err != nil {
		return fmt.Errorf("create repository %s: %w", repo.Code, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateRepository(ctx context.Context, repo model.Repository) error {
	updatedAt := repo.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	affected, err := r.q(ctx).UpdateRepository(ctx, reposqlc.UpdateRepositoryParams{
		Name:              repo.Name,
		RepositoryType:    repo.RepositoryType,
		RepositoryUrl:     repo.RepositoryUrl,
		GitCredentialId:   dbmodel.NullString(repo.GitCredentialId),
		VariableOverrides: repo.VariableOverrides,
		DefaultBranch:     repo.DefaultBranch,
		UpdatedAt:         updatedAt,
		Id:                repo.Id,
	})
	if err != nil {
		return fmt.Errorf("update repository %s: %w", repo.Id, translateWriteError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update repository %s: %w", repo.Id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) DeleteRepository(ctx context.Context, id string) error {
	affected, err := r.q(ctx).DeleteRepository(ctx, id)
	if err != nil {
		return fmt.Errorf("delete repository %s: %w", id, translateDeleteError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete repository %s: %w", id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) RepositoryHasBoundPipelines(ctx context.Context, id string) (bool, error) {
	count, err := r.q(ctx).CountPipelinesByRepository(ctx, sql.NullString{String: id, Valid: true})
	if err != nil {
		return false, fmt.Errorf("count repository pipeline bindings %s: %w", id, err)
	}
	return count > 0, nil
}

func repositoryFrom(
	id string,
	name, code, repositoryType, repositoryUrl string,
	gitCredentialId, gitCredentialName sql.NullString,
	variableOverrides, defaultBranch string,
	createdAt, updatedAt time.Time,
) model.Repository {
	return model.Repository{
		Id:                id,
		Name:              name,
		Code:              code,
		RepositoryType:    repositoryType,
		RepositoryUrl:     repositoryUrl,
		GitCredentialId:   dbmodel.StringPtr(gitCredentialId),
		GitCredentialName: dbmodel.StringPtr(gitCredentialName),
		VariableOverrides: variableOverrides,
		DefaultBranch:     defaultBranch,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
	}
}

func isUniqueOrPrimaryKeyViolation(err error) bool {
	if sqlcommon.IsUniqueViolation(err) {
		return true
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func translateWriteError(err error) error {
	if isUniqueOrPrimaryKeyViolation(err) {
		return fmt.Errorf("%w: %w", repository.ErrDuplicate, err)
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return fmt.Errorf("%w: %w", repository.ErrMissingReference, err)
	}
	return sqlcommon.TranslateError(err)
}

func translateDeleteError(err error) error {
	if sqlcommon.IsForeignKeyViolation(err) {
		return fmt.Errorf("%w: %w", repository.ErrReferenced, err)
	}
	return sqlcommon.TranslateError(err)
}
