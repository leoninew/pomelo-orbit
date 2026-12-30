package usersvc

import (
	"context"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	userdto "github.com/leoninew/pomelo-orbit/internal/application/user/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestUserServiceValidatesFieldsBeforeSaving(t *testing.T) {
	for _, test := range []struct {
		name     string
		username string
		password string
		email    string
		valid    bool
	}{
		{name: "36 character password", username: "operator", password: strings.Repeat("a", 36), email: "operator@example.test", valid: true},
		{name: "37 character password", username: "operator", password: strings.Repeat("a", 37), email: "operator@example.test"},
		{name: "whitespace-only password", username: "operator", password: "      ", email: "operator@example.test"},
		{name: "missing email", username: "operator", password: "secret1"},
		{name: "50 CJK runes username", username: strings.Repeat("用", 50), password: "secret1", email: "cjk@example.test", valid: true},
		{name: "51 CJK runes username", username: strings.Repeat("用", 51), password: "secret1", email: "cjk@example.test"},
		{name: "control character in username", username: "bad\nname", password: "secret1", email: "bad@example.test"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeUserStore()
			service := New(store, nil, nil)
			user, err := service.Create(context.Background(), userdto.CreateInput{Username: test.username, Password: test.password, Email: test.email})
			if !test.valid {
				if !apperror.IsKind(err, apperror.KindValidation) || len(store.saved) != 0 {
					t.Fatalf("error=%v saved=%d", err, len(store.saved))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(store.saved) != 1 || store.saved[0].Id != user.Id {
				t.Fatalf("saved users=%+v", store.saved)
			}
			if err := bcrypt.CompareHashAndPassword([]byte(store.saved[0].PasswordHash), []byte(test.password)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUserServiceListAndDetailDerivesPermissionsWithoutExtraQuery(t *testing.T) {
	store := newFakeUserStore()
	store.users["u1"] = model.User{Id: "u1", Username: "alice", Email: "alice@example.test", Status: "enabled"}
	store.roleDetails["u1"] = []model.Role{{Id: "r1", Code: "admin"}, {Id: "r2", Code: "ops"}}
	roles := &fakeRoleStore{
		permsByRole: map[string][]string{
			"r1": {"user:write", "role:write"},
			"r2": {"user:write", "project:read"},
		},
	}
	svc := New(store, roles, nil)

	page, err := svc.List(context.Background(), 1, 10, "")
	if err != nil || page.Total != 1 || len(page.Items) != 1 || len(page.Items[0].Roles) != 2 {
		t.Fatalf("List = %+v, err=%v", page, err)
	}

	detail, err := svc.Detail(context.Background(), "u1")
	if err != nil {
		t.Fatalf("Detail err = %v", err)
	}
	if store.userPermCalls != 0 {
		t.Fatalf("Detail must not call UserPermissions, got %d calls", store.userPermCalls)
	}
	wantPerms := []string{"project:read", "role:write", "user:write"}
	if !slices.Equal(detail.Permissions, wantPerms) {
		t.Fatalf("Detail permissions = %v, want %v", detail.Permissions, wantPerms)
	}
}

func TestUserServicePrivilegeHierarchyAndLockoutGuards(t *testing.T) {
	newAdminFixture := func() (*fakeUserStore, *fakeRoleStore, *fakeProjectMembership, Service) {
		store := newFakeUserStore()
		store.users["admin-1"] = model.User{Id: "admin-1", Username: "admin1", Email: "admin1@example.test", Status: "enabled"}
		store.users["operator-1"] = model.User{Id: "operator-1", Username: "op1", Email: "op1@example.test", Status: "enabled"}
		store.userPerms["admin-1"] = []string{"user:write", "role:write"}
		store.userPerms["operator-1"] = []string{"user:write"}
		store.permCounts["role:write"] = 1
		store.permCounts["user:write"] = 1
		roles := &fakeRoleStore{
			roles: map[string]model.Role{
				"r-admin":  {Id: "r-admin", Code: "admin"},
				"r-viewer": {Id: "r-viewer", Code: "viewer"},
			},
			permsByRole: map[string][]string{
				"r-admin":  {"user:write", "role:write"},
				"r-viewer": {"user:read"},
			},
		}
		projects := &fakeProjectMembership{}
		return store, roles, projects, New(store, roles, projects).WithTransactionRunner(userTestTxRunner{})
	}

	t.Run("user:write-only actor cannot modify, disable, or delete role:write user", func(t *testing.T) {
		_, _, _, svc := newAdminFixture()
		actor := userdto.Actor{UserId: "operator-1", Permissions: []string{"user:write"}}

		if _, err := svc.UpdateByActor(t.Context(), actor, "admin-1", userdto.UpdateInput{Email: ptr("hijack@example.test")}); !apperror.IsKind(err, apperror.KindForbidden) {
			t.Fatalf("update admin email err = %v, want forbidden", err)
		}
		if _, err := svc.UpdateByActor(t.Context(), actor, "admin-1", userdto.UpdateInput{Password: ptr("newpass123")}); !apperror.IsKind(err, apperror.KindForbidden) {
			t.Fatalf("update admin password err = %v, want forbidden", err)
		}
		if err := svc.SetStatusByActor(t.Context(), actor, "admin-1", "disabled"); !apperror.IsKind(err, apperror.KindForbidden) {
			t.Fatalf("disable admin err = %v, want forbidden", err)
		}
		if err := svc.DeleteByActor(t.Context(), actor, "admin-1"); !apperror.IsKind(err, apperror.KindForbidden) {
			t.Fatalf("delete admin err = %v, want forbidden", err)
		}
	})

	t.Run("SetRoles forbids self-demotion and last enabled admin demotion", func(t *testing.T) {
		store, _, _, svc := newAdminFixture()
		selfActor := userdto.Actor{UserId: "admin-1", Permissions: []string{"user:write", "role:write"}}
		store.permCounts["role:write"] = 2
		store.permCounts["user:write"] = 2
		if _, err := svc.SetRoles(t.Context(), selfActor, "admin-1", []string{"r-viewer"}); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("self demotion err = %v, want conflict", err)
		}

		otherActor := userdto.Actor{UserId: "admin-2", Permissions: []string{"user:write", "role:write"}}
		store.permCounts["role:write"] = 1
		if _, err := svc.SetRoles(t.Context(), otherActor, "admin-1", []string{"r-viewer"}); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("last admin demotion err = %v, want conflict", err)
		}

		store.permCounts["role:write"] = 2
		store.permCounts["user:write"] = 2
		if _, err := svc.SetRoles(t.Context(), otherActor, "admin-1", []string{"r-viewer"}); err != nil {
			t.Fatalf("demoting admin when count=2 failed: %v", err)
		}
	})

	t.Run("last enabled admin cannot be disabled or deleted", func(t *testing.T) {
		_, _, _, svc := newAdminFixture()
		otherAdmin := userdto.Actor{UserId: "admin-2", Permissions: []string{"user:write", "role:write"}}
		if err := svc.SetStatusByActor(t.Context(), otherAdmin, "admin-1", "disabled"); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("disable last admin err = %v, want conflict", err)
		}
		if _, err := svc.UpdateByActor(t.Context(), otherAdmin, "admin-1", userdto.UpdateInput{Status: ptr("disabled")}); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("update last admin disabled err = %v, want conflict", err)
		}
		if err := svc.DeleteByActor(t.Context(), otherAdmin, "admin-1"); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("delete last admin err = %v, want conflict", err)
		}
	})

	t.Run("DeleteByActor checks project orphan guard before deleting roles", func(t *testing.T) {
		store, _, projects, svc := newAdminFixture()
		store.permCounts["role:write"] = 2
		store.permCounts["user:write"] = 2
		projects.removeErr = apperror.New(apperror.KindConflict, "Cannot remove user who is the last member of a project")
		otherAdmin := userdto.Actor{UserId: "admin-2", Permissions: []string{"user:write", "role:write"}}
		err := svc.DeleteByActor(t.Context(), otherAdmin, "admin-1")
		if !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("delete sole project member err = %v, want conflict", err)
		}
		if store.deletedRolesCalls != 0 || store.deletedUserCalls != 0 {
			t.Fatalf("roles or user deleted despite project conflict: roles=%d user=%d", store.deletedRolesCalls, store.deletedUserCalls)
		}
	})

	t.Run("Create maps duplicate db race to conflict", func(t *testing.T) {
		store := newFakeUserStore()
		store.createErr = repository.ErrDuplicate
		svc := New(store, nil, nil)
		_, err := svc.Create(t.Context(), userdto.CreateInput{Username: "race", Password: "secret1", Email: "race@example.test"})
		if !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("create duplicate err = %v, want conflict", err)
		}
	})
}

