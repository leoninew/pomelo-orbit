package credentialhandler

import (
	"bytes"
	"context"
	"encoding/json"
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
	credentialsvc "github.com/leoninew/pomelo-orbit/internal/application/credential/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	crypto "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestCredentialHandlersHTTPContract(t *testing.T) {
	router, store, token := newTestCredentialRouter(t)

	t.Run("unauthenticated rejected with 401", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodGet, "/api/repository-credential?project_id=proj-1", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("GET /api/repository-credential trims project_id and type, clamps pagination", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodGet, "/api/repository-credential?project_id=%20%20", token, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("blank project_id status = %d, want 400", rec.Code)
		}

		rec = performCredentialRequest(router, http.MethodGet, "/api/repository-credential?project_id=%20proj-1%20&type=%20git%20&page=1&per_page=10", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if store.lastListType != "git" {
			t.Fatalf("lastListType = %q, want git", store.lastListType)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if items, ok := payload["items"].([]any); !ok || len(items) != 1 {
			t.Fatalf("unexpected list payload: %s", rec.Body.String())
		}

		hugePage := strconv.Itoa(math.MaxInt32)
		rec = performCredentialRequest(router, http.MethodGet, "/api/repository-credential?project_id=proj-1&page="+hugePage, token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("huge page status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if pageNum, _ := payload["page"].(float64); pageNum < 0 || int(pageNum) != math.MaxInt32 {
			t.Fatalf("unexpected clamped page = %v", pageNum)
		}
	})

	t.Run("POST /api/repository-credential handles 400, 409, and 201", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodPost, "/api/repository-credential?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}

		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential?project_id=proj-1", token, `{"name":"Bad Gitee","type":"git","subtype":"gitee_token","data":"missing-colon"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid gitee token status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}

		store.createErr = repository.ErrDuplicate
		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential?project_id=proj-1", token, `{"name":"Race","type":"git","subtype":"github_token","data":"ghp_123"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate status = %d, want 409", rec.Code)
		}
		store.createErr = nil

		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential?project_id=%20proj-1%20", token, `{"name":"Gitee Token","type":"git","subtype":"gitee_token","data":"alice:tok123"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created["name"] != "Gitee Token" || created["subtype"] != "gitee_token" {
			t.Fatalf("unexpected created payload: %s", rec.Body.String())
		}
	})

	t.Run("POST /api/repository-credential/import handles 400, 403, and 201", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodPost, "/api/repository-credential/import?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential/import?project_id=proj-other", token, `{"version":"9.9","name":"X","type":"git","subtype":"github_token","data":"tok"}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("non-member import should fail auth before version validation: got %d, want 403", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential/import?project_id=proj-1", token, `{"version":"1.0","name":"Old","type":"git","subtype":"github_token","data":"tok"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unsupported version status = %d, want 400", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodPost, "/api/repository-credential/import?project_id=%20proj-1%20", token, `{"version":"2.0","name":"Imported","type":"registry","subtype":"","data":"user:pass"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("import status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET /api/repository-credential/:credential_id sets no-store, trims params, handles 200/404", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodGet, "/api/repository-credential/%20cred-1%20?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", cc)
		}
		var detail map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if detail["data"] != "ghp_initial" {
			t.Fatalf("unexpected detail payload: %s", rec.Body.String())
		}

		rec = performCredentialRequest(router, http.MethodGet, "/api/repository-credential/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing get status = %d, want 404", rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("Cache-Control on 404 = %q, want no-store", cc)
		}
	})

	t.Run("GET /api/repository-credential/:credential_id/export sets no-store and handles 200/404", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodGet, "/api/repository-credential/%20cred-1%20/export?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("export status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("export Cache-Control = %q, want no-store", cc)
		}
		var exported map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil {
			t.Fatal(err)
		}
		if exported["version"] != "2.0" || exported["data"] != "ghp_initial" {
			t.Fatalf("unexpected export payload: %s", rec.Body.String())
		}

		rec = performCredentialRequest(router, http.MethodGet, "/api/repository-credential/missing/export?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing export status = %d, want 404", rec.Code)
		}
	})

	t.Run("PUT /api/repository-credential/:credential_id handles 400, 404, and 200", func(t *testing.T) {
		rec := performCredentialRequest(router, http.MethodPut, "/api/repository-credential/cred-1?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodPut, "/api/repository-credential/missing?project_id=proj-1", token, `{"name":"Nope"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing update status = %d, want 404", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodPut, "/api/repository-credential/%20cred-1%20?project_id=%20proj-1%20", token, `{"name":"Renamed"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var updated map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
			t.Fatal(err)
		}
		if updated["name"] != "Renamed" {
			t.Fatalf("unexpected updated payload: %s", rec.Body.String())
		}
	})

	t.Run("DELETE /api/repository-credential/:credential_id handles 409, 404, and 204", func(t *testing.T) {
		store.deleteErr = repository.ErrReferenced
		rec := performCredentialRequest(router, http.MethodDelete, "/api/repository-credential/cred-1?project_id=proj-1", token, "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("referenced delete status = %d, want 409", rec.Code)
		}
		store.deleteErr = nil

		rec = performCredentialRequest(router, http.MethodDelete, "/api/repository-credential/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing delete status = %d, want 404", rec.Code)
		}
		rec = performCredentialRequest(router, http.MethodDelete, "/api/repository-credential/%20cred-1%20?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204", rec.Code)
		}
	})
}

func TestClampInt32(t *testing.T) {
	if got := transport.ClampInt32(-5); got != 0 {
		t.Fatalf("ClampInt32(-5) = %d, want 0", got)
	}
	if got := transport.ClampInt32(42); got != 42 {
		t.Fatalf("ClampInt32(42) = %d, want 42", got)
	}
	if got := transport.ClampInt32(math.MaxInt32); got != math.MaxInt32 {
		t.Fatalf("ClampInt32(MaxInt32) = %d, want MaxInt32", got)
	}
}

func performCredentialRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestCredentialRouter(t *testing.T) (*gin.Engine, *handlerCredentialStore, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	encrypted, err := crypto.EncryptString(testSecretKey, "ghp_initial")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	store := &handlerCredentialStore{
		items: map[string]model.Credential{
			"cred-1": {
				Id:            "cred-1",
				Name:          "GitHub Main",
				Type:          model.CredentialTypeGit,
				Subtype:       model.CredentialSubtypeGitHubToken,
				EncryptedData: encrypted,
				Revision:      1,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService(testSecretKey)
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokens, logger, ""))
	svc := credentialsvc.New(handlerProjectReader{}, store, testSecretKey)
	h := New(logger, svc, auth)

	router := gin.New()
	router.GET("/api/repository-credential", h.ListCredentials)
	router.POST("/api/repository-credential", h.CreateCredential)
	router.POST("/api/repository-credential/import", h.ImportCredential)
	router.GET("/api/repository-credential/:credential_id", h.GetCredential)
	router.PUT("/api/repository-credential/:credential_id", h.UpdateCredential)
	router.DELETE("/api/repository-credential/:credential_id", h.DeleteCredential)
	router.GET("/api/repository-credential/:credential_id/export", h.ExportCredential)
	return router, store, token
}

type handlerAuthStore struct{ repository.UserStore }

func (handlerAuthStore) UserById(_ context.Context, id string) (model.User, error) {
	if id == "user-1" {
		return model.User{Id: id, Username: id, Status: "enabled"}, nil
	}
	return model.User{}, repository.ErrNotFound
}
func (handlerAuthStore) UserRoles(context.Context, string) ([]string, error)       { return nil, nil }
func (handlerAuthStore) UserPermissions(context.Context, string) ([]string, error) { return nil, nil }

type handlerProjectReader struct{ repository.ProjectReader }

func (handlerProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	if id == "proj-1" || id == "proj-other" {
		return model.Project{Id: id}, nil
	}
	return model.Project{}, repository.ErrNotFound
}
func (handlerProjectReader) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	return projectId == "proj-1" && userId == "user-1", nil
}

type handlerCredentialStore struct {
	repository.CredentialStore
	items        map[string]model.Credential
	lastListType string
	createErr    error
	deleteErr    error
}

func (s *handlerCredentialStore) ListCredentials(_ context.Context, page, perPage int, _ string, credentialType string) (repository.Page[model.Credential], error) {
	s.lastListType = credentialType
	items := make([]model.Credential, 0, len(s.items))
	for _, item := range s.items {
		if credentialType == "" || item.Type == credentialType {
			items = append(items, item)
		}
	}
	if page > 1 {
		items = []model.Credential{}
	}
	return repository.Page[model.Credential]{Items: items, Total: len(s.items), Page: page, PerPage: perPage}, nil
}

func (s *handlerCredentialStore) Credential(_ context.Context, id string) (model.Credential, error) {
	if item, ok := s.items[id]; ok {
		return item, nil
	}
	return model.Credential{}, repository.ErrNotFound
}

func (s *handlerCredentialStore) CredentialByName(_ context.Context, name string) (model.Credential, error) {
	for _, item := range s.items {
		if item.Name == name {
			return item, nil
		}
	}
	return model.Credential{}, repository.ErrNotFound
}

func (s *handlerCredentialStore) CreateCredential(_ context.Context, item model.Credential) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.items[item.Id] = item
	return nil
}

func (s *handlerCredentialStore) UpdateCredential(_ context.Context, item model.Credential) error {
	if _, ok := s.items[item.Id]; !ok {
		return repository.ErrNotFound
	}
	s.items[item.Id] = item
	return nil
}

func (s *handlerCredentialStore) DeleteCredential(_ context.Context, id string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.items[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.items, id)
	return nil
}
