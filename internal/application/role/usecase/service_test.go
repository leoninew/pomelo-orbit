package rolesvc

import (
	"context"
	"strings"
	"testing"

	roledto "github.com/leoninew/pomelo-orbit/internal/application/role/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestRoleServiceRejectsMissingPermissionAndDuplicatePermissions(t *testing.T) {
	service := New(&fakeRoleStore{validPerms: map[string]struct{}{"user:read": {}}}, &fakeUserRoleReader{})
	ctx := t.Context()
	if _, err := service.Create(ctx, roledto.SaveInput{Code: "bad", Name: "Bad", PermissionCodes: []string{"missing:permission"}}); err == nil || !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("expected missing permission to return 404, got %v", err)
	}
	if _, err := service.Create(ctx, roledto.SaveInput{Code: "bad", Name: "Bad", PermissionCodes: []string{"user:read", "user:read"}}); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected duplicate permissions to return 400, got %v", err)
	}
}

func TestRoleServiceRuneAndControlValidation(t *testing.T) {
	store := &fakeRoleStore{validPerms: map[string]struct{}{"user:read": {}, "role:read": {}}}
	service := New(store, &fakeUserRoleReader{})
	ctx := t.Context()

	// 100 CJK runes for name and 500 CJK runes with newlines/tabs for description are accepted.
	name100 := strings.Repeat("角", 100)
	desc500 := strings.Repeat("述", 498) + "\n\t"
	created, err := service.Create(ctx, roledto.SaveInput{
		Code:            "cjk_role",
		Name:            name100,
		Description:     &desc500,
		PermissionCodes: []string{" user:read ", "role:read"},
	})
	if err != nil {
		t.Fatalf("expected 100-rune name & 500-rune description to succeed, got %v", err)
	}
	if len(created.PermissionCodes) != 2 || created.PermissionCodes[0] != "role:read" || created.PermissionCodes[1] != "user:read" {
		t.Fatalf("expected normalized sorted permission_codes, got %+v", created.PermissionCodes)
	}

	// 101 runes rejected.
	name101 := strings.Repeat("角", 101)
	if _, err := service.Create(ctx, roledto.SaveInput{Code: "r2", Name: name101}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("101-rune name err = %v, want KindValidation", err)
	}
	// 501 runes rejected.
	desc501 := strings.Repeat("述", 501)
	if _, err := service.Create(ctx, roledto.SaveInput{Code: "r3", Name: "Valid", Description: &desc501}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("501-rune desc err = %v, want KindValidation", err)
	}
	// Control characters in name rejected (including \n, \t, \x00).
	for _, badName := range []string{"Bad\nName", "Bad\tName", "Bad\x00Name"} {
		if _, err := service.Create(ctx, roledto.SaveInput{Code: "r4", Name: badName}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("control char name %q err = %v, want KindValidation", badName, err)
		}
	}
	// Non-whitespace control character in description rejected.
	badDesc := "Line1\x00Line2"
	if _, err := service.Create(ctx, roledto.SaveInput{Code: "r5", Name: "Valid", Description: &badDesc}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("nul desc err = %v, want KindValidation", err)
	}
}

