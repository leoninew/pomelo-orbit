package repositoryhandler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	repositorysvc "github.com/leoninew/pomelo-orbit/internal/application/repository/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestRepositoryListResponseIncludesGitCredentialName(t *testing.T) {
	credentialId := "cred-1"
	credentialName := "Gitea Token"
	resp := repositoryListResponse(model.Repository{
		Id:                "repo-1",
		Name:              "K12",
		Code:              "k12",
		RepositoryType:    model.RepositoryTypeRemoteGit,
		RepositoryUrl:     "https://example.test/k12.git",
		GitCredentialId:   &credentialId,
		GitCredentialName: &credentialName,
		DefaultBranch:     "develop",
	})
	if !resp.HasCredential || resp.GitCredentialId != credentialId {
		t.Fatalf("credential binding = (%v, %q), want (true, %q)", resp.HasCredential, resp.GitCredentialId, credentialId)
	}
	if resp.GitCredentialName == nil || *resp.GitCredentialName != credentialName {
		t.Fatalf("git_credential_name = %v, want %q", resp.GitCredentialName, credentialName)
	}
}

func TestRepositoryHandlersHTTPContract(t *testing.T) {
	router, store, token := newTestRepositoryRouter(t)

	t.Run("unauthenticated rejected with 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/repository?project_id=proj-1", nil)
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("list repositories 200 and missing project_id 400", func(t *testing.T) {
		rec := performRepoRequest(router, http.MethodGet, "/api/repository", token, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("missing project_id status = %d, want 400", rec.Code)
		}

		rec = performRepoRequest(router, http.MethodGet, "/api/repository?project_id=proj-1&page=1&per_page=10", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		items, ok := payload["items"].([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("unexpected list payload: %s", rec.Body.String())
		}
	})

	t.Run("create repository 201, 400 invalid json, 400 validation, 409 duplicate", func(t *testing.T) {
		rec := performRepoRequest(router, http.MethodPost, "/api/repository?project_id=proj-1", token, "{invalid")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}

		rec = performRepoRequest(router, http.MethodPost, "/api/repository?project_id=proj-1", token, `{"name":"Bad","code":"bad","repository_url":"file:///etc/passwd"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("file url status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}

		rec = performRepoRequest(router, http.MethodPost, "/api/repository?project_id=proj-1", token, `{"name":"Dup","code":"existing","repository_url":"https://example.test/dup.git"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate code status = %d, want 409, body = %s", rec.Code, rec.Body.String())
		}

		rec = performRepoRequest(router, http.MethodPost, "/api/repository?project_id=proj-1", token, `{"name":"Created","code":"created","repository_url":"https://example.test/created.git","default_branch":"main","variable_overrides":[{"name":"env_name","value":"prod"}]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created["created_at"] == "" || strings.HasPrefix(created["created_at"].(string), "0001-") {
			t.Fatalf("unexpected created_at: %v", created["created_at"])
		}
	})

	t.Run("get repository 200 and 404", func(t *testing.T) {
		rec := performRepoRequest(router, http.MethodGet, "/api/repository/repo-1?project_id=proj-1", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get status = %d, body = %s", rec.Code, rec.Body.String())
		}

		rec = performRepoRequest(router, http.MethodGet, "/api/repository/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("get missing status = %d, want 404", rec.Code)
		}
	})

	t.Run("update repository 200, 400 invalid json, 404 missing", func(t *testing.T) {
		rec := performRepoRequest(router, http.MethodPut, "/api/repository/repo-1?project_id=proj-1", token, "{invalid")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}

		rec = performRepoRequest(router, http.MethodPut, "/api/repository/missing?project_id=proj-1", token, `{"name":"Nope"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("update missing status = %d, want 404", rec.Code)
		}

		rec = performRepoRequest(router, http.MethodPut, "/api/repository/repo-1?project_id=proj-1", token, `{"name":"Renamed","default_branch":"develop","variable_overrides":{"items":[{"name":"region","value":"cn"}]}}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete repository 400 bound, 404 missing, 204 success", func(t *testing.T) {
		store.bound["repo-1"] = true
		rec := performRepoRequest(router, http.MethodDelete, "/api/repository/repo-1?project_id=proj-1", token, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("delete bound status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}

		store.bound["repo-1"] = false
		rec = performRepoRequest(router, http.MethodDelete, "/api/repository/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("delete missing status = %d, want 404", rec.Code)
		}

		rec = performRepoRequest(router, http.MethodDelete, "/api/repository/repo-1?project_id=proj-1", token, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204", rec.Code)
		}
	})
}

func performRepoRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestRepositoryRouter(t *testing.T) (*gin.Engine, *handlerRepositoryStore, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	store := &handlerRepositoryStore{
		items: map[string]model.Repository{
			"repo-1": {
				Id:                "repo-1",
				Name:              "Existing",
				Code:              "existing",
				RepositoryType:    model.RepositoryTypeRemoteGit,
				RepositoryUrl:     "https://example.test/existing.git",
				VariableOverrides: "[]",
				DefaultBranch:     "main",
				CreatedAt:         now,
				UpdatedAt:         now,
			},
		},
		bound: map[string]bool{},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokens, logger, ""))
	svc := repositorysvc.New(handlerProjectReader{}, handlerCredentialStore{}, store, nil, logger)
	h := New(logger, svc, auth)

	router := gin.New()
	router.GET("/api/repository", h.ListRepositories)
	router.POST("/api/repository", h.CreateRepository)
	router.GET("/api/repository/:repository_id", h.GetRepository)
	router.PUT("/api/repository/:repository_id", h.UpdateRepository)
	router.DELETE("/api/repository/:repository_id", h.DeleteRepository)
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
	if id == "proj-1" {
		return model.Project{Id: id}, nil
	}
	return model.Project{}, repository.ErrNotFound
}
func (handlerProjectReader) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	return projectId == "proj-1" && userId == "user-1", nil
}

type handlerCredentialStore struct{ repository.CredentialStore }

func (handlerCredentialStore) GitCredentialName(context.Context, string) (*string, error) {
	return nil, nil
}

type handlerRepositoryStore struct {
	repository.RepositoryStore
	items map[string]model.Repository
	bound map[string]bool
}

func (s *handlerRepositoryStore) ListRepositories(_ context.Context, page, perPage int, _ string) (repository.Page[model.Repository], error) {
	items := make([]model.Repository, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, item)
	}
	return repository.Page[model.Repository]{Items: items, Total: len(items), Page: page, PerPage: perPage}, nil
}

func (s *handlerRepositoryStore) Repository(_ context.Context, id string) (model.Repository, error) {
	if item, ok := s.items[id]; ok {
		return item, nil
	}
	return model.Repository{}, repository.ErrNotFound
}

func (s *handlerRepositoryStore) RepositoryByCode(_ context.Context, code string) (model.Repository, error) {
	for _, item := range s.items {
		if item.Code == code {
			return item, nil
		}
	}
	return model.Repository{}, repository.ErrNotFound
}

func (s *handlerRepositoryStore) CreateRepository(_ context.Context, item model.Repository) error {
	s.items[item.Id] = item
	return nil
}

func (s *handlerRepositoryStore) UpdateRepository(_ context.Context, item model.Repository) error {
	if _, ok := s.items[item.Id]; !ok {
		return repository.ErrNotFound
	}
	s.items[item.Id] = item
	return nil
}

func (s *handlerRepositoryStore) RepositoryHasBoundPipelines(_ context.Context, id string) (bool, error) {
	return s.bound[id], nil
}

func (s *handlerRepositoryStore) DeleteRepository(_ context.Context, id string) error {
	if _, ok := s.items[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.items, id)
	return nil
}
