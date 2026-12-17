package credentialrepo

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

	repositorycredentialsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/repository_credential"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.CredentialStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *repositorycredentialsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *repositorycredentialsqlc.Queries {
		return repositorycredentialsqlc.New(dbtx)
	})
}

func (r Repository) ListCredentials(ctx context.Context, page int, perPage int, search string, credentialType string) (repository.Page[model.Credential], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	credentialType = strings.TrimSpace(credentialType)
	typeFilter := sql.NullString{String: credentialType, Valid: credentialType != ""}
	q := r.q(ctx)
	total, err := q.CountRepositoryCredentials(ctx, repositorycredentialsqlc.CountRepositoryCredentialsParams{
		CredentialType: typeFilter,
		SearchPattern:  searchPattern,
	})
	if err != nil {
		return repository.Page[model.Credential]{}, fmt.Errorf("count credentials: %w", sqlcommon.TranslateError(err))
	}
	offset, inRange := boundedPageOffset(page, perPage, total)
	if !inRange {
		return repository.Page[model.Credential]{Items: []model.Credential{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListRepositoryCredentials(ctx, repositorycredentialsqlc.ListRepositoryCredentialsParams{
		CredentialType: typeFilter,
		SearchPattern:  searchPattern,
		Limit:          int32(perPage),
		Offset:         offset,
	})
	if err != nil {
		return repository.Page[model.Credential]{}, fmt.Errorf("list credentials: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.Credential, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.Credential{
			Id:        row.Id,
			Name:      row.Name,
			Type:      row.Type,
			Subtype:   row.Subtype,
			Revision:  row.Revision,
			CreatedAt: utcTime(row.CreatedAt),
			UpdatedAt: utcTime(row.UpdatedAt),
		})
	}
	return repository.Page[model.Credential]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) Credential(ctx context.Context, id string) (model.Credential, error) {
	row, err := r.q(ctx).RepositoryCredentialById(ctx, id)
	if err != nil {
		return model.Credential{}, fmt.Errorf("load credential %s: %w", id, sqlcommon.TranslateError(err))
	}
	return credentialFrom(row.Id, row.Name, row.Type, row.Subtype, row.EncryptedData, row.Revision, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) GitCredential(ctx context.Context, id string) (model.Credential, error) {
	row, err := r.q(ctx).GitCredentialById(ctx, id)
	if err != nil {
		return model.Credential{}, fmt.Errorf("load git credential %s: %w", id, sqlcommon.TranslateError(err))
	}
	return credentialFrom(row.Id, row.Name, row.Type, row.Subtype, row.EncryptedData, row.Revision, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) RegistryCredential(ctx context.Context, id string) (model.Credential, error) {
	row, err := r.q(ctx).RegistryCredentialById(ctx, id)
	if err != nil {
		return model.Credential{}, fmt.Errorf("load registry credential %s: %w", id, sqlcommon.TranslateError(err))
	}
	return credentialFrom(row.Id, row.Name, row.Type, row.Subtype, row.EncryptedData, row.Revision, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) CredentialByName(ctx context.Context, name string) (model.Credential, error) {
	row, err := r.q(ctx).RepositoryCredentialByName(ctx, name)
	if err != nil {
		return model.Credential{}, fmt.Errorf("load credential by name %s: %w", name, sqlcommon.TranslateError(err))
	}
	return credentialFrom(row.Id, row.Name, row.Type, row.Subtype, row.EncryptedData, row.Revision, row.CreatedAt, row.UpdatedAt), nil
}

func (r Repository) GitCredentialName(ctx context.Context, id string) (*string, error) {
	name, err := r.q(ctx).GitCredentialName(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load credential name %s: %w", id, sqlcommon.TranslateError(err))
	}
	return &name, nil
}

func (r Repository) CreateCredential(ctx context.Context, credential model.Credential) error {
	now := time.Now().UTC()
	createdAt := normalizeUTC(credential.CreatedAt, now)
	updatedAt := normalizeUTC(credential.UpdatedAt, createdAt)
	err := r.q(ctx).CreateRepositoryCredential(ctx, repositorycredentialsqlc.CreateRepositoryCredentialParams{
		Id:            credential.Id,
		Name:          credential.Name,
		Type:          credential.Type,
		Subtype:       credential.Subtype,
		EncryptedData: credential.EncryptedData,
		Revision:      credential.Revision,
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
	})
	if err != nil {
		return fmt.Errorf("create credential %s: %w", credential.Name, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateCredential(ctx context.Context, credential model.Credential) error {
	updatedAt := normalizeUTC(credential.UpdatedAt, time.Now().UTC())
	affected, err := r.q(ctx).UpdateRepositoryCredential(ctx, repositorycredentialsqlc.UpdateRepositoryCredentialParams{
		Name:          credential.Name,
		EncryptedData: credential.EncryptedData,
		Revision:      credential.Revision,
		UpdatedAt:     updatedAt,
		Id:            credential.Id,
	})
	if err != nil {
		return fmt.Errorf("update credential %s: %w", credential.Id, translateWriteError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update credential %s: %w", credential.Id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) DeleteCredential(ctx context.Context, id string) error {
	affected, err := r.q(ctx).DeleteRepositoryCredential(ctx, id)
	if err != nil {
		if sqlcommon.IsForeignKeyViolation(err) {
			return fmt.Errorf("delete credential %s: %w: %w", id, repository.ErrReferenced, err)
		}
		return fmt.Errorf("delete credential %s: %w", id, sqlcommon.TranslateError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete credential %s: %w", id, repository.ErrNotFound)
	}
	return nil
}

func credentialFrom(id string, name, typ, subtype, encryptedData string, revision int64, createdAt, updatedAt time.Time) model.Credential {
	return model.Credential{
		Id:            id,
		Name:          name,
		Type:          typ,
		Subtype:       subtype,
		EncryptedData: encryptedData,
		Revision:      revision,
		CreatedAt:     utcTime(createdAt),
		UpdatedAt:     utcTime(updatedAt),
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

func utcTime(value time.Time) time.Time {
	if value.IsZero() {
		return value
	}
	return value.UTC()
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
