package authrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	authsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/auth"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.AuthStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *authsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *authsqlc.Queries {
		return authsqlc.New(dbtx)
	})
}

func (r Repository) SaveLoginHistory(ctx context.Context, history model.LoginHistory) error {
	loginAt := normalizeUTC(history.LoginAt, time.Now().UTC())
	err := r.q(ctx).SaveLoginHistory(ctx, authsqlc.SaveLoginHistoryParams{
		Id:        history.Id,
		UserId:    history.UserId,
		Username:  history.Username,
		IpAddress: dbmodel.NullString(history.IpAddress),
		UserAgent: dbmodel.NullString(history.UserAgent),
		LoginAt:   loginAt,
		Success:   dbmodel.BoolInt(history.Success),
	})
	if err != nil {
		return fmt.Errorf("save login history %s: %w", history.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) ListLoginHistory(ctx context.Context, page int, perPage int, search string) (repository.Page[model.LoginHistory], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	q := r.q(ctx)
	total, err := q.CountLoginHistory(ctx, authsqlc.CountLoginHistoryParams{SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.LoginHistory]{}, fmt.Errorf("count login history: %w", sqlcommon.TranslateError(err))
	}
	offset, inRange := boundedPageOffset(page, perPage, total)
	if !inRange {
		return repository.Page[model.LoginHistory]{Items: []model.LoginHistory{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListLoginHistory(ctx, authsqlc.ListLoginHistoryParams{
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        offset,
	})
	if err != nil {
		return repository.Page[model.LoginHistory]{}, fmt.Errorf("list login history: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.LoginHistory, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.LoginHistory{
			Id:        row.Id,
			UserId:    row.UserId,
			Username:  row.Username,
			IpAddress: dbmodel.StringPtr(row.IpAddress),
			UserAgent: dbmodel.StringPtr(row.UserAgent),
			LoginAt:   row.LoginAt,
			Success:   dbmodel.IntBool(row.Success),
		})
	}
	return repository.Page[model.LoginHistory]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) CreateMCPAccessToken(ctx context.Context, token model.MCPAccessToken) error {
	createdAt := normalizeUTC(token.CreatedAt, time.Now().UTC())
	var expiresAt *time.Time
	if token.ExpiresAt != nil {
		utc := token.ExpiresAt.UTC()
		expiresAt = &utc
	}
	err := r.q(ctx).CreateMCPAccessToken(ctx, authsqlc.CreateMCPAccessTokenParams{
		Id:             token.Id,
		UserId:         token.UserId,
		Name:           token.Name,
		TokenHash:      token.TokenHash,
		EncryptedToken: dbmodel.NullString(token.EncryptedToken),
		ExpiresAt:      dbmodel.NullTime(expiresAt),
		CreatedAt:      createdAt,
	})
	if err != nil {
		return fmt.Errorf("create MCP access token %s: %w", token.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) ListMCPAccessTokens(ctx context.Context, userId string) ([]model.MCPAccessToken, error) {
	rows, err := r.q(ctx).ListMCPAccessTokens(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("list MCP access tokens for user %s: %w", userId, sqlcommon.TranslateError(err))
	}
	items := make([]model.MCPAccessToken, 0, len(rows))
	for _, row := range rows {
		items = append(items, mcpAccessTokenFrom(row))
	}
	return items, nil
}

func (r Repository) MCPAccessTokenByHash(ctx context.Context, tokenHash string) (model.MCPAccessToken, error) {
	row, err := r.q(ctx).MCPAccessTokenByHash(ctx, tokenHash)
	if err != nil {
		return model.MCPAccessToken{}, fmt.Errorf("load MCP access token by hash: %w", sqlcommon.TranslateError(err))
	}
	return mcpAccessTokenFrom(row), nil
}

func (r Repository) MCPAccessTokenForUser(ctx context.Context, userId string, tokenId string) (model.MCPAccessToken, error) {
	row, err := r.q(ctx).MCPAccessTokenForUser(ctx, authsqlc.MCPAccessTokenForUserParams{Id: tokenId, UserId: userId})
	if err != nil {
		return model.MCPAccessToken{}, fmt.Errorf("load MCP access token %s for user %s: %w", tokenId, userId, sqlcommon.TranslateError(err))
	}
	return mcpAccessTokenFrom(row), nil
}

func (r Repository) DeleteMCPAccessToken(ctx context.Context, userId string, tokenId string) error {
	affected, err := r.q(ctx).DeleteMCPAccessToken(ctx, authsqlc.DeleteMCPAccessTokenParams{
		Id:     tokenId,
		UserId: userId,
	})
	if err != nil {
		return fmt.Errorf("delete MCP access token %s: %w", tokenId, translateWriteError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete MCP access token %s: %w", tokenId, repository.ErrNotFound)
	}
	return nil
}

func mcpAccessTokenFrom(row authsqlc.MCPAccessToken) model.MCPAccessToken {
	return model.MCPAccessToken{
		Id:             row.Id,
		UserId:         row.UserId,
		Name:           row.Name,
		TokenHash:      row.TokenHash,
		EncryptedToken: dbmodel.StringPtr(row.EncryptedToken),
		ExpiresAt:      dbmodel.TimePtr(row.ExpiresAt),
		CreatedAt:      row.CreatedAt,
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
