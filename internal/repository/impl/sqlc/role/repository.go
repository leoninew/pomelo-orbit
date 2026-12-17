package rolerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	rolesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/role"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.RoleStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *rolesqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *rolesqlc.Queries {
		return rolesqlc.New(dbtx)
	})
}

func (r Repository) RoleById(ctx context.Context, id string) (model.Role, error) {
	role, err := r.q(ctx).RoleById(ctx, id)
	if err != nil {
		return model.Role{}, fmt.Errorf("load role %s: %w", id, sqlcommon.TranslateError(err))
	}
	return roleFromSQLC(role), nil
}

func (r Repository) RoleByCode(ctx context.Context, code string) (model.Role, error) {
	role, err := r.q(ctx).RoleByCode(ctx, code)
	if err != nil {
		return model.Role{}, fmt.Errorf("load role by code %s: %w", code, sqlcommon.TranslateError(err))
	}
	return roleFromSQLC(role), nil
}

func (r Repository) RoleByName(ctx context.Context, name string) (model.Role, error) {
	role, err := r.q(ctx).RoleByName(ctx, name)
	if err != nil {
		return model.Role{}, fmt.Errorf("load role by name %s: %w", name, sqlcommon.TranslateError(err))
	}
	return roleFromSQLC(role), nil
}

func (r Repository) ListRoles(ctx context.Context, page int, perPage int, search string) (repository.Page[model.Role], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	q := r.q(ctx)
	total, err := q.CountRoles(ctx, rolesqlc.CountRolesParams{SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.Role]{}, fmt.Errorf("count roles: %w", sqlcommon.TranslateError(err))
	}
	offset, inRange := boundedPageOffset(page, perPage, total)
	if !inRange {
		return repository.Page[model.Role]{Items: []model.Role{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListRoles(ctx, rolesqlc.ListRolesParams{
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        offset,
	})
	if err != nil {
		return repository.Page[model.Role]{}, fmt.Errorf("list roles: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.Role, 0, len(rows))
	for _, row := range rows {
		items = append(items, roleFromSQLC(row))
	}
	return repository.Page[model.Role]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) ListPermissions(ctx context.Context) ([]model.Permission, error) {
	rows, err := r.q(ctx).ListPermissions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", sqlcommon.TranslateError(err))
	}
	permissions := make([]model.Permission, 0, len(rows))
	for _, row := range rows {
		permissions = append(permissions, model.Permission{
			Id:          row.Id,
			Code:        row.Code,
			Name:        row.Name,
			Description: dbmodel.StringPtr(row.Description),
			CreatedAt:   utcTime(row.CreatedAt),
			UpdatedAt:   utcTime(row.UpdatedAt),
		})
	}
	return permissions, nil
}

func (r Repository) PermissionCodesExist(ctx context.Context, codes []string) (map[string]struct{}, error) {
	found := map[string]struct{}{}
	if len(codes) == 0 {
		return found, nil
	}
	rows, err := r.q(ctx).PermissionCodesByCodes(ctx, codes)
	if err != nil {
		return nil, fmt.Errorf("load permissions by code: %w", sqlcommon.TranslateError(err))
	}
	for _, code := range rows {
		found[code] = struct{}{}
	}
	return found, nil
}

func (r Repository) RolePermissionCodesByRoleIds(ctx context.Context, roleIds []string) (map[string][]string, error) {
	permissionsByRoleId := make(map[string][]string, len(roleIds))
	for _, roleId := range roleIds {
		permissionsByRoleId[roleId] = []string{}
	}
	if len(roleIds) == 0 {
		return permissionsByRoleId, nil
	}
	rows, err := r.q(ctx).RolePermissionCodesByRoleIds(ctx, roleIds)
	if err != nil {
		return nil, fmt.Errorf("load role permissions: %w", sqlcommon.TranslateError(err))
	}
	for _, row := range rows {
		permissionsByRoleId[row.RoleId] = append(permissionsByRoleId[row.RoleId], row.Code)
	}
	return permissionsByRoleId, nil
}

func (r Repository) CreateRole(ctx context.Context, role model.Role, permissionCodes []string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		now := time.Now().UTC()
		createdAt := normalizeUTC(role.CreatedAt, now)
		updatedAt := normalizeUTC(role.UpdatedAt, createdAt)
		if err := q.CreateRole(txCtx, rolesqlc.CreateRoleParams{
			Id:          role.Id,
			Code:        role.Code,
			Name:        role.Name,
			Description: dbmodel.NullString(role.Description),
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
		}); err != nil {
			return fmt.Errorf("create role %s: %w", role.Code, translateWriteError(err))
		}
		return insertRolePermissions(txCtx, q, role.Id, permissionCodes, now)
	})
}

func (r Repository) UpdateRole(ctx context.Context, role model.Role, permissionCodes []string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		updatedAt := normalizeUTC(role.UpdatedAt, time.Now().UTC())
		affected, err := q.UpdateRole(txCtx, rolesqlc.UpdateRoleParams{
			Code:        role.Code,
			Name:        role.Name,
			Description: dbmodel.NullString(role.Description),
			UpdatedAt:   updatedAt,
			Id:          role.Id,
		})
		if err != nil {
			return fmt.Errorf("update role %s: %w", role.Id, translateWriteError(err))
		}
		if affected == 0 {
			return fmt.Errorf("update role %s: %w", role.Id, repository.ErrNotFound)
		}
		if err := q.DeleteRolePermissions(txCtx, role.Id); err != nil {
			return fmt.Errorf("delete role permissions %s: %w", role.Id, translateWriteError(err))
		}
		return insertRolePermissions(txCtx, q, role.Id, permissionCodes, updatedAt)
	})
}

