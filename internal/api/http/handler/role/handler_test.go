package rolehandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	rolesvc "github.com/leoninew/pomelo-orbit/internal/application/role/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testJWTSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestRoleHandlersHTTPContract(t *testing.T) {
	router, store, users, tokens := newTestRoleRouter(t)

	t.Run("unauthenticated and forbidden rejected", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodGet, "/api/role", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodGet, "/api/role", tokens.noPerms, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing role:read status = %d, want 403", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodPost, "/api/role", tokens.readOnly, `{"code":"dev","name":"Dev"}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing role:write status = %d, want 403", rec.Code)
		}
	})

	t.Run("GET /api/role returns paginated roles, clamps pagination, and maps store errors", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodGet, "/api/role?page=1&per_page=10", tokens.readOnly, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if items, ok := payload["items"].([]any); !ok || len(items) != 1 {
			t.Fatalf("unexpected list payload: %s", rec.Body.String())
		}

		hugePage := strconv.Itoa(math.MaxInt32)
		rec = performRoleRequest(router, http.MethodGet, "/api/role?page="+hugePage, tokens.readOnly, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("huge page status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if pageNum, _ := payload["page"].(float64); pageNum < 0 || int(pageNum) != math.MaxInt32 {
			t.Fatalf("unexpected clamped page = %v", pageNum)
		}

		store.listErr = errors.New("db offline")
		rec = performRoleRequest(router, http.MethodGet, "/api/role", tokens.readOnly, "")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("list error status = %d, want 500", rec.Code)
		}
		store.listErr = nil
	})

	t.Run("GET /api/role/permission returns permissions list and maps errors", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodGet, "/api/role/permission", tokens.readOnly, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list permissions status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if items, ok := payload["items"].([]any); !ok || len(items) != 3 {
			t.Fatalf("unexpected permissions payload: %s", rec.Body.String())
		}

		store.listPermsErr = errors.New("db offline")
		rec = performRoleRequest(router, http.MethodGet, "/api/role/permission", tokens.readOnly, "")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("list permissions error status = %d, want 500", rec.Code)
		}
		store.listPermsErr = nil
	})

	t.Run("GET /api/role/:role_id trims role_id and handles 200/404", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodGet, "/api/role/%20role-admin%20", tokens.readOnly, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get role status = %d, body = %s", rec.Code, rec.Body.String())
		}
		rec = performRoleRequest(router, http.MethodGet, "/api/role/missing", tokens.readOnly, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing role status = %d, want 404", rec.Code)
		}
	})

	t.Run("POST /api/role returns normalized permission_codes and handles 400/409/201", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodPost, "/api/role", tokens.admin, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodPost, "/api/role", tokens.admin, `{"code":"bad!","name":"Bad"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid code status = %d, want 400", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodPost, "/api/role", tokens.admin, `{"code":"admin","name":"Duplicate"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate code status = %d, want 409", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodPost, "/api/role", tokens.admin, `{"code":"operator","name":"Operator","permission_codes":[" user:write ","role:read"]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create role status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		perms, _ := created["permission_codes"].([]any)
		if len(perms) != 2 || perms[0] != "role:read" || perms[1] != "user:write" {
			t.Fatalf("expected normalized sorted permission_codes, got %v", perms)
		}
	})

	t.Run("PUT /api/role/:role_id enforces actor self-demotion (400), last admin (409), 404, and 200", func(t *testing.T) {
		rec := performRoleRequest(router, http.MethodPut, "/api/role/role-admin", tokens.admin, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performRoleRequest(router, http.MethodPut, "/api/role/missing", tokens.admin, `{"code":"x","name":"X"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing update status = %d, want 404", rec.Code)
		}

		// Self-demotion -> 400.
		users.actorHasRole = true
		users.actorHasOther = map[string]bool{}
		users.hasEnabledUsers = true
		users.remainingEnabled = map[string]int64{"role:write": 1, "user:write": 1}
		rec = performRoleRequest(router, http.MethodPut, "/api/role/role-admin", tokens.admin, `{"code":"admin","name":"Admin","permission_codes":["role:read","user:write"]}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("self-demotion status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}

		// Last enabled admin -> 409.
		users.actorHasRole = false
		users.remainingEnabled = map[string]int64{"role:write": 0, "user:write": 1}
		rec = performRoleRequest(router, http.MethodPut, "/api/role/role-admin", tokens.admin, `{"code":"admin","name":"Admin","permission_codes":["role:read","user:write"]}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("last enabled admin status = %d, want 409, body = %s", rec.Code, rec.Body.String())
		}

		// Valid rename keeping critical permissions -> 200.
		rec = performRoleRequest(router, http.MethodPut, "/api/role/%20role-admin%20", tokens.admin, `{"code":"admin","name":"Super Admin","permission_codes":["user:write","role:write","role:read"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}
		var updated map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
			t.Fatal(err)
		}
		if updated["name"] != "Super Admin" {
			t.Fatalf("unexpected updated payload: %s", rec.Body.String())
		}
	})

	t.Run("DELETE /api/role/:role_id handles 400 assigned, 404 missing, and 204 success", func(t *testing.T) {
		users.hasUsers = true
		rec := performRoleRequest(router, http.MethodDelete, "/api/role/role-admin", tokens.admin, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("assigned delete status = %d, want 400", rec.Code)
		}
		users.hasUsers = false

		rec = performRoleRequest(router, http.MethodDelete, "/api/role/missing", tokens.admin, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing delete status = %d, want 404", rec.Code)
		}

		rec = performRoleRequest(router, http.MethodDelete, "/api/role/%20role-admin%20", tokens.admin, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204", rec.Code)
		}
	})
}

func TestClampInt32(t *testing.T) {
	if got := transport.ClampInt32(-1); got != 0 {
		t.Fatalf("ClampInt32(-1) = %d, want 0", got)
	}
	if got := transport.ClampInt32(15); got != 15 {
		t.Fatalf("ClampInt32(15) = %d, want 15", got)
	}
	if got := transport.ClampInt32(math.MaxInt32); got != math.MaxInt32 {
		t.Fatalf("ClampInt32(MaxInt32) = %d, want MaxInt32", got)
	}
}

type roleTestTokens struct {
	admin    string
	readOnly string
	noPerms  string
}

func performRoleRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestRoleRouter(t *testing.T) (*gin.Engine, *handlerRoleStore, *handlerUserRoleReader, roleTestTokens) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	store := &handlerRoleStore{
		roles: map[string]model.Role{
			"role-admin": {Id: "role-admin", Code: "admin", Name: "Admin", CreatedAt: now, UpdatedAt: now},
		},
		rolePerms: map[string][]string{
			"role-admin": {"role:read", "role:write", "user:write"},
		},
		permissions: []model.Permission{
			{Id: "p-1", Code: "role:read", Name: "Role Read"},
			{Id: "p-2", Code: "role:write", Name: "Role Write"},
			{Id: "p-3", Code: "user:write", Name: "User Write"},
		},
	}
	users := &handlerUserRoleReader{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokenSvc := jwt.NewTokenService(testJWTSecret)
	sign := func(userId string) string {
		tok, err := tokenSvc.Sign(userId, "user")
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokenSvc, logger, ""))
	svc := rolesvc.New(store, users)
	h := New(logger, svc, auth)

	router := gin.New()
	router.GET("/api/role", h.ListRoles)
	router.POST("/api/role", h.CreateRole)
	router.GET("/api/role/permission", h.ListPermissions)
	router.GET("/api/role/:role_id", h.GetRole)
	router.PUT("/api/role/:role_id", h.UpdateRole)
	router.DELETE("/api/role/:role_id", h.DeleteRole)

	return router, store, users, roleTestTokens{
		admin:    sign("user-admin"),
		readOnly: sign("user-reader"),
		noPerms:  sign("user-basic"),
	}
}

type handlerAuthStore struct{ repository.UserStore }

func (handlerAuthStore) UserById(_ context.Context, id string) (model.User, error) {
	return model.User{Id: id, Username: id, Status: "enabled"}, nil
}
func (handlerAuthStore) UserRoles(context.Context, string) ([]string, error) { return nil, nil }
func (handlerAuthStore) UserPermissions(_ context.Context, userId string) ([]string, error) {
	switch userId {
	case "user-admin":
		return []string{"role:read", "role:write", "user:write"}, nil
	case "user-reader":
		return []string{"role:read"}, nil
	default:
		return []string{}, nil
	}
}

type handlerRoleStore struct {
	repository.RoleStore
	roles        map[string]model.Role
	rolePerms    map[string][]string
	permissions  []model.Permission
	listErr      error
	listPermsErr error
}

func (s *handlerRoleStore) RoleById(_ context.Context, id string) (model.Role, error) {
	if role, ok := s.roles[id]; ok {
		return role, nil
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *handlerRoleStore) RoleByCode(_ context.Context, code string) (model.Role, error) {
	for _, role := range s.roles {
		if role.Code == code {
			return role, nil
		}
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *handlerRoleStore) RoleByName(_ context.Context, name string) (model.Role, error) {
	for _, role := range s.roles {
		if role.Name == name {
			return role, nil
		}
	}
	return model.Role{}, repository.ErrNotFound
}

func (s *handlerRoleStore) ListRoles(_ context.Context, page, perPage int, _ string) (repository.Page[model.Role], error) {
	if s.listErr != nil {
		return repository.Page[model.Role]{}, s.listErr
	}
	items := make([]model.Role, 0, len(s.roles))
	for _, role := range s.roles {
		items = append(items, role)
	}
	if page > 1 {
		items = []model.Role{}
	}
	return repository.Page[model.Role]{Items: items, Total: len(s.roles), Page: page, PerPage: perPage}, nil
}

func (s *handlerRoleStore) ListPermissions(context.Context) ([]model.Permission, error) {
	if s.listPermsErr != nil {
		return nil, s.listPermsErr
	}
	return s.permissions, nil
}

func (s *handlerRoleStore) PermissionCodesExist(_ context.Context, codes []string) (map[string]struct{}, error) {
	valid := map[string]struct{}{}
	for _, perm := range s.permissions {
		valid[perm.Code] = struct{}{}
	}
	found := map[string]struct{}{}
	for _, code := range codes {
		if _, ok := valid[code]; ok {
			found[code] = struct{}{}
		}
	}
	return found, nil
}

func (s *handlerRoleStore) RolePermissionCodesByRoleIds(_ context.Context, roleIds []string) (map[string][]string, error) {
	out := make(map[string][]string, len(roleIds))
	for _, id := range roleIds {
		out[id] = s.rolePerms[id]
	}
	return out, nil
}

func (s *handlerRoleStore) CreateRole(_ context.Context, role model.Role, permissionCodes []string) error {
	s.roles[role.Id] = role
	s.rolePerms[role.Id] = permissionCodes
	return nil
}

func (s *handlerRoleStore) UpdateRole(_ context.Context, role model.Role, permissionCodes []string) error {
	if _, ok := s.roles[role.Id]; !ok {
		return repository.ErrNotFound
	}
	s.roles[role.Id] = role
	s.rolePerms[role.Id] = permissionCodes
	return nil
}

func (s *handlerRoleStore) DeleteRole(_ context.Context, roleId string) error {
	if _, ok := s.roles[roleId]; !ok {
		return repository.ErrNotFound
	}
	delete(s.roles, roleId)
	delete(s.rolePerms, roleId)
	return nil
}

type handlerUserRoleReader struct {
	hasUsers         bool
	hasEnabledUsers  bool
	actorHasRole     bool
	actorHasOther    map[string]bool
	remainingEnabled map[string]int64
}

func (r *handlerUserRoleReader) HasUsersWithRole(context.Context, string) (bool, error) {
	return r.hasUsers, nil
}

func (r *handlerUserRoleReader) HasEnabledUsersWithRole(context.Context, string) (bool, error) {
	return r.hasEnabledUsers, nil
}

func (r *handlerUserRoleReader) CountEnabledUsersWithPermissionExcludingRole(_ context.Context, permissionCode, _ string) (int64, error) {
	return r.remainingEnabled[permissionCode], nil
}

func (r *handlerUserRoleReader) UserHasRole(context.Context, string, string) (bool, error) {
	return r.actorHasRole, nil
}

func (r *handlerUserRoleReader) UserHasPermissionExcludingRole(_ context.Context, _, permissionCode, _ string) (bool, error) {
	return r.actorHasOther[permissionCode], nil
}
