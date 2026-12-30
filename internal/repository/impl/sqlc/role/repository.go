package rolerepo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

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

func (r Repository) RolesByIds(ctx context.Context, ids []string) (map[string]model.Role, error) {
	uniqueIds := dbmodel.UniqueIds(ids)
	rolesById := make(map[string]model.Role, len(uniqueIds))
	if len(uniqueIds) == 0 {
		return rolesById, nil
	}
	rows, err := r.q(ctx).RolesByIds(ctx, uniqueIds)
	if err != nil {
		return nil, fmt.Errorf("load roles by ids: %w", sqlcommon.TranslateError(err))
	}
	for _, row := range rows {
		rolesById[row.Id] = roleFromSQLC(row)
	}
	return rolesById, nil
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
	offset, inRange := dbmodel.BoundedPageOffset(page, perPage, total)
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
			CreatedAt:   dbmodel.UTCTime(row.CreatedAt),
			UpdatedAt:   dbmodel.UTCTime(row.UpdatedAt),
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
		createdAt := dbmodel.NormalizeUTC(role.CreatedAt, now)
		updatedAt := dbmodel.NormalizeUTC(role.UpdatedAt, createdAt)
		if err := q.CreateRole(txCtx, rolesqlc.CreateRoleParams{
			Id:          role.Id,
			Code:        role.Code,
			Name:        role.Name,
			Description: dbmodel.NullString(role.Description),
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
		}); err != nil {
			return fmt.Errorf("create role %s: %w", role.Code, sqlcommon.TranslateWriteError(err))
		}
		return insertRolePermissions(txCtx, q, role.Id, permissionCodes, now)
	})
}

func (r Repository) UpdateRole(ctx context.Context, role model.Role, permissionCodes []string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		updatedAt := dbmodel.NormalizeUTC(role.UpdatedAt, time.Now().UTC())
		affected, err := q.UpdateRole(txCtx, rolesqlc.UpdateRoleParams{
			Code:        role.Code,
			Name:        role.Name,
			Description: dbmodel.NullString(role.Description),
			UpdatedAt:   updatedAt,
			Id:          role.Id,
		})
		if err != nil {
			return fmt.Errorf("update role %s: %w", role.Id, sqlcommon.TranslateWriteError(err))
		}
		if affected == 0 {
			return fmt.Errorf("update role %s: %w", role.Id, repository.ErrNotFound)
		}
		if err := q.DeleteRolePermissions(txCtx, role.Id); err != nil {
			return fmt.Errorf("delete role permissions %s: %w", role.Id, sqlcommon.TranslateWriteError(err))
		}
		return insertRolePermissions(txCtx, q, role.Id, permissionCodes, updatedAt)
	})
}

func (r Repository) DeleteRole(ctx context.Context, roleId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		affected, err := q.DeleteRole(txCtx, roleId)
		if err != nil {
			return fmt.Errorf("delete role %s: %w", roleId, sqlcommon.TranslateDeleteError(err))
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
			return fmt.Errorf("insert role permission %s/%s: %w", roleId, code, sqlcommon.TranslateWriteError(err))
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
		CreatedAt:   dbmodel.UTCTime(role.CreatedAt),
		UpdatedAt:   dbmodel.UTCTime(role.UpdatedAt),
	}
}
