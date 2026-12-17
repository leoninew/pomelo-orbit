package userrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	usersqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/user"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.UserStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *usersqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *usersqlc.Queries {
		return usersqlc.New(dbtx)
	})
}

func (r Repository) UserByUsername(ctx context.Context, username string) (model.User, error) {
	user, err := r.q(ctx).UserByUsername(ctx, username)
	if err != nil {
		return model.User{}, fmt.Errorf("load user by username %s: %w", username, sqlcommon.TranslateError(err))
	}
	return userFromRow(user.Id, user.Username, user.PasswordHash, user.Status, user.OauthProvider, user.OAuthProviderId, user.Email, user.AuthSource, user.CreatedAt, user.UpdatedAt, user.LastLoginAt), nil
}

func (r Repository) UserById(ctx context.Context, id string) (model.User, error) {
	user, err := r.q(ctx).UserById(ctx, id)
	if err != nil {
		return model.User{}, fmt.Errorf("load user %s: %w", id, sqlcommon.TranslateError(err))
	}
	return userFromRow(user.Id, user.Username, user.PasswordHash, user.Status, user.OauthProvider, user.OAuthProviderId, user.Email, user.AuthSource, user.CreatedAt, user.UpdatedAt, user.LastLoginAt), nil
}

func (r Repository) UserByEmail(ctx context.Context, email string) (model.User, error) {
	user, err := r.q(ctx).UserByEmail(ctx, email)
	if err != nil {
		return model.User{}, fmt.Errorf("load user by email %s: %w", email, sqlcommon.TranslateError(err))
	}
	return userFromRow(user.Id, user.Username, user.PasswordHash, user.Status, user.OauthProvider, user.OAuthProviderId, user.Email, user.AuthSource, user.CreatedAt, user.UpdatedAt, user.LastLoginAt), nil
}

func (r Repository) UserByOAuthAccount(ctx context.Context, provider string, providerId string) (model.User, error) {
	user, err := r.q(ctx).UserByOAuthAccount(ctx, usersqlc.UserByOAuthAccountParams{OauthProvider: provider, OAuthProviderId: providerId})
	if err != nil {
		return model.User{}, fmt.Errorf("load user by OAuth account: %w", sqlcommon.TranslateError(err))
	}
	return userFromRow(user.Id, user.Username, user.PasswordHash, user.Status, user.OauthProvider, user.OAuthProviderId, user.Email, user.AuthSource, user.CreatedAt, user.UpdatedAt, user.LastLoginAt), nil
}

func (r Repository) UserRoles(ctx context.Context, userId string) ([]string, error) {
	roles, err := r.q(ctx).UserRoles(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("load user roles %s: %w", userId, sqlcommon.TranslateError(err))
	}
	return roles, nil
}