func (r Repository) DeleteRole(ctx context.Context, roleId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		affected, err := q.DeleteRole(txCtx, roleId)
		if err != nil {
			if sqlcommon.IsForeignKeyViolation(err) {
				return fmt.Errorf("delete role %s: %w: %w", roleId, repository.ErrReferenced, err)
			}
			return fmt.Errorf("delete role %s: %w", roleId, sqlcommon.TranslateError(err))
		}
		if affected == 0 {
			return fmt.Errorf("delete role %s: %w", roleId, repository.ErrNotFound)
		}
		if err := q.DeleteRolePermissions(txCtx, roleId); err != nil {
			return fmt.Errorf("delete role permissions %s: %w", roleId, sqlcommon.TranslateError(err))
		}
		return nil
	})
}

func insertRolePermissions(ctx context.Context, q *rolesqlc.Queries, roleId string, permissionCodes []string, now time.Time) error {
	if len(permissionCodes) == 0 {
		return nil
	}
	rows, err := q.PermissionsByCodes(ctx, permissionCodes)
	if err != nil {
		return fmt.Errorf("load permissions for role %s: %w", roleId, sqlcommon.TranslateError(err))
	}
	idByCode := make(map[string]string, len(rows))
	for _, row := range rows {
		idByCode[row.Code] = row.Id
	}
	for _, code := range permissionCodes {
		permissionId, ok := idByCode[code]
		if !ok {
			return fmt.Errorf("load permission %s: %w", code, repository.ErrMissingReference)
		}
		if err := q.InsertRolePermission(ctx, rolesqlc.InsertRolePermissionParams{
			RoleId:       roleId,
			PermissionId: permissionId,
			CreatedAt:    now,
		}); err != nil {
			return fmt.Errorf("insert role permission %s/%s: %w", roleId, code, translateWriteError(err))
		}
	}
	return nil
}

func roleFromSQLC(role rolesqlc.Role) model.Role {
	return model.Role{
		Id:          role.Id,
		Code:        role.Code,
		Name:        role.Name,
		Description: dbmodel.StringPtr(role.Description),
		CreatedAt:   utcTime(role.CreatedAt),
		UpdatedAt:   utcTime(role.UpdatedAt),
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