func TestRoleServiceUpdateAdminSafetyGuards(t *testing.T) {
	ctx := t.Context()
	actor := roledto.Actor{UserId: "actor-1", Permissions: []string{"role:write", "user:write"}}

	newStore := func() *fakeRoleStore {
		return &fakeRoleStore{
			roles: map[string]model.Role{
				"role-admin": {Id: "role-admin", Code: "admin", Name: "Admin"},
			},
			rolePerms: map[string][]string{
				"role-admin": {"role:read", "role:write", "user:write"},
			},
			validPerms: map[string]struct{}{
				"role:read":  {},
				"role:write": {},
				"user:write": {},
			},
		}
	}

	t.Run("blocks actor self-demotion when actor has no backup role", func(t *testing.T) {
		store := newStore()
		users := &fakeUserRoleReader{
			actorHasRole:     true,
			actorHasOther:    map[string]bool{},
			hasEnabledUsers:  true,
			remainingEnabled: map[string]int64{"role:write": 1, "user:write": 1},
		}
		svc := New(store, users)
		_, err := svc.UpdateByActor(ctx, actor, "role-admin", roledto.SaveInput{
			Code: "admin", Name: "Admin", PermissionCodes: []string{"role:read", "user:write"},
		})
		if !apperror.IsKind(err, apperror.KindValidation) || err.Error() != "Cannot remove your own admin permissions" {
			t.Fatalf("self-demotion err = %v, want KindValidation", err)
		}
	})

	t.Run("blocks removing last enabled admin permission", func(t *testing.T) {
		store := newStore()
		users := &fakeUserRoleReader{
			actorHasRole:     false,
			hasEnabledUsers:  true,
			remainingEnabled: map[string]int64{"role:write": 1, "user:write": 0},
		}
		svc := New(store, users)
		_, err := svc.UpdateByActor(ctx, actor, "role-admin", roledto.SaveInput{
			Code: "admin", Name: "Admin", PermissionCodes: []string{"role:read", "role:write"},
		})
		if !apperror.IsKind(err, apperror.KindConflict) || err.Error() != "Cannot remove the last enabled admin permission" {
			t.Fatalf("last-admin err = %v, want KindConflict", err)
		}
	})

	t.Run("allows removing critical permission when actor and system have another admin role", func(t *testing.T) {
		store := newStore()
		users := &fakeUserRoleReader{
			actorHasRole:     true,
			actorHasOther:    map[string]bool{"role:write": true, "user:write": true},
			hasEnabledUsers:  true,
			remainingEnabled: map[string]int64{"role:write": 1, "user:write": 1},
		}
		svc := New(store, users)
		updated, err := svc.UpdateByActor(ctx, actor, " role-admin ", roledto.SaveInput{
			Code: "admin", Name: "Admin", PermissionCodes: []string{"role:read"},
		})
		if err != nil {
			t.Fatalf("expected allowed update, got %v", err)
		}
		if len(updated.PermissionCodes) != 1 || updated.PermissionCodes[0] != "role:read" {
			t.Fatalf("unexpected updated permissions: %+v", updated.PermissionCodes)
		}
		// Unchanged code & name skipped duplicate checks; no post-write RoleById reload.
		if store.codeChecks != 0 || store.nameChecks != 0 || store.roleByIdCalls != 1 {
			t.Fatalf("expected 0 code/name checks and 1 RoleById call, got code=%d name=%d byId=%d", store.codeChecks, store.nameChecks, store.roleByIdCalls)
		}
	})

	t.Run("allows removing critical permission when no enabled users hold role", func(t *testing.T) {
		store := newStore()
		users := &fakeUserRoleReader{
			actorHasRole:     false,
			hasEnabledUsers:  false,
			remainingEnabled: map[string]int64{},
		}
		svc := New(store, users)
		if _, err := svc.UpdateByActor(ctx, actor, "role-admin", roledto.SaveInput{
			Code: "admin", Name: "Admin", PermissionCodes: []string{"role:read"},
		}); err != nil {
			t.Fatalf("expected update to succeed when no enabled users hold role, got %v", err)
		}
	})
}

func TestRoleServiceMapsConcurrentRepositoryErrors(t *testing.T) {
	ctx := t.Context()
	store := &fakeRoleStore{
		roles:      map[string]model.Role{"r-1": {Id: "r-1", Code: "dev", Name: "Dev"}},
		rolePerms:  map[string][]string{"r-1": {"role:read"}},
		validPerms: map[string]struct{}{"role:read": {}},
	}
	svc := New(store, &fakeUserRoleReader{})

	store.createErr = repository.ErrDuplicate
	if _, err := svc.Create(ctx, roledto.SaveInput{Code: "race", Name: "Race"}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("create ErrDuplicate = %v, want KindConflict", err)
	}
	store.createErr = repository.ErrMissingReference
	if _, err := svc.Create(ctx, roledto.SaveInput{Code: "race", Name: "Race"}); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("create ErrMissingReference = %v, want KindNotFound", err)
	}
	store.createErr = nil

	store.updateErr = repository.ErrDuplicate
	if _, err := svc.UpdateByActor(ctx, roledto.Actor{}, "r-1", roledto.SaveInput{Code: "dev", Name: "Dev", PermissionCodes: []string{"role:read"}}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("update ErrDuplicate = %v, want KindConflict", err)
	}
	store.updateErr = repository.ErrNotFound
	if _, err := svc.UpdateByActor(ctx, roledto.Actor{}, "r-1", roledto.SaveInput{Code: "dev", Name: "Dev", PermissionCodes: []string{"role:read"}}); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("update ErrNotFound = %v, want KindNotFound", err)
	}
	store.updateErr = nil

	store.deleteErr = repository.ErrReferenced
	if err := svc.Delete(ctx, "r-1"); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("delete ErrReferenced = %v, want KindValidation", err)
	}
	store.deleteErr = repository.ErrNotFound
	if err := svc.Delete(ctx, "r-1"); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("delete ErrNotFound = %v, want KindNotFound", err)
	}
}

