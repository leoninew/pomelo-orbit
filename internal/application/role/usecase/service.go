package rolesvc

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	roledto "github.com/leoninew/pomelo-orbit/internal/application/role/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var (
	codePattern              = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	criticalAdminPermissions = []string{"role:write", "user:write"}
)

type Service struct {
	repo  repository.RoleStore
	users repository.UserRoleReader
}

func New(repo repository.RoleStore, users repository.UserRoleReader) Service {
	return Service{repo: repo, users: users}
}

func (s Service) List(ctx context.Context, page int, perPage int, search string) (repository.Page[roledto.Detail], error) {
	roles, err := s.repo.ListRoles(ctx, page, perPage, search)
	if err != nil {
		return repository.Page[roledto.Detail]{}, apperror.Wrap(apperror.KindInternal, "Failed to list roles", err)
	}
	roleIds := make([]string, 0, len(roles.Items))
	for _, role := range roles.Items {
		roleIds = append(roleIds, role.Id)
	}
	permissionsByRoleId, err := s.repo.RolePermissionCodesByRoleIds(ctx, roleIds)
	if err != nil {
		return repository.Page[roledto.Detail]{}, apperror.Wrap(apperror.KindInternal, "Failed to load role permissions", err)
	}
	items := make([]roledto.Detail, 0, len(roles.Items))
	for _, role := range roles.Items {
		items = append(items, roledto.Detail{Role: role, PermissionCodes: emptyStrings(permissionsByRoleId[role.Id])})
	}
	return repository.Page[roledto.Detail]{Items: items, Total: roles.Total, Page: roles.Page, PerPage: roles.PerPage}, nil
}

func (s Service) Detail(ctx context.Context, roleId string) (roledto.Detail, error) {
	role, err := s.find(ctx, roleId)
	if err != nil {
		return roledto.Detail{}, err
	}
	permissionsByRoleId, err := s.repo.RolePermissionCodesByRoleIds(ctx, []string{role.Id})
	if err != nil {
		return roledto.Detail{}, apperror.Wrap(apperror.KindInternal, "Failed to load role permissions", err)
	}
	return roledto.Detail{Role: role, PermissionCodes: emptyStrings(permissionsByRoleId[role.Id])}, nil
}

func (s Service) ListPermissions(ctx context.Context) ([]roledto.Permission, error) {
	permissions, err := s.repo.ListPermissions(ctx)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list permissions", err)
	}
	items := make([]roledto.Permission, 0, len(permissions))
	for _, permission := range permissions {
		items = append(items, roledto.Permission{Id: permission.Id, Code: permission.Code, Name: permission.Name, Description: permission.Description})
	}
	return items, nil
}