func TestSetRolesValidatesMultipleRolesInSingleBatchQuery(t *testing.T) {
	newFixture := func() (*fakeUserStore, *fakeRoleStore, Service) {
		store := newFakeUserStore()
		store.users["u-target"] = model.User{Id: "u-target", Username: "bob", Email: "bob@example.test", Status: "enabled"}
		store.userPerms["u-target"] = []string{"user:read"}
		roles := &fakeRoleStore{
			roles: map[string]model.Role{
				"r-1": {Id: "r-1", Code: "ops", Name: "Ops"},
				"r-2": {Id: "r-2", Code: "dev", Name: "Dev"},
				"r-3": {Id: "r-3", Code: "qa", Name: "QA"},
			},
			permsByRole: map[string][]string{
				"r-1": {"project:read"},
				"r-2": {"service:read"},
				"r-3": {"route:read"},
			},
		}
		return store, roles, New(store, roles, &fakeProjectMembership{}).WithTransactionRunner(userTestTxRunner{})
	}
	actor := userdto.Actor{UserId: "admin-1", Permissions: []string{"user:write", "role:write"}}

	t.Run("multiple roles validated in one RolesByIds call without RoleById", func(t *testing.T) {
		_, roles, svc := newFixture()
		if _, err := svc.SetRoles(t.Context(), actor, "u-target", []string{"r-1", "r-2", "r-3"}); err != nil {
			t.Fatalf("SetRoles err = %v", err)
		}
		if roles.rolesByIdsCalls != 1 || roles.roleByIdCalls != 0 {
			t.Fatalf("expected RolesByIds=1 RoleById=0, got RolesByIds=%d RoleById=%d", roles.rolesByIdsCalls, roles.roleByIdCalls)
		}
	})

	t.Run("missing role returns exact KindNotFound error in single batch query", func(t *testing.T) {
		_, roles, svc := newFixture()
		_, err := svc.SetRoles(t.Context(), actor, "u-target", []string{"r-1", "r-missing-1", "r-missing-2"})
		if !apperror.IsKind(err, apperror.KindNotFound) || err.Error() != "Role r-missing-1 not found" {
			t.Fatalf("SetRoles missing role err = %v, want KindNotFound 'Role r-missing-1 not found'", err)
		}
		if roles.rolesByIdsCalls != 1 || roles.roleByIdCalls != 0 {
			t.Fatalf("expected RolesByIds=1 RoleById=0, got RolesByIds=%d RoleById=%d", roles.rolesByIdsCalls, roles.roleByIdCalls)
		}
	})

	t.Run("empty role list skips role existence query", func(t *testing.T) {
		_, roles, svc := newFixture()
		if _, err := svc.SetRoles(t.Context(), actor, "u-target", []string{}); err != nil {
			t.Fatalf("SetRoles empty err = %v", err)
		}
		if roles.rolesByIdsCalls != 0 || roles.roleByIdCalls != 0 {
			t.Fatalf("expected 0 role lookup calls for empty roleIds, got RolesByIds=%d RoleById=%d", roles.rolesByIdsCalls, roles.roleByIdCalls)
		}
	})
}

