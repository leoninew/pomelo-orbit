package usersvc

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"

	userdto "github.com/leoninew/pomelo-orbit/internal/application/user/dto"
	userport "github.com/leoninew/pomelo-orbit/internal/application/user/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

var criticalAdminPermissions = []string{"role:write", "user:write"}

type Service struct {
	repo        repository.UserStore
	roles       repository.RoleStore
	projects    projectMembershipDomain
	transaction userport.TransactionRunner
}

type projectMembershipDomain interface {
	RemoveUserFromAllProjects(ctx context.Context, userId string) error
}

func New(repo repository.UserStore, roles repository.RoleStore, projects projectMembershipDomain) Service {
	return Service{repo: repo, roles: roles, projects: projects}
}

func (s Service) WithTransactionRunner(runner userport.TransactionRunner) Service {
	s.transaction = runner
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "user transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
}

func (s Service) List(ctx context.Context, page int, perPage int, search string) (repository.Page[userdto.ListItem], error) {
	users, err := s.repo.ListUsers(ctx, page, perPage, search)
	if err != nil {
		return repository.Page[userdto.ListItem]{}, err
	}
	userIds := make([]string, 0, len(users.Items))
	for _, user := range users.Items {
		userIds = append(userIds, user.Id)
	}
	rolesByUserId, err := s.repo.UserRolesByUserIds(ctx, userIds)
	if err != nil {
		return repository.Page[userdto.ListItem]{}, err
	}
	items := make([]userdto.ListItem, 0, len(users.Items))
	for _, user := range users.Items {
		items = append(items, userdto.ListItem{User: user, Roles: rolesByUserId[user.Id]})
	}
	return repository.Page[userdto.ListItem]{Items: items, Total: users.Total, Page: users.Page, PerPage: users.PerPage}, nil
}

func (s Service) Detail(ctx context.Context, userId string) (userdto.Detail, error) {
	user, err := s.find(ctx, userId)
	if err != nil {
		return userdto.Detail{}, err
	}
	roles, err := s.repo.UserRoleDetails(ctx, user.Id)
	if err != nil {
		return userdto.Detail{}, err
	}
	roleIds := make([]string, 0, len(roles))
	for _, role := range roles {
		roleIds = append(roleIds, role.Id)
	}
	permissionsByRoleId, err := s.roles.RolePermissionCodesByRoleIds(ctx, roleIds)
	if err != nil {
		return userdto.Detail{}, err
	}
	permissions := collectUniquePermissions(permissionsByRoleId)
	return userdto.Detail{User: user, Roles: emptyRoles(roles), Permissions: permissions, PermissionsByRoleId: permissionsByRoleId}, nil
}

func (s Service) Create(ctx context.Context, input userdto.CreateInput) (model.User, error) {
	username, err := normalizeUsername(input.Username)
	if err != nil {
		return model.User{}, err
	}
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return model.User{}, err
	}
	if err := validatePassword(input.Password); err != nil {
		return model.User{}, err
	}
	if _, err := s.repo.UserByUsername(ctx, username); err == nil {
		return model.User{}, apperror.New(apperror.KindConflict, "Username "+username+" already exists")
	} else if !errors.Is(err, repository.ErrNotFound) {
		return model.User{}, err
	}
	if _, err := s.repo.UserByEmail(ctx, email); err == nil {
		return model.User{}, apperror.New(apperror.KindConflict, "Email "+email+" already exists")
	} else if !errors.Is(err, repository.ErrNotFound) {
		return model.User{}, err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, err
	}
	now := time.Now().UTC()
	user := model.User{Id: idutil.NewId(), Username: username, PasswordHash: string(passwordHash), Status: "enabled", OAuthProvider: "", OAuthProviderId: "", Email: email, AuthSource: "password", CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateUser(ctx, user); err != nil {
		return model.User{}, mapWriteError(err, user.Id)
	}
	return user, nil
}

