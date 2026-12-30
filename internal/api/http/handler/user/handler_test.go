package userhandler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	usersvc "github.com/leoninew/pomelo-orbit/internal/application/user/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestUserHandlersAllEndpointsContract(t *testing.T) {
	router, store, projects, adminToken, readOnlyToken, userWriteOnlyToken := newTestUserRouter(t)

	t.Run("unauthenticated and permission guards", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodGet, "/api/user", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPost, "/api/user", readOnlyToken, `{"username":"x","email":"x@example.test","password":"secret1"}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("read-only create status = %d, want 403", rec.Code)
		}
	})

	t.Run("GET /api/user returns paginated list", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodGet, "/api/user?page=1&per_page=10", readOnlyToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		items, ok := payload["items"].([]any)
		if !ok || len(items) < 2 {
			t.Fatalf("unexpected list payload: %s", rec.Body.String())
		}
	})

	t.Run("POST /api/user creates directly without post-write Detail lookups", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodPost, "/api/user", adminToken, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPost, "/api/user", adminToken, `{"username":"dup","email":"admin@example.test","password":"secret1"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate email status = %d, want 409, body = %s", rec.Code, rec.Body.String())
		}

		beforeDetailCalls := store.roleDetailCalls
		rec = performUserRequest(router, http.MethodPost, "/api/user", adminToken, `{"username":"newbie","email":"newbie@example.test","password":"secret1"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
		if store.roleDetailCalls != beforeDetailCalls {
			t.Fatalf("CreateUser should not call Detail/UserRoleDetails after Create, calls=%d", store.roleDetailCalls-beforeDetailCalls)
		}
	})

	t.Run("GET /api/user/:user_id returns 200 and 404", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodGet, "/api/user/user-target", readOnlyToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get status = %d, body = %s", rec.Code, rec.Body.String())
		}
		rec = performUserRequest(router, http.MethodGet, "/api/user/missing", readOnlyToken, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("get missing status = %d, want 404", rec.Code)
		}
	})

	t.Run("PUT /api/user/:user_id enforces JSON, privilege, and updates", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodPut, "/api/user/user-target", adminToken, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPut, "/api/user/user-admin", userWriteOnlyToken, `{"email":"hijack@example.test"}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("user:write-only updating admin status = %d, want 403", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPut, "/api/user/user-target", adminToken, `{"username":"target_renamed"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("PUT /api/user/:user_id/role enforces role:write, self-demotion, and updates", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodPut, "/api/user/user-target/role", adminToken, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPut, "/api/user/user-target/role", userWriteOnlyToken, `{"role_ids":["r-viewer"]}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing role:write status = %d, want 403", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPut, "/api/user/user-admin/role", adminToken, `{"role_ids":["r-viewer"]}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("self demotion status = %d, want 409, body = %s", rec.Code, rec.Body.String())
		}
		rec = performUserRequest(router, http.MethodPut, "/api/user/user-target/role", adminToken, `{"role_ids":["r-viewer"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("set roles status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("POST /api/user/:user_id/disable and /enable", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodPost, "/api/user/user-target/disable", adminToken, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("disable invalid json status = %d, want 400", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPost, "/api/user/user-target/disable", adminToken, `{}`)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("disable status = %d, want 204, body = %s", rec.Code, rec.Body.String())
		}
		rec = performUserRequest(router, http.MethodPost, "/api/user/user-target/enable", adminToken, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("enable invalid json status = %d, want 400", rec.Code)
		}
		rec = performUserRequest(router, http.MethodPost, "/api/user/user-target/enable", adminToken, `{}`)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("enable status = %d, want 204, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("DELETE /api/user/:user_id enforces self-delete, sole project member, and deletes", func(t *testing.T) {
		rec := performUserRequest(router, http.MethodDelete, "/api/user/user-admin", adminToken, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("self-delete status = %d, want 400", rec.Code)
		}
		projects.err = apperror.New(apperror.KindConflict, "Cannot remove user who is the last member of a project")
		rec = performUserRequest(router, http.MethodDelete, "/api/user/user-target", adminToken, "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("sole member delete status = %d, want 409", rec.Code)
		}
		projects.err = nil
		rec = performUserRequest(router, http.MethodDelete, "/api/user/user-target", adminToken, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204, body = %s", rec.Code, rec.Body.String())
		}
	})
}

func performUserRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	router.ServeHTTP(rec, req)
	return rec
}

func newTestUserRouter(t *testing.T) (*gin.Engine, *handlerUserStore, *handlerProjectMembership, string, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	store := &handlerUserStore{
		users: map[string]model.User{
			"user-admin":    {Id: "user-admin", Username: "admin", Email: "admin@example.test", Status: "enabled", AuthSource: "password", CreatedAt: now, UpdatedAt: now},
			"user-readonly": {Id: "user-readonly", Username: "reader", Email: "reader@example.test", Status: "enabled", AuthSource: "password", CreatedAt: now, UpdatedAt: now},
			"user-writer":   {Id: "user-writer", Username: "writer", Email: "writer@example.test", Status: "enabled", AuthSource: "password", CreatedAt: now, UpdatedAt: now},
			"user-target":   {Id: "user-target", Username: "target", Email: "target@example.test", Status: "enabled", AuthSource: "password", CreatedAt: now, UpdatedAt: now},
		},
		perms: map[string][]string{
			"user-admin":    {"user:read", "user:write", "role:read", "role:write"},
			"user-readonly": {"user:read"},
			"user-writer":   {"user:read", "user:write"},
			"user-target":   {"user:read"},
		},
		roles: map[string][]model.Role{
			"user-admin": {{Id: "r-admin", Code: "admin", Name: "Admin"}},
		},
		permCounts: map[string]int64{"role:write": 1, "user:write": 2},
	}
	roleStore := &handlerRoleStore{
		roles: map[string]model.Role{
			"r-admin":  {Id: "r-admin", Code: "admin", Name: "Admin"},
			"r-viewer": {Id: "r-viewer", Code: "viewer", Name: "Viewer"},
		},
		perms: map[string][]string{
			"r-admin":  {"user:write", "role:write"},
			"r-viewer": {"user:read"},
		},
	}
	projects := &handlerProjectMembership{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	sign := func(id string) string {
		tok, err := tokens.Sign(id, "user")
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	auth := security.New(logger, authsvc.New(store, nil, tokens, logger, ""))
	svc := usersvc.New(store, roleStore, projects).WithTransactionRunner(handlerTxRunner{})
	h := New(logger, svc, auth)

	router := gin.New()
	router.GET("/api/user", h.ListUsers)
	router.POST("/api/user", h.CreateUser)
	router.GET("/api/user/:user_id", h.GetUser)
	router.PUT("/api/user/:user_id", h.UpdateUser)
	router.PUT("/api/user/:user_id/role", h.UpdateUserRoles)
	router.POST("/api/user/:user_id/disable", h.DisableUser)
	router.POST("/api/user/:user_id/enable", h.EnableUser)
	router.DELETE("/api/user/:user_id", h.DeleteUser)
	return router, store, projects, sign("user-admin"), sign("user-readonly"), sign("user-writer")
}

type handlerTxRunner struct{}

func (handlerTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type handlerProjectMembership struct {
	err error
}

func (p *handlerProjectMembership) RemoveUserFromAllProjects(context.Context, string) error {
	return p.err
}

type handlerRoleStore struct {
	repository.RoleStore
	roles map[string]model.Role
	perms map[string][]string
}

func (r *handlerRoleStore) RoleById(_ context.Context, id string) (model.Role, error) {
	if role, ok := r.roles[id]; ok {
		return role, nil
	}
	return model.Role{}, repository.ErrNotFound
}

func (r *handlerRoleStore) RolesByIds(_ context.Context, ids []string) (map[string]model.Role, error) {
	out := make(map[string]model.Role, len(ids))
	for _, id := range ids {
		if role, ok := r.roles[id]; ok {
			out[id] = role
		}
	}
	return out, nil
}

func (r *handlerRoleStore) RolePermissionCodesByRoleIds(_ context.Context, ids []string) (map[string][]string, error) {
	out := make(map[string][]string, len(ids))
	for _, id := range ids {
		out[id] = r.perms[id]
	}
	return out, nil
}

type handlerUserStore struct {
	repository.UserStore
	users           map[string]model.User
	perms           map[string][]string
	roles           map[string][]model.Role
	permCounts      map[string]int64
	roleDetailCalls int
}

func (s *handlerUserStore) UserById(_ context.Context, id string) (model.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return model.User{}, repository.ErrNotFound
}

func (s *handlerUserStore) UserByUsername(_ context.Context, username string) (model.User, error) {
	for _, u := range s.users {
		if u.Username == username {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}

func (s *handlerUserStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}

func (s *handlerUserStore) UserRoles(context.Context, string) ([]string, error) { return nil, nil }

func (s *handlerUserStore) UserPermissions(_ context.Context, userId string) ([]string, error) {
	return s.perms[userId], nil
}

func (s *handlerUserStore) CountEnabledUsersWithPermission(_ context.Context, perm string) (int64, error) {
	return s.permCounts[perm], nil
}

func (s *handlerUserStore) ListUsers(_ context.Context, page, perPage int, _ string) (repository.Page[model.User], error) {
	items := make([]model.User, 0, len(s.users))
	for _, u := range s.users {
		items = append(items, u)
	}
	return repository.Page[model.User]{Items: items, Total: len(items), Page: page, PerPage: perPage}, nil
}

func (s *handlerUserStore) UserRolesByUserIds(_ context.Context, ids []string) (map[string][]model.Role, error) {
	out := make(map[string][]model.Role, len(ids))
	for _, id := range ids {
		out[id] = s.roles[id]
	}
	return out, nil
}

func (s *handlerUserStore) UserRoleDetails(_ context.Context, id string) ([]model.Role, error) {
	s.roleDetailCalls++
	return s.roles[id], nil
}

func (s *handlerUserStore) CreateUser(_ context.Context, u model.User) error {
	s.users[u.Id] = u
	return nil
}

func (s *handlerUserStore) UpdateUser(_ context.Context, u model.User) error {
	s.users[u.Id] = u
	return nil
}

func (s *handlerUserStore) SetUserStatus(_ context.Context, id, status string) error {
	u := s.users[id]
	u.Status = status
	s.users[id] = u
	return nil
}

func (s *handlerUserStore) SetUserRoles(_ context.Context, id string, roleIds []string) error {
	roles := make([]model.Role, 0, len(roleIds))
	for _, roleId := range roleIds {
		roles = append(roles, model.Role{Id: roleId, Code: roleId, Name: roleId})
	}
	s.roles[id] = roles
	return nil
}

func (s *handlerUserStore) DeleteUserRoles(_ context.Context, id string) error {
	delete(s.roles, id)
	return nil
}

func (s *handlerUserStore) DeleteUser(_ context.Context, id string) error {
	delete(s.users, id)
	return nil
}