func ptr(v string) *string { return &v }

type fakeProjectMembership struct {
	removed   []string
	removeErr error
}

func (f *fakeProjectMembership) RemoveUserFromAllProjects(_ context.Context, userId string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, userId)
	return nil
}

type fakeRoleStore struct {
	repository.RoleStore
	roles           map[string]model.Role
	permsByRole     map[string][]string
	roleByIdCalls   int
	rolesByIdsCalls int
}

func (f *fakeRoleStore) RoleById(_ context.Context, id string) (model.Role, error) {
	f.roleByIdCalls++
	if r, ok := f.roles[id]; ok {
		return r, nil
	}
	return model.Role{}, repository.ErrNotFound
}

func (f *fakeRoleStore) RolesByIds(_ context.Context, ids []string) (map[string]model.Role, error) {
	f.rolesByIdsCalls++
	out := make(map[string]model.Role, len(ids))
	for _, id := range ids {
		if r, ok := f.roles[id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

func (f *fakeRoleStore) RolePermissionCodesByRoleIds(_ context.Context, roleIds []string) (map[string][]string, error) {
	out := make(map[string][]string, len(roleIds))
	for _, id := range roleIds {
		out[id] = f.permsByRole[id]
	}
	return out, nil
}

type fakeUserStore struct {
	repository.UserStore
	users             map[string]model.User
	roleDetails       map[string][]model.Role
	userPerms         map[string][]string
	permCounts        map[string]int64
	saved             []model.User
	userPermCalls     int
	deletedRolesCalls int
	deletedUserCalls  int
	createErr         error
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{
		users:       map[string]model.User{},
		roleDetails: map[string][]model.Role{},
		userPerms:   map[string][]string{},
		permCounts:  map[string]int64{},
	}
}

func (s *fakeUserStore) ListUsers(_ context.Context, page, perPage int, _ string) (repository.Page[model.User], error) {
	items := make([]model.User, 0, len(s.users))
	for _, u := range s.users {
		items = append(items, u)
	}
	return repository.Page[model.User]{Items: items, Total: len(items), Page: page, PerPage: perPage}, nil
}

func (s *fakeUserStore) UserRolesByUserIds(_ context.Context, userIds []string) (map[string][]model.Role, error) {
	out := make(map[string][]model.Role, len(userIds))
	for _, id := range userIds {
		out[id] = s.roleDetails[id]
	}
	return out, nil
}

func (s *fakeUserStore) UserRoleDetails(_ context.Context, userId string) ([]model.Role, error) {
	return s.roleDetails[userId], nil
}

func (s *fakeUserStore) UserById(_ context.Context, id string) (model.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return model.User{}, repository.ErrNotFound
}

func (s *fakeUserStore) UserByUsername(_ context.Context, username string) (model.User, error) {
	for _, u := range s.users {
		if u.Username == username {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}

func (s *fakeUserStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}

func (s *fakeUserStore) UserPermissions(_ context.Context, userId string) ([]string, error) {
	s.userPermCalls++
	return s.userPerms[userId], nil
}

func (s *fakeUserStore) CountEnabledUsersWithPermission(_ context.Context, perm string) (int64, error) {
	return s.permCounts[perm], nil
}

func (s *fakeUserStore) CreateUser(_ context.Context, user model.User) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.saved = append(s.saved, user)
	s.users[user.Id] = user
	return nil
}

func (s *fakeUserStore) UpdateUser(_ context.Context, user model.User) error {
	if _, ok := s.users[user.Id]; !ok {
		return repository.ErrNotFound
	}
	s.users[user.Id] = user
	return nil
}

func (s *fakeUserStore) SetUserStatus(_ context.Context, userId string, status string) error {
	u, ok := s.users[userId]
	if !ok {
		return repository.ErrNotFound
	}
	u.Status = status
	s.users[userId] = u
	return nil
}

func (s *fakeUserStore) SetUserRoles(_ context.Context, userId string, _ []string) error {
	if _, ok := s.users[userId]; !ok {
		return repository.ErrNotFound
	}
	return nil
}

func (s *fakeUserStore) DeleteUserRoles(_ context.Context, _ string) error {
	s.deletedRolesCalls++
	return nil
}

func (s *fakeUserStore) DeleteUser(_ context.Context, userId string) error {
	s.deletedUserCalls++
	delete(s.users, userId)
	return nil
}

type userTestTxRunner struct{}

func (userTestTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