func (s Service) UpdateByActor(ctx context.Context, actor userdto.Actor, userId string, input userdto.UpdateInput) (userdto.Detail, error) {
	if err := requirePermission(actor, "user:write"); err != nil {
		return userdto.Detail{}, err
	}
	user, err := s.find(ctx, userId)
	if err != nil {
		return userdto.Detail{}, err
	}
	if err := s.canManageUser(ctx, actor, user); err != nil {
		return userdto.Detail{}, err
	}
	if input.Status != nil && actor.UserId == user.Id && strings.TrimSpace(*input.Status) == "disabled" {
		return userdto.Detail{}, ErrCannotDisableCurrentUser
	}
	updated, err := s.update(ctx, user, input)
	if err != nil {
		return userdto.Detail{}, err
	}
	if user.Status == "enabled" && updated.Status == "disabled" {
		if err := s.ensureNotLastEnabledAdminUser(ctx, user); err != nil {
			return userdto.Detail{}, err
		}
	}
	if err := s.repo.UpdateUser(ctx, updated); err != nil {
		return userdto.Detail{}, mapWriteError(err, user.Id)
	}
	return s.Detail(ctx, user.Id)
}

func (s Service) SetStatusByActor(ctx context.Context, actor userdto.Actor, userId string, status string) error {
	if err := requirePermission(actor, "user:write"); err != nil {
		return err
	}
	user, err := s.find(ctx, userId)
	if err != nil {
		return err
	}
	if err := s.canManageUser(ctx, actor, user); err != nil {
		return err
	}
	status = strings.TrimSpace(status)
	if status != "enabled" && status != "disabled" {
		return ErrInvalidUserStatus
	}
	if status == "disabled" && actor.UserId == user.Id {
		return ErrCannotDisableCurrentUser
	}
	if user.Status == status {
		return nil
	}
	if status == "disabled" && user.Status == "enabled" {
		if err := s.ensureNotLastEnabledAdminUser(ctx, user); err != nil {
			return err
		}
	}
	if err := s.repo.SetUserStatus(ctx, user.Id, status); err != nil {
		return mapWriteError(err, user.Id)
	}
	return nil
}

func (s Service) SetRoles(ctx context.Context, actor userdto.Actor, userId string, roleIds []string) (userdto.Detail, error) {
	if err := requirePermission(actor, "user:write"); err != nil {
		return userdto.Detail{}, err
	}
	if err := requirePermission(actor, "role:write"); err != nil {
		return userdto.Detail{}, err
	}
	user, err := s.find(ctx, userId)
	if err != nil {
		return userdto.Detail{}, err
	}
	normalizedRoleIds, err := normalizeRoleIds(roleIds)
	if err != nil {
		return userdto.Detail{}, err
	}
	if len(normalizedRoleIds) > 0 {
		rolesById, err := s.roles.RolesByIds(ctx, normalizedRoleIds)
		if err != nil {
			return userdto.Detail{}, err
		}
		for _, roleId := range normalizedRoleIds {
			if _, ok := rolesById[roleId]; !ok {
				return userdto.Detail{}, apperror.New(apperror.KindNotFound, "Role "+roleId+" not found")
			}
		}
	}
	newPermissionsByRole, err := s.roles.RolePermissionCodesByRoleIds(ctx, normalizedRoleIds)
	if err != nil {
		return userdto.Detail{}, err
	}
	newPermissions := collectUniquePermissions(newPermissionsByRole)
	if actor.UserId == user.Id {
		if !hasPermission(newPermissions, "user:write") || !hasPermission(newPermissions, "role:write") {
			return userdto.Detail{}, ErrCannotDemoteCurrentUser
		}
	}
	if user.Status == "enabled" {
		currentPermissions, err := s.repo.UserPermissions(ctx, user.Id)
		if err != nil {
			return userdto.Detail{}, err
		}
		losing := make([]string, 0, len(criticalAdminPermissions))
		for _, perm := range criticalAdminPermissions {
			if hasPermission(currentPermissions, perm) && !hasPermission(newPermissions, perm) {
				losing = append(losing, perm)
			}
		}
		if err := s.ensureRemainingEnabledHolders(ctx, losing); err != nil {
			return userdto.Detail{}, err
		}
	}
	if err := s.repo.SetUserRoles(ctx, user.Id, normalizedRoleIds); err != nil {
		return userdto.Detail{}, mapWriteError(err, user.Id)
	}
	return s.Detail(ctx, user.Id)
}