type fakeRoleStore struct {
	repository.RoleStore
	roles         map[string]model.Role
	rolePerms     map[string][]string
	validPerms    map[string]struct{}
	roleByIdCalls int
	codeChecks    int
	nameChecks    int
	createErr     error
	updateErr     error
	deleteErr     error
}

func (s *fakeRoleStore) RoleById(_ context.Context, id string) (model.Role, error) {
	s.roleByIdCalls++
	if role, ok := s.roles[id]; ok {
		return role, nil
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *fakeRoleStore) RoleByCode(_ context.Context, code string) (model.Role, error) {
	s.codeChecks++
	for _, role := range s.roles {
		if role.Code == code {
			return role, nil
		}
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *fakeRoleStore) RoleByName(_ context.Context, name string) (model.Role, error) {
	s.nameChecks++
	for _, role := range s.roles {
		if role.Name == name {
			return role, nil
		}
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *fakeRoleStore) PermissionCodesExist(_ context.Context, codes []string) (map[string]struct{}, error) {
	found := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		if _, ok := s.validPerms[code]; ok {
			found[code] = struct{}{}
		}
	}
	return found, nil
}

func (s *fakeRoleStore) RolePermissionCodesByRoleIds(_ context.Context, roleIds []string) (map[string][]string, error) {
	out := make(map[string][]string, len(roleIds))
	for _, id := range roleIds {
		out[id] = s.rolePerms[id]
	}
	return out, nil
}

func (s *fakeRoleStore) CreateRole(_ context.Context, role model.Role, permissionCodes []string) error {
	if s.createErr != nil {
		return s.createErr
	}
	if s.roles == nil {
		s.roles = map[string]model.Role{}
	}
	if s.rolePerms == nil {
		s.rolePerms = map[string][]string{}
	}
	s.roles[role.Id] = role
	s.rolePerms[role.Id] = permissionCodes
	return nil
}

func (s *fakeRoleStore) UpdateRole(_ context.Context, role model.Role, permissionCodes []string) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	s.roles[role.Id] = role
	s.rolePerms[role.Id] = permissionCodes
	return nil
}

func (s *fakeRoleStore) DeleteRole(_ context.Context, roleId string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.roles, roleId)
	return nil
}

type fakeUserRoleReader struct {
	hasUsers         bool
	hasEnabledUsers  bool
	actorHasRole     bool
	actorHasOther    map[string]bool
	remainingEnabled map[string]int64
}

func (f *fakeUserRoleReader) HasUsersWithRole(context.Context, string) (bool, error) {
	return f.hasUsers, nil
}

func (f *fakeUserRoleReader) HasEnabledUsersWithRole(context.Context, string) (bool, error) {
	return f.hasEnabledUsers, nil
}

func (f *fakeUserRoleReader) CountEnabledUsersWithPermissionExcludingRole(_ context.Context, permissionCode, _ string) (int64, error) {
	return f.remainingEnabled[permissionCode], nil
}

func (f *fakeUserRoleReader) UserHasRole(context.Context, string, string) (bool, error) {
	return f.actorHasRole, nil
}

func (f *fakeUserRoleReader) UserHasPermissionExcludingRole(_ context.Context, _, permissionCode, _ string) (bool, error) {
	return f.actorHasOther[permissionCode], nil
}