func (s Service) Create(ctx context.Context, input roledto.SaveInput) (roledto.Detail, error) {
	code, name, description, permissions, err := s.normalizeAndValidate(input)
	if err != nil {
		return roledto.Detail{}, err
	}
	if err := s.ensureCodeAvailable(ctx, code, ""); err != nil {
		return roledto.Detail{}, err
	}
	if err := s.ensureNameAvailable(ctx, name, ""); err != nil {
		return roledto.Detail{}, err
	}
	if err := s.ensurePermissionsExist(ctx, permissions); err != nil {
		return roledto.Detail{}, err
	}
	now := time.Now().UTC()
	role := model.Role{Id: idutil.NewId(), Code: code, Name: name, Description: description, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateRole(ctx, role, permissions); err != nil {
		return roledto.Detail{}, mapRoleWriteError(err, "Failed to create role")
	}
	return roledto.Detail{Role: role, PermissionCodes: permissions}, nil
}

func (s Service) UpdateByActor(ctx context.Context, actor roledto.Actor, roleId string, input roledto.SaveInput) (roledto.Detail, error) {
	role, err := s.find(ctx, roleId)
	if err != nil {
		return roledto.Detail{}, err
	}
	code, name, description, permissions, err := s.normalizeAndValidate(input)
	if err != nil {
		return roledto.Detail{}, err
	}
	if code != role.Code {
		if err := s.ensureCodeAvailable(ctx, code, role.Id); err != nil {
			return roledto.Detail{}, err
		}
	}
	if name != role.Name {
		if err := s.ensureNameAvailable(ctx, name, role.Id); err != nil {
			return roledto.Detail{}, err
		}
	}
	if err := s.ensurePermissionsExist(ctx, permissions); err != nil {
		return roledto.Detail{}, err
	}
	permissionsByRoleId, err := s.repo.RolePermissionCodesByRoleIds(ctx, []string{role.Id})
	if err != nil {
		return roledto.Detail{}, apperror.Wrap(apperror.KindInternal, "Failed to load role permissions", err)
	}
	if err := s.ensureCriticalAdminPermissionsRetained(ctx, actor, role.Id, permissionsByRoleId[role.Id], permissions); err != nil {
		return roledto.Detail{}, err
	}
	role.Code = code
	role.Name = name
	role.Description = description
	role.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateRole(ctx, role, permissions); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return roledto.Detail{}, apperror.New(apperror.KindNotFound, "Role "+role.Id+" not found")
		}
		return roledto.Detail{}, mapRoleWriteError(err, "Failed to update role")
	}
	return roledto.Detail{Role: role, PermissionCodes: permissions}, nil
}

func (s Service) Delete(ctx context.Context, roleId string) error {
	role, err := s.find(ctx, roleId)
	if err != nil {
		return err
	}
	if s.users == nil {
		return apperror.New(apperror.KindInternal, "User role reader is not configured")
	}
	assigned, err := s.users.HasUsersWithRole(ctx, role.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check role assignments", err)
	}
	if assigned {
		return apperror.New(apperror.KindValidation, "Cannot delete Role assigned to users")
	}
	if err := s.repo.DeleteRole(ctx, role.Id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Role "+role.Id+" not found")
		}
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindValidation, "Cannot delete Role assigned to users")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete role", err)
	}
	return nil
}

func (s Service) ensureCriticalAdminPermissionsRetained(ctx context.Context, actor roledto.Actor, roleId string, oldPermissions, newPermissions []string) error {
	oldSet := make(map[string]struct{}, len(oldPermissions))
	for _, perm := range oldPermissions {
		oldSet[perm] = struct{}{}
	}
	newSet := make(map[string]struct{}, len(newPermissions))
	for _, perm := range newPermissions {
		newSet[perm] = struct{}{}
	}
	removed := make([]string, 0, len(criticalAdminPermissions))
	for _, perm := range criticalAdminPermissions {
		if _, had := oldSet[perm]; had {
			if _, keeps := newSet[perm]; !keeps {
				removed = append(removed, perm)
			}
		}
	}
	if len(removed) == 0 {
		return nil
	}
	if s.users == nil {
		return apperror.New(apperror.KindInternal, "User role reader is not configured")
	}
	if actorUserId := strings.TrimSpace(actor.UserId); actorUserId != "" {
		actorHasRole, err := s.users.UserHasRole(ctx, actorUserId, roleId)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to check actor role membership", err)
		}
		if actorHasRole {
			for _, perm := range removed {
				hasOther, err := s.users.UserHasPermissionExcludingRole(ctx, actorUserId, perm, roleId)
				if err != nil {
					return apperror.Wrap(apperror.KindInternal, "Failed to check actor admin permissions", err)
				}
				if !hasOther {
					return apperror.New(apperror.KindValidation, "Cannot remove your own admin permissions")
				}
			}
		}
	}
	hasEnabledUsers, err := s.users.HasEnabledUsersWithRole(ctx, roleId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check enabled role assignments", err)
	}
	if !hasEnabledUsers {
		return nil
	}
	for _, perm := range removed {
		remaining, err := s.users.CountEnabledUsersWithPermissionExcludingRole(ctx, perm, roleId)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to check remaining admin permissions", err)
		}
		if remaining == 0 {
			return apperror.New(apperror.KindConflict, "Cannot remove the last enabled admin permission")
		}
	}
	return nil
}

