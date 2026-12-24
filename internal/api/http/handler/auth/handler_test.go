package authhandler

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
	"golang.org/x/crypto/bcrypt"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testHandlerSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

type stubTurnstileVerifier struct {
	calls int
	err   error
}

func (v *stubTurnstileVerifier) Verify(context.Context, string, string) error {
	v.calls++
	return v.err
}

func TestAuthHandlersAllEndpointsContract(t *testing.T) {
	router, store, turnstileStub, adminToken, noPermToken := newTestAuthRouter(t, config.TurnstileConfig{Enabled: true, SiteKey: "site-key"}, true, &stubTurnstileVerifier{})

	t.Run("GET /api/auth/csrf-token sets no-store and returns token", func(t *testing.T) {
		rec := performAuthRequest(router, http.MethodGet, "/api/auth/csrf-token", "", "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("csrf status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var payload map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload["token"] == "" {
			t.Fatalf("csrf payload = %s", rec.Body.String())
		}
	})

	t.Run("GET /api/auth/turnstile-config returns config", func(t *testing.T) {
		rec := performAuthRequest(router, http.MethodGet, "/api/auth/turnstile-config", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("turnstile config status=%d body=%s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload["enabled"] != true || payload["site_key"] != "site-key" {
			t.Fatalf("turnstile config payload = %s", rec.Body.String())
		}
	})

	t.Run("GET /api/auth/mcp-http-config requires auth and returns only enabled and endpoint_path", func(t *testing.T) {
		rec := performAuthRequest(router, http.MethodGet, "/api/auth/mcp-http-config", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated mcp-http-config status=%d, want 401, body=%s", rec.Code, rec.Body.String())
		}

		rec = performAuthRequest(router, http.MethodGet, "/api/auth/mcp-http-config", adminToken, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("enabled mcp-http-config status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var enabledPayload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &enabledPayload); err != nil {
			t.Fatalf("decode enabled payload: %v", err)
		}
		if len(enabledPayload) != 2 || enabledPayload["enabled"] != true || enabledPayload["endpoint_path"] != "/api/mcp" {
			t.Fatalf("enabled mcp-http-config payload = %#v", enabledPayload)
		}

		disabledRouter, _, _, disabledToken, _ := newTestAuthRouter(t, config.TurnstileConfig{}, false, nil)
		rec = performAuthRequest(disabledRouter, http.MethodGet, "/api/auth/mcp-http-config", disabledToken, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("disabled mcp-http-config status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var disabledPayload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &disabledPayload); err != nil {
			t.Fatalf("decode disabled payload: %v", err)
		}
		if len(disabledPayload) != 2 || disabledPayload["enabled"] != false || disabledPayload["endpoint_path"] != "" {
			t.Fatalf("disabled mcp-http-config payload = %#v", disabledPayload)
		}
	})

	t.Run("POST /api/auth/login checks CSRF before Turnstile, sets no-store, and logs in", func(t *testing.T) {
		// Invalid CSRF must fail BEFORE calling external Turnstile!
		rec := performAuthRequest(router, http.MethodPost, "/api/auth/login", "", `{"email":"admin@example.test","password":"password123","csrf_token":"bad-csrf","turnstile_token":"ts-tok"}`)
		if rec.Code != http.StatusBadRequest || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("bad csrf status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		if turnstileStub.calls != 0 {
			t.Fatalf("Turnstile must not be called when CSRF is invalid, calls=%d", turnstileStub.calls)
		}

		// Valid CSRF + failing Turnstile returns 400.
		csrfRec := performAuthRequest(router, http.MethodGet, "/api/auth/csrf-token", "", "")
		var csrfPayload map[string]string
		_ = json.Unmarshal(csrfRec.Body.Bytes(), &csrfPayload)
		turnstileStub.err = errors.New("rejected")
		rec = performAuthRequest(router, http.MethodPost, "/api/auth/login", "", `{"email":"admin@example.test","password":"password123","csrf_token":"`+csrfPayload["token"]+`","turnstile_token":"ts-tok"}`)
		if rec.Code != http.StatusBadRequest || turnstileStub.calls != 1 {
			t.Fatalf("turnstile reject status=%d calls=%d body=%s", rec.Code, turnstileStub.calls, rec.Body.String())
		}
		turnstileStub.err = nil

		// Valid CSRF + valid Turnstile + valid credentials returns 200.
		rec = performAuthRequest(router, http.MethodPost, "/api/auth/login", "", `{"email":"admin@example.test","password":"password123","csrf_token":"`+csrfPayload["token"]+`","turnstile_token":"ts-tok"}`)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("login status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var loginResp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil || loginResp["access_token"] == "" {
			t.Fatalf("login body = %s", rec.Body.String())
		}
	})

	t.Run("POST /api/auth/login fails closed with 503 when Turnstile enabled but verifier nil", func(t *testing.T) {
		nilVerifierRouter, _, _, _, _ := newTestAuthRouter(t, config.TurnstileConfig{Enabled: true, SiteKey: "site-key"}, true, nil)
		csrfRec := performAuthRequest(nilVerifierRouter, http.MethodGet, "/api/auth/csrf-token", "", "")
		var csrfPayload map[string]string
		_ = json.Unmarshal(csrfRec.Body.Bytes(), &csrfPayload)
		rec := performAuthRequest(nilVerifierRouter, http.MethodPost, "/api/auth/login", "", `{"email":"admin@example.test","password":"password123","csrf_token":"`+csrfPayload["token"]+`","turnstile_token":"ts-tok"}`)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("nil turnstile verifier status=%d, want 503, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("POST /api/auth/logout returns 204 and 400 on bad JSON", func(t *testing.T) {
		if rec := performAuthRequest(router, http.MethodPost, "/api/auth/logout", "", "{bad"); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad logout json status=%d, want 400", rec.Code)
		}
		if rec := performAuthRequest(router, http.MethodPost, "/api/auth/logout", "", `{}`); rec.Code != http.StatusNoContent {
			t.Fatalf("logout status=%d, want 204", rec.Code)
		}
	})

	t.Run("GET /api/auth/me reuses single Authenticate call", func(t *testing.T) {
		store.roleCalls, store.permCalls = 0, 0
		rec := performAuthRequest(router, http.MethodGet, "/api/auth/me", adminToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("me status=%d body=%s", rec.Code, rec.Body.String())
		}
		if store.roleCalls != 1 || store.permCalls != 1 {
			t.Fatalf("GetMe expected 1 role + 1 perm call, got roles=%d perms=%d", store.roleCalls, store.permCalls)
		}
	})

	t.Run("PUT /api/auth/password handles 400 and 204", func(t *testing.T) {
		if rec := performAuthRequest(router, http.MethodPut, "/api/auth/password", adminToken, "{bad"); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad json status=%d, want 400", rec.Code)
		}
		if rec := performAuthRequest(router, http.MethodPut, "/api/auth/password", adminToken, `{"old_password":"password123","new_password":"      "}`); rec.Code != http.StatusBadRequest {
			t.Fatalf("whitespace password status=%d, want 400", rec.Code)
		}
		if rec := performAuthRequest(router, http.MethodPut, "/api/auth/password", adminToken, `{"old_password":"password123","new_password":"newpass123"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("change password status=%d, want 204, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET /api/auth/login-history enforces login:read and clamps pagination", func(t *testing.T) {
		if rec := performAuthRequest(router, http.MethodGet, "/api/auth/login-history", noPermToken, ""); rec.Code != http.StatusForbidden {
			t.Fatalf("missing login:read status=%d, want 403", rec.Code)
		}
		hugePage := strconv.Itoa(math.MaxInt32)
		rec := performAuthRequest(router, http.MethodGet, "/api/auth/login-history?page="+hugePage, adminToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("login history status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("MCP access token list, create, revoke", func(t *testing.T) {
		rec := performAuthRequest(router, http.MethodPost, "/api/auth/mcp-access-token", adminToken, `{"name":"Local CLI","expires_in_days":30}`)
		if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("create pat status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var created map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		tokenId, _ := created["id"].(string)

		rec = performAuthRequest(router, http.MethodGet, "/api/auth/mcp-access-token", adminToken, "")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("list pat status=%d cache=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}

		rec = performAuthRequest(router, http.MethodDelete, "/api/auth/mcp-access-token/%20"+tokenId+"%20", adminToken, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("revoke pat status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec = performAuthRequest(router, http.MethodDelete, "/api/auth/mcp-access-token/missing", adminToken, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("revoke missing pat status=%d, want 404", rec.Code)
		}
	})

	t.Run("clientIP skips empty X-Forwarded-For segments", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Request.Header.Set("X-Forwarded-For", " , 203.0.113.10 , 10.0.0.1")
		if got := clientIP(c); got != "203.0.113.10" {
			t.Fatalf("clientIP = %q, want 203.0.113.10", got)
		}
	})
}

func performAuthRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestAuthRouter(t *testing.T, tsCfg config.TurnstileConfig, mcpHTTPEnabled bool, verifier *stubTurnstileVerifier) (*gin.Engine, *authHandlerTestStore, *stubTurnstileVerifier, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	store := &authHandlerTestStore{
		users: map[string]model.User{
			"u-admin": {Id: "u-admin", Username: "admin", Email: "admin@example.test", Status: "enabled", PasswordHash: string(hash), AuthSource: "password", CreatedAt: now, UpdatedAt: now},
			"u-basic": {Id: "u-basic", Username: "basic", Email: "basic@example.test", Status: "enabled", PasswordHash: string(hash), AuthSource: "password", CreatedAt: now, UpdatedAt: now},
		},
		roles: map[string][]string{"u-admin": {"admin"}, "u-basic": {"viewer"}},
		perms: map[string][]string{"u-admin": {"login:read"}, "u-basic": {}},
		pats:  map[string]model.MCPAccessToken{},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService(testHandlerSecret)
	adminToken, err := tokens.Sign("u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	noPermToken, err := tokens.Sign("u-basic", "basic")
	if err != nil {
		t.Fatal(err)
	}
	svc := authsvc.New(store, store, tokens, logger, testHandlerSecret)
	auth := security.New(logger, svc)
	var tv TurnstileVerifier
	if verifier != nil {
		tv = verifier
	}
	h := New(logger, tsCfg, config.GoogleConfig{}, mcpHTTPEnabled, svc, authsvc.GoogleService{}, auth, tv)

	router := gin.New()
	router.GET("/api/auth/csrf-token", h.GetCSRFToken)
	router.GET("/api/auth/turnstile-config", h.GetTurnstileConfig)
	router.GET("/api/auth/mcp-http-config", h.GetMCPHTTPConfig)
	router.POST("/api/auth/login", h.Login)
	router.POST("/api/auth/logout", h.Logout)
	router.GET("/api/auth/me", h.GetMe)
	router.PUT("/api/auth/password", h.ChangePassword)
	router.GET("/api/auth/login-history", h.ListLoginHistory)
	router.GET("/api/auth/mcp-access-token", h.ListMCPAccessTokens)
	router.POST("/api/auth/mcp-access-token", h.CreateMCPAccessToken)
	router.DELETE("/api/auth/mcp-access-token/:token_id", h.RevokeMCPAccessToken)
	return router, store, verifier, adminToken, noPermToken
}

type authHandlerTestStore struct {
	repository.UserStore
	repository.AuthStore
	users     map[string]model.User
	roles     map[string][]string
	perms     map[string][]string
	pats      map[string]model.MCPAccessToken
	history   []model.LoginHistory
	roleCalls int
	permCalls int
}

func (s *authHandlerTestStore) UserById(_ context.Context, id string) (model.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return model.User{}, repository.ErrNotFound
}
func (s *authHandlerTestStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}
func (s *authHandlerTestStore) UserRoles(_ context.Context, userId string) ([]string, error) {
	s.roleCalls++
	return s.roles[userId], nil
}
func (s *authHandlerTestStore) UserPermissions(_ context.Context, userId string) ([]string, error) {
	s.permCalls++
	return s.perms[userId], nil
}
func (s *authHandlerTestStore) MarkUserLoggedIn(context.Context, string) error { return nil }
func (s *authHandlerTestStore) UpdateUser(_ context.Context, u model.User) error {
	s.users[u.Id] = u
	return nil
}
func (s *authHandlerTestStore) SaveLoginHistory(_ context.Context, h model.LoginHistory) error {
	s.history = append(s.history, h)
	return nil
}
func (s *authHandlerTestStore) ListLoginHistory(_ context.Context, page, perPage int, _ string) (repository.Page[model.LoginHistory], error) {
	return repository.Page[model.LoginHistory]{Items: s.history, Total: len(s.history), Page: page, PerPage: perPage}, nil
}
func (s *authHandlerTestStore) CreateMCPAccessToken(_ context.Context, token model.MCPAccessToken) error {
	s.pats[token.Id] = token
	return nil
}
func (s *authHandlerTestStore) ListMCPAccessTokens(_ context.Context, userId string) ([]model.MCPAccessToken, error) {
	out := make([]model.MCPAccessToken, 0)
	for _, p := range s.pats {
		if p.UserId == userId {
			out = append(out, p)
		}
	}
	return out, nil
}
func (s *authHandlerTestStore) DeleteMCPAccessToken(_ context.Context, userId, tokenId string) error {
	p, ok := s.pats[tokenId]
	if !ok || p.UserId != userId {
		return repository.ErrNotFound
	}
	delete(s.pats, tokenId)
	return nil
}