func (s Service) DeleteByActor(ctx context.Context, actor userdto.Actor, userId string) error {
	if err := requirePermission(actor, "user:write"); err != nil {
		return err
	}
	user, err := s.find(ctx, userId)
	if err != nil {
		return err
	}
	if actor.UserId == user.Id {
		return ErrCannotDeleteCurrentUser
	}
	if err := s.canManageUser(ctx, actor, user); err != nil {
		return err
	}
	if user.Status == "enabled" {
		if err := s.ensureNotLastEnabledAdminUser(ctx, user); err != nil {
			return err
		}
	}
	return s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.projects.RemoveUserFromAllProjects(txCtx, user.Id); err != nil {
			return err
		}
		if err := s.repo.DeleteUserRoles(txCtx, user.Id); err != nil {
			return mapWriteError(err, user.Id)
		}
		if err := s.repo.DeleteUser(txCtx, user.Id); err != nil {
			return mapWriteError(err, user.Id)
		}
		return nil
	})
}

func (s Service) update(ctx context.Context, user model.User, input userdto.UpdateInput) (model.User, error) {
	if input.Username != nil {
		username, err := normalizeUsername(*input.Username)
		if err != nil {
			return model.User{}, err
		}
		if username != user.Username {
			existing, err := s.repo.UserByUsername(ctx, username)
			if err == nil && existing.Id != user.Id {
				return model.User{}, apperror.New(apperror.KindConflict, "Username "+username+" already exists")
			}
			if err != nil && !errors.Is(err, repository.ErrNotFound) {
				return model.User{}, err
			}
		}
		user.Username = username
	}
	if input.Email != nil {
		email, err := normalizeEmail(*input.Email)
		if err != nil {
			return model.User{}, err
		}
		if email != user.Email {
			existing, err := s.repo.UserByEmail(ctx, email)
			if err == nil && existing.Id != user.Id {
				return model.User{}, apperror.New(apperror.KindConflict, "Email "+email+" already exists")
			}
			if err != nil && !errors.Is(err, repository.ErrNotFound) {
				return model.User{}, err
			}
		}
		user.Email = email
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "enabled" && status != "disabled" {
			return model.User{}, ErrInvalidUserStatus
		}
		user.Status = status
	}
	if input.Password != nil && *input.Password != "" {
		password := *input.Password
		if err := validatePassword(password); err != nil {
			return model.User{}, err
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return model.User{}, err
		}
		user.PasswordHash = string(passwordHash)
	}
	return user, nil
}

func (s Service) find(ctx context.Context, userId string) (model.User, error) {
	user, err := s.repo.UserById(ctx, userId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.User{}, apperror.New(apperror.KindNotFound, "User "+userId+" not found")
		}
		return model.User{}, err
	}
	return user, nil
}

func (s Service) canManageUser(ctx context.Context, actor userdto.Actor, target model.User) error {
	if actor.UserId == target.Id || hasPermission(actor.Permissions, "role:write") {
		return nil
	}
	permissions, err := s.repo.UserPermissions(ctx, target.Id)
	if err != nil {
		return err
	}
	if hasPermission(permissions, "role:write") {
		return ErrPermissionDenied
	}
	return nil
}