func (s Service) find(ctx context.Context, roleId string) (model.Role, error) {
	roleId = strings.TrimSpace(roleId)
	if roleId == "" {
		return model.Role{}, apperror.New(apperror.KindNotFound, "Role not found")
	}
	role, err := s.repo.RoleById(ctx, roleId)
	if err == nil {
		return role, nil
	}
	if errors.Is(err, repository.ErrNotFound) {
		return model.Role{}, apperror.New(apperror.KindNotFound, "Role "+roleId+" not found")
	}
	return model.Role{}, apperror.Wrap(apperror.KindInternal, "Failed to load role", err)
}

func (s Service) normalizeAndValidate(input roledto.SaveInput) (string, string, *string, []string, error) {
	code := strings.TrimSpace(input.Code)
	name := strings.TrimSpace(input.Name)
	description := normalizeOptional(input.Description)
	if code == "" || len(code) > 50 || !codePattern.MatchString(code) ||
		name == "" || utf8.RuneCountInString(name) > 100 || hasControlRune(name) ||
		(description != nil && (utf8.RuneCountInString(*description) > 500 || hasDisallowedDescriptionControl(*description))) {
		return "", "", nil, nil, ErrInvalidRoleFields
	}
	permissions, err := normalizePermissions(input.PermissionCodes)
	if err != nil {
		return "", "", nil, nil, err
	}
	return code, name, description, permissions, nil
}

func (s Service) ensureCodeAvailable(ctx context.Context, code string, currentRoleId string) error {
	existing, err := s.repo.RoleByCode(ctx, code)
	if err == nil {
		if existing.Id != currentRoleId {
			return apperror.New(apperror.KindConflict, "Role code "+code+" already exists")
		}
		return nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check role code", err)
	}
	return nil
}

func (s Service) ensureNameAvailable(ctx context.Context, name string, currentRoleId string) error {
	existing, err := s.repo.RoleByName(ctx, name)
	if err == nil {
		if existing.Id != currentRoleId {
			return apperror.New(apperror.KindConflict, "Role name "+name+" already exists")
		}
		return nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check role name", err)
	}
	return nil
}

func (s Service) ensurePermissionsExist(ctx context.Context, permissionCodes []string) error {
	found, err := s.repo.PermissionCodesExist(ctx, permissionCodes)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to validate permissions", err)
	}
	for _, code := range permissionCodes {
		if _, ok := found[code]; !ok {
			return apperror.New(apperror.KindNotFound, "Permission "+code+" not found")
		}
	}
	return nil
}

func mapRoleWriteError(err error, fallbackMessage string) error {
	switch {
	case errors.Is(err, repository.ErrDuplicate):
		return apperror.New(apperror.KindConflict, "Role code or name already exists")
	case errors.Is(err, repository.ErrMissingReference):
		return apperror.New(apperror.KindNotFound, "Permission not found")
	default:
		return apperror.Wrap(apperror.KindInternal, fallbackMessage, err)
	}
}

func hasControlRune(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func hasDisallowedDescriptionControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return true
		}
	}
	return false
}

func normalizePermissions(values []string) ([]string, error) {
	if values == nil {
		return []string{}, nil
	}
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		code := strings.TrimSpace(value)
		if code == "" {
			return nil, ErrInvalidPermissionCode
		}
		if _, ok := seen[code]; ok {
			return nil, ErrDuplicatePermissionCodes
		}
		seen[code] = struct{}{}
		result = append(result, code)
	}
	sort.Strings(result)
	return result, nil
}

func emptyStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func normalizeOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

var (
	ErrInvalidRoleFields        = apperror.New(apperror.KindValidation, "Invalid role fields")
	ErrInvalidPermissionCode    = apperror.New(apperror.KindValidation, "Invalid permission code")
	ErrDuplicatePermissionCodes = apperror.New(apperror.KindValidation, "permission_codes must be unique")
)
