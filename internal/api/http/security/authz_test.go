package security

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

type fakeAuthStore struct {
	user            model.User
	err             error
	roles           []string
	permissions     []string
	roleCalls       *int
	permissionCalls *int
}

func (s fakeAuthStore) UserById(ctx context.Context, id string) (model.User, error) {
	if s.err != nil {
		return model.User{}, s.err
	}
	return s.user, nil
}

func (s fakeAuthStore) UserRoles(context.Context, string) ([]string, error) {
	if s.roleCalls != nil {
		*s.roleCalls++
	}
	return s.roles, nil
}

func (s fakeAuthStore) UserPermissions(context.Context, string) ([]string, error) {
	if s.permissionCalls != nil {
		*s.permissionCalls++
	}
	return s.permissions, nil
}

func (s fakeAuthStore) UserByUsername(context.Context, string) (model.User, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) UserByEmail(context.Context, string) (model.User, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) UserByOAuthAccount(context.Context, string, string) (model.User, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) CreateUser(context.Context, model.User) error {
	panic("unexpected call")
}

func (s fakeAuthStore) UpdateUser(context.Context, model.User) error {
	panic("unexpected call")
}

func (s fakeAuthStore) SetUserStatus(context.Context, string, string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) DeleteUser(context.Context, string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) DeleteUserRoles(context.Context, string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) MarkUserLoggedIn(context.Context, string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) ListUsers(context.Context, int, int, string) (repository.Page[model.User], error) {
	panic("unexpected call")
}

func (s fakeAuthStore) SaveLoginHistory(context.Context, model.LoginHistory) error {
	panic("unexpected call")
}

func (s fakeAuthStore) ListLoginHistory(context.Context, int, int, string) (repository.Page[model.LoginHistory], error) {
	panic("unexpected call")
}

func (s fakeAuthStore) CreateMCPAccessToken(context.Context, model.MCPAccessToken) error {
	panic("unexpected call")
}

func (s fakeAuthStore) ListMCPAccessTokens(context.Context, string) ([]model.MCPAccessToken, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) MCPAccessTokenByHash(context.Context, string) (model.MCPAccessToken, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) MCPAccessTokenForUser(context.Context, string, string) (model.MCPAccessToken, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) DeleteMCPAccessToken(context.Context, string, string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) UserRolesByUserIds(context.Context, []string) (map[string][]model.Role, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) UserRoleDetails(context.Context, string) ([]model.Role, error) {
	panic("unexpected call")
}

func (s fakeAuthStore) SetUserRoles(context.Context, string, []string) error {
	panic("unexpected call")
}

func (s fakeAuthStore) CountEnabledUsersWithPermission(context.Context, string) (int64, error) {
	panic("unexpected call")
}

func TestCurrentUserReturnsServiceUnavailableForUserLoadError(t *testing.T) {
	token := signedToken(t)
	authenticator := testAuthenticator(fakeAuthStore{err: errors.New("database is locked")})

	recorder := httptest.NewRecorder()
	authenticator.CurrentUser(testContext(recorder, authedRequest(token)))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCurrentUserReturnsUnauthorizedForMissingUser(t *testing.T) {
	token := signedToken(t)
	authenticator := testAuthenticator(fakeAuthStore{err: repository.ErrNotFound})

	recorder := httptest.NewRecorder()
	authenticator.CurrentUser(testContext(recorder, authedRequest(token)))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCurrentUserReturnsUnauthorizedForDisabledUser(t *testing.T) {
	token := signedToken(t)
	authenticator := testAuthenticator(fakeAuthStore{user: model.User{Id: "user-1", Status: "disabled"}})

	recorder := httptest.NewRecorder()
	authenticator.CurrentUser(testContext(recorder, authedRequest(token)))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCurrentUserReturnsUnauthorizedForInvalidToken(t *testing.T) {
	authenticator := testAuthenticator(fakeAuthStore{user: model.User{Id: "user-1", Status: "enabled"}})

	recorder := httptest.NewRecorder()
	authenticator.CurrentUser(testContext(recorder, authedRequest("invalid-token")))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestAuthorizationBearerParsingAndQueryDeduplication(t *testing.T) {
	token := signedToken(t)

	for _, badHeader := range []string{"", token, "Basic " + token, "Bearer ", "Bearer a b"} {
		authenticator := testAuthenticator(fakeAuthStore{user: model.User{Id: "user-1", Status: "enabled"}})
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if badHeader != "" {
			req.Header.Set("Authorization", badHeader)
		}
		if _, ok := authenticator.CurrentUser(testContext(recorder, req)); ok || recorder.Code != http.StatusUnauthorized {
			t.Fatalf("header %q: ok=%v status=%d, want 401", badHeader, ok, recorder.Code)
		}
	}

	// Lowercase "bearer" is accepted and CurrentUser skips UserRoles/UserPermissions queries.
	var roleCalls, permCalls int
	authenticator := testAuthenticator(fakeAuthStore{
		user:            model.User{Id: "user-1", Status: "enabled"},
		roles:           []string{"admin"},
		permissions:     []string{"user:read"},
		roleCalls:       &roleCalls,
		permissionCalls: &permCalls,
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "bearer "+token)
	recorder := httptest.NewRecorder()
	if user, ok := authenticator.CurrentUser(testContext(recorder, req)); !ok || user.Id != "user-1" {
		t.Fatalf("lowercase bearer failed: user=%+v ok=%v status=%d", user, ok, recorder.Code)
	}
	if roleCalls != 0 || permCalls != 0 {
		t.Fatalf("CurrentUser made redundant role/permission queries: roles=%d perms=%d", roleCalls, permCalls)
	}

	// RequirePermission performs a single Authenticate (1 permission lookup, not 2).
	recorder = httptest.NewRecorder()
	if current, ok := authenticator.RequirePermission(testContext(recorder, authedRequest(token)), "user:read"); !ok || current.User.Id != "user-1" {
		t.Fatalf("RequirePermission allowed failed: ok=%v status=%d", ok, recorder.Code)
	}
	if roleCalls != 1 || permCalls != 1 {
		t.Fatalf("RequirePermission expected 1 role + 1 perm call, got roles=%d perms=%d", roleCalls, permCalls)
	}

	// Missing permission returns 403.
	recorder = httptest.NewRecorder()
	if _, ok := authenticator.RequirePermission(testContext(recorder, authedRequest(token)), "user:write"); ok || recorder.Code != http.StatusForbidden {
		t.Fatalf("RequirePermission denied: ok=%v status=%d, want 403", ok, recorder.Code)
	}

	// AuthenticatedUser returns roles & permissions in a single Authenticate pass.
	recorder = httptest.NewRecorder()
	if authed, ok := authenticator.AuthenticatedUser(testContext(recorder, authedRequest(token))); !ok || len(authed.Roles) != 1 || len(authed.Permissions) != 1 {
		t.Fatalf("AuthenticatedUser = %+v, ok=%v", authed, ok)
	}
}

func testAuthenticator(store fakeAuthStore) Authenticator {
	return New(slog.Default(), authsvc.New(store, store, jwt.NewTokenService(testSecret), slog.Default(), testSecret))
}

func testContext(recorder *httptest.ResponseRecorder, request *http.Request) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	return c
}

func signedToken(t *testing.T) string {
	t.Helper()
	token, err := jwt.NewTokenService(testSecret).Sign("user-1", "admin")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func authedRequest(token string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}