func (s Service) ensureNotLastEnabledAdminUser(ctx context.Context, user model.User) error {
	permissions, err := s.repo.UserPermissions(ctx, user.Id)
	if err != nil {
		return err
	}
	held := make([]string, 0, len(criticalAdminPermissions))
	for _, perm := range criticalAdminPermissions {
		if hasPermission(permissions, perm) {
			held = append(held, perm)
		}
	}
	return s.ensureRemainingEnabledHolders(ctx, held)
}

func (s Service) ensureRemainingEnabledHolders(ctx context.Context, permissions []string) error {
	for _, perm := range permissions {
		count, err := s.repo.CountEnabledUsersWithPermission(ctx, perm)
		if err != nil {
			return err
		}
		if count <= 1 {
			return apperror.New(apperror.KindConflict, "Cannot lock out the last enabled user with "+perm+" permission")
		}
	}
	return nil
}

func mapWriteError(err error, userId string) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperror.New(apperror.KindConflict, "User already exists")
	}
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, "User "+userId+" not found")
	}
	if errors.Is(err, repository.ErrMissingReference) {
		return apperror.New(apperror.KindNotFound, "Referenced resource not found")
	}
	if errors.Is(err, repository.ErrReferenced) {
		return apperror.Wrap(apperror.KindConflict, "Cannot delete user because it is still referenced by other resources", err)
	}
	return err
}

func collectUniquePermissions(permissionsByRoleId map[string][]string) []string {
	seen := make(map[string]struct{})
	for _, codes := range permissionsByRoleId {
		for _, code := range codes {
			seen[code] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for code := range seen {
		result = append(result, code)
	}
	slices.Sort(result)
	return result
}

func normalizeUsername(value string) (string, error) {
	username := strings.TrimSpace(value)
	if username == "" || utf8.RuneCountInString(username) > 50 {
		return "", ErrInvalidUserFields
	}
	for _, r := range username {
		if unicode.IsControl(r) {
			return "", ErrInvalidUserFields
		}
	}
	return username, nil
}

func validatePassword(password string) error {
	if len(password) < 6 || len(password) > 36 || strings.TrimSpace(password) == "" {
		return ErrInvalidUserFields
	}
	return nil
}

func normalizeRoleIds(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		roleId := strings.TrimSpace(value)
		if roleId == "" {
			return nil, ErrInvalidRoleId
		}
		if _, ok := seen[roleId]; ok {
			return nil, ErrDuplicateRoleIds
		}
		seen[roleId] = struct{}{}
		result = append(result, roleId)
	}
	return result, nil
}

func requirePermission(actor userdto.Actor, permission string) error {
	if !hasPermission(actor.Permissions, permission) {
		return ErrPermissionDenied
	}
	return nil
}

func hasPermission(permissions []string, permission string) bool {
	return slices.Contains(permissions, permission)
}

func emptyRoles(roles []model.Role) []model.Role {
	if roles == nil {
		return []model.Role{}
	}
	return roles
}

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if email == "" || len(email) > 255 {
		return "", ErrInvalidUserFields
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", ErrInvalidUserFields
	}
	return email, nil
}

var (
	ErrInvalidUserFields        = apperror.New(apperror.KindValidation, "Invalid user fields")
	ErrInvalidUserStatus        = apperror.New(apperror.KindValidation, "Invalid user status")
	ErrCannotDisableCurrentUser = apperror.New(apperror.KindValidation, "Cannot disable current user")
	ErrCannotDeleteCurrentUser  = apperror.New(apperror.KindValidation, "Cannot delete current user")
	ErrCannotDemoteCurrentUser  = apperror.New(apperror.KindConflict, "Cannot remove management permissions from current user")
	ErrInvalidRoleId            = apperror.New(apperror.KindValidation, "Invalid role id")
	ErrDuplicateRoleIds         = apperror.New(apperror.KindValidation, "role_ids must be unique")
	ErrPermissionDenied         = apperror.New(apperror.KindForbidden, "Permission denied")
)