func (r Repository) HasUsersWithRole(ctx context.Context, roleId string) (bool, error) {
	count, err := r.q(ctx).HasUsersWithRole(ctx, roleId)
	if err != nil {
		return false, fmt.Errorf("count users assigned Role %s: %w", roleId, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) HasEnabledUsersWithRole(ctx context.Context, roleId string) (bool, error) {
	count, err := r.q(ctx).HasEnabledUsersWithRole(ctx, roleId)
	if err != nil {
		return false, fmt.Errorf("count enabled users assigned Role %s: %w", roleId, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) CountEnabledUsersWithPermissionExcludingRole(ctx context.Context, permissionCode, excludeRoleId string) (int64, error) {
	count, err := r.q(ctx).CountEnabledUsersWithPermissionExcludingRole(ctx, usersqlc.CountEnabledUsersWithPermissionExcludingRoleParams{
		PermissionCode: permissionCode,
		ExcludeRoleID:  excludeRoleId,
	})
	if err != nil {
		return 0, fmt.Errorf("count enabled users with permission %s excluding role %s: %w", permissionCode, excludeRoleId, sqlcommon.TranslateError(err))
	}
	return count, nil
}

func (r Repository) UserHasRole(ctx context.Context, userId, roleId string) (bool, error) {
	count, err := r.q(ctx).UserHasRole(ctx, usersqlc.UserHasRoleParams{
		UserId: userId,
		RoleId: roleId,
	})
	if err != nil {
		return false, fmt.Errorf("check user %s role %s: %w", userId, roleId, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) UserHasPermissionExcludingRole(ctx context.Context, userId, permissionCode, excludeRoleId string) (bool, error) {
	count, err := r.q(ctx).UserHasPermissionExcludingRole(ctx, usersqlc.UserHasPermissionExcludingRoleParams{
		UserId:         userId,
		PermissionCode: permissionCode,
		ExcludeRoleID:  excludeRoleId,
	})
	if err != nil {
		return false, fmt.Errorf("check user %s permission %s excluding role %s: %w", userId, permissionCode, excludeRoleId, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) UserPermissions(ctx context.Context, userId string) ([]string, error) {
	permissions, err := r.q(ctx).UserPermissions(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("load user permissions %s: %w", userId, sqlcommon.TranslateError(err))
	}
	return permissions, nil
}

func (r Repository) CountEnabledUsersWithPermission(ctx context.Context, permissionCode string) (int64, error) {
	count, err := r.q(ctx).CountEnabledUsersWithPermission(ctx, permissionCode)
	if err != nil {
		return 0, fmt.Errorf("count enabled users with permission %s: %w", permissionCode, sqlcommon.TranslateError(err))
	}
	return count, nil
}

func (r Repository) ListUsers(ctx context.Context, page int, perPage int, search string) (repository.Page[model.User], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	q := r.q(ctx)
	total, err := q.CountUsers(ctx, usersqlc.CountUsersParams{SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.User]{}, fmt.Errorf("count users: %w", sqlcommon.TranslateError(err))
	}
	if total == 0 {
		return repository.Page[model.User]{Items: []model.User{}, Total: 0, Page: page, PerPage: perPage}, nil
	}
	pageIndex := int64(page - 1)
	if pageIndex < 0 || pageIndex > math.MaxInt32/int64(perPage) {
		return repository.Page[model.User]{Items: []model.User{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	offset := pageIndex * int64(perPage)
	if offset >= total {
		return repository.Page[model.User]{Items: []model.User{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListUsers(ctx, usersqlc.ListUsersParams{
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        int32(offset),
	})
	if err != nil {
		return repository.Page[model.User]{}, fmt.Errorf("list users: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.User, 0, len(rows))
	for _, row := range rows {
		items = append(items, userFromRow(row.Id, row.Username, row.PasswordHash, row.Status, row.OauthProvider, row.OAuthProviderId, row.Email, row.AuthSource, row.CreatedAt, row.UpdatedAt, row.LastLoginAt))
	}
	return repository.Page[model.User]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) UserRolesByUserIds(ctx context.Context, userIds []string) (map[string][]model.Role, error) {
	rolesByUserId := make(map[string][]model.Role, len(userIds))
	for _, userId := range userIds {
		rolesByUserId[userId] = []model.Role{}
	}
	if len(userIds) == 0 {
		return rolesByUserId, nil
	}
	rows, err := r.q(ctx).UserRolesByUserIds(ctx, userIds)
	if err != nil {
		return nil, fmt.Errorf("load users roles: %w", sqlcommon.TranslateError(err))
	}
	for _, row := range rows {
		rolesByUserId[row.UserId] = append(rolesByUserId[row.UserId], model.Role{
			Id:          row.Id,
			Code:        row.Code,
			Name:        row.Name,
			Description: dbmodel.StringPtr(row.Description),
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return rolesByUserId, nil
}

func (r Repository) UserRoleDetails(ctx context.Context, userId string) ([]model.Role, error) {
	rows, err := r.q(ctx).UserRoleDetails(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("load user role details %s: %w", userId, sqlcommon.TranslateError(err))
	}
	roles := make([]model.Role, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, model.Role{
			Id:          row.Id,
			Code:        row.Code,
			Name:        row.Name,
			Description: dbmodel.StringPtr(row.Description),
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return roles, nil
}

func (r Repository) CreateUser(ctx context.Context, user model.User) error {
	now := time.Now().UTC()
	createdAt, updatedAt := user.CreatedAt, user.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	err := r.q(ctx).CreateUser(ctx, usersqlc.CreateUserParams{
		Id:              user.Id,
		Username:        user.Username,
		PasswordHash:    user.PasswordHash,
		Status:          user.Status,
		OauthProvider:   user.OAuthProvider,
		OAuthProviderId: user.OAuthProviderId,
		Email:           user.Email,
		AuthSource:      user.AuthSource,
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
		LastLoginAt:     dbmodel.NullTime(user.LastLoginAt),
	})
	if err != nil {
		return fmt.Errorf("create user %s: %w", user.Username, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateUser(ctx context.Context, user model.User) error {
	rowsAffected, err := r.q(ctx).UpdateUser(ctx, usersqlc.UpdateUserParams{
		Username:        user.Username,
		PasswordHash:    user.PasswordHash,
		Status:          user.Status,
		Email:           user.Email,
		AuthSource:      user.AuthSource,
		OauthProvider:   user.OAuthProvider,
		OAuthProviderId: user.OAuthProviderId,
		UpdatedAt:       time.Now().UTC(),
		Id:              user.Id,
	})
	if err != nil {
		return fmt.Errorf("update user %s: %w", user.Id, translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("update user %s: %w", user.Id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) SetUserStatus(ctx context.Context, userId string, status string) error {
	rowsAffected, err := r.q(ctx).SetUserStatus(ctx, usersqlc.SetUserStatusParams{
		Status:    status,
		UpdatedAt: time.Now().UTC(),
		Id:        userId,
	})
	if err != nil {
		return fmt.Errorf("set user status %s: %w", userId, translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("set user status %s: %w", userId, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) SetUserRoles(ctx context.Context, userId string, roleIds []string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteUserRoles(txCtx, userId); err != nil {
			return fmt.Errorf("delete user roles %s: %w", userId, translateWriteError(err))
		}
		now := time.Now().UTC()
		for _, roleId := range roleIds {
			if err := q.InsertUserRole(txCtx, usersqlc.InsertUserRoleParams{
				UserId:    userId,
				RoleId:    roleId,
				CreatedAt: now,
			}); err != nil {
				return fmt.Errorf("insert user role %s/%s: %w", userId, roleId, translateWriteError(err))
			}
		}
		rowsAffected, err := q.TouchUserUpdatedAt(txCtx, usersqlc.TouchUserUpdatedAtParams{
			UpdatedAt: now,
			Id:        userId,
		})
		if err != nil {
			return fmt.Errorf("touch user %s: %w", userId, translateWriteError(err))
		}
		if rowsAffected == 0 {
			return fmt.Errorf("touch user %s: %w", userId, repository.ErrNotFound)
		}
		return nil
	})
}

func (r Repository) DeleteUser(ctx context.Context, userId string) error {
	rowsAffected, err := r.q(ctx).DeleteUser(ctx, userId)
	if err != nil {
		return fmt.Errorf("delete user %s: %w", userId, translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("delete user %s: %w", userId, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) DeleteUserRoles(ctx context.Context, userId string) error {
	if err := r.q(ctx).DeleteUserRoles(ctx, userId); err != nil {
		return fmt.Errorf("delete user roles %s: %w", userId, translateWriteError(err))
	}
	return nil
}

func (r Repository) MarkUserLoggedIn(ctx context.Context, userId string) error {
	now := time.Now().UTC()
	rowsAffected, err := r.q(ctx).MarkUserLoggedIn(ctx, usersqlc.MarkUserLoggedInParams{
		LastLoginAt: sql.NullTime{Time: now, Valid: true},
		UpdatedAt:   now,
		Id:          userId,
	})
	if err != nil {
		return fmt.Errorf("mark user logged in %s: %w", userId, translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("mark user logged in %s: %w", userId, repository.ErrNotFound)
	}
	return nil
}

func userFromRow(
	id, username, passwordHash, status, oauthProvider, oauthProviderId string,
	email string,
	authSource string,
	createdAt, updatedAt time.Time,
	lastLoginAt sql.NullTime,
) model.User {
	return model.User{
		Id:              id,
		Username:        username,
		PasswordHash:    passwordHash,
		Status:          status,
		OAuthProvider:   oauthProvider,
		OAuthProviderId: oauthProviderId,
		Email:           email,
		AuthSource:      authSource,
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
		LastLoginAt:     dbmodel.TimePtr(lastLoginAt),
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
