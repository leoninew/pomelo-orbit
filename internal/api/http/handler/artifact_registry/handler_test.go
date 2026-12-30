package artifactregistryhandler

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

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	artifactregistrysvc "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/usecase"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestArtifactRegistryHandlersHTTPContract(t *testing.T) {
	router, store, token := newTestArtifactRegistryRouter(t)

	t.Run("unauthenticated rejected with 401", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodGet, "/api/artifact-registry?project_id=proj-1", "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("GET /api/artifact-registry trims project_id, clamps pagination, and returns 200", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodGet, "/api/artifact-registry?project_id=%20%20", token, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("blank project_id status = %d, want 400", rec.Code)
		}

		rec = performRegistryRequest(router, http.MethodGet, "/api/artifact-registry?project_id=%20proj-1%20&page=1&per_page=10", token, "")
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
		rec = performRegistryRequest(router, http.MethodGet, "/api/artifact-registry?project_id=proj-1&page="+hugePage, token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("huge page status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if pageNum, _ := payload["page"].(float64); pageNum < 0 {
			t.Fatalf("page wrapped negative: %v", pageNum)
		}
	})

	t.Run("POST /api/artifact-registry handles 400, 409, and 201", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodPost, "/api/artifact-registry?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}

		rec = performRegistryRequest(router, http.MethodPost, "/api/artifact-registry?project_id=proj-1", token, `{"name":"BadHost","host":"999.999.999.999","push_credential_id":"cred-1"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid IPv4 host status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}

		store.createErr = repository.ErrDuplicate
		rec = performRegistryRequest(router, http.MethodPost, "/api/artifact-registry?project_id=proj-1", token, `{"name":"Harbor","host":"harbor.example.test","push_credential_id":"cred-1"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate status = %d, want 409", rec.Code)
		}
		store.createErr = nil

		rec = performRegistryRequest(router, http.MethodPost, "/api/artifact-registry?project_id=%20proj-1%20", token, `{"name":"NewReg","host":"LOCALHOST:5000","namespace":"team","push_credential_id":"cred-1","pull_credential_id":"cred-1"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status = %d, want 201, body = %s", rec.Code, rec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created["host"] != "localhost:5000" || created["push_credential_name"] != "Registry Cred" || created["pull_credential_name"] != "Registry Cred" {
			t.Fatalf("unexpected created payload: %s", rec.Body.String())
		}
	})

	t.Run("GET /api/artifact-registry/:registry_id trims params and handles 200/404", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodGet, "/api/artifact-registry/%20reg-1%20?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get status = %d, body = %s", rec.Code, rec.Body.String())
		}
		rec = performRegistryRequest(router, http.MethodGet, "/api/artifact-registry/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("get missing status = %d, want 404", rec.Code)
		}
	})

	t.Run("GET /api/artifact-registry/:registry_id/artifact returns shared registry artifacts", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodGet, "/api/artifact-registry/reg-1/artifact?project_id=proj-1&page=1&per_page=10", token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list artifacts status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if items, ok := payload["items"].([]any); !ok || len(items) != 1 {
			t.Fatalf("unexpected artifacts payload: %s", rec.Body.String())
		}
		rec = performRegistryRequest(router, http.MethodGet, "/api/artifact-registry/missing/artifact?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing registry artifacts status = %d, want 404", rec.Code)
		}
	})

	t.Run("PUT /api/artifact-registry/:registry_id handles 400, 404, and 200", func(t *testing.T) {
		rec := performRegistryRequest(router, http.MethodPut, "/api/artifact-registry/reg-1?project_id=proj-1", token, "{bad")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", rec.Code)
		}
		rec = performRegistryRequest(router, http.MethodPut, "/api/artifact-registry/missing?project_id=proj-1", token, `{"name":"Nope"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("update missing status = %d, want 404", rec.Code)
		}
		rec = performRegistryRequest(router, http.MethodPut, "/api/artifact-registry/%20reg-1%20?project_id=%20proj-1%20", token, `{"name":"Renamed","host":"registry.example.test:5000"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("DELETE /api/artifact-registry/:registry_id handles 409, 404, and 204", func(t *testing.T) {
		store.deleteErr = repository.ErrReferenced
		rec := performRegistryRequest(router, http.MethodDelete, "/api/artifact-registry/reg-1?project_id=proj-1", token, "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("delete referenced status = %d, want 409", rec.Code)
		}
		store.deleteErr = nil

		rec = performRegistryRequest(router, http.MethodDelete, "/api/artifact-registry/missing?project_id=proj-1", token, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("delete missing status = %d, want 404", rec.Code)
		}
		rec = performRegistryRequest(router, http.MethodDelete, "/api/artifact-registry/%20reg-1%20?project_id=%20proj-1%20", token, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204", rec.Code)
		}
	})
}

func performRegistryRequest(router *gin.Engine, method, target, token, body string) *httptest.ResponseRecorder {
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

func newTestArtifactRegistryRouter(t *testing.T) (*gin.Engine, *handlerRegistryStore, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	credId := "cred-1"
	store := &handlerRegistryStore{
		items: map[string]model.ArtifactRegistry{
			"reg-1": {Id: "reg-1", Name: "Harbor", Host: "harbor.example.test", Namespace: "team", PushCredentialId: &credId, PushCredentialName: "Registry Cred", PullCredentialId: &credId, PullCredentialName: "Registry Cred"},
		},
		validCreds: map[string]string{"cred-1": "Registry Cred"},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := jwt.NewTokenService("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	token, err := tokens.Sign("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	auth := security.New(logger, authsvc.New(handlerAuthStore{}, nil, tokens, logger, ""))
	svc := artifactregistrysvc.New(handlerProjectReader{}, store).WithArtifacts(store)
	h := New(svc, auth)

	router := gin.New()
	router.GET("/api/artifact-registry", h.List)
	router.POST("/api/artifact-registry", h.Create)
	router.GET("/api/artifact-registry/:registry_id", h.Get)
	router.PUT("/api/artifact-registry/:registry_id", h.Update)
	router.DELETE("/api/artifact-registry/:registry_id", h.Delete)
	router.GET("/api/artifact-registry/:registry_id/artifact", h.ListArtifacts)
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

type handlerRegistryStore struct {
	repository.ArtifactRegistryStore
	repository.RegistryArtifactStore
	items      map[string]model.ArtifactRegistry
	validCreds map[string]string
	createErr  error
	deleteErr  error
}

func (s *handlerRegistryStore) ListSharedRegistryArtifacts(_ context.Context, filter repository.SharedRegistryArtifactFilter, page, perPage int) (repository.Page[model.RegistryArtifact], error) {
	regId := filter.ArtifactRegistryId
	return repository.Page[model.RegistryArtifact]{
		Items:   []model.RegistryArtifact{{Id: "art-1", ProjectId: "proj-other", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: &regId, ImageName: "api", Tag: "v1"}},
		Total:   1,
		Page:    page,
		PerPage: perPage,
	}, nil
}

func (s *handlerRegistryStore) ListArtifactRegistries(_ context.Context, page, perPage int, _ string) (repository.Page[model.ArtifactRegistry], error) {
	items := make([]model.ArtifactRegistry, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, item)
	}
	if page > 1 {
		items = []model.ArtifactRegistry{}
	}
	return repository.Page[model.ArtifactRegistry]{Items: items, Total: len(s.items), Page: page, PerPage: perPage}, nil
}

func (s *handlerRegistryStore) ArtifactRegistry(_ context.Context, id string) (model.ArtifactRegistry, error) {
	if item, ok := s.items[id]; ok {
		if item.PushCredentialId != nil {
			item.PushCredentialName = s.validCreds[*item.PushCredentialId]
		}
		if item.PullCredentialId != nil {
			item.PullCredentialName = s.validCreds[*item.PullCredentialId]
		}
		return item, nil
	}
	return model.ArtifactRegistry{}, repository.ErrNotFound
}

func (s *handlerRegistryStore) ArtifactRegistryCredentialExists(_ context.Context, id string) (bool, error) {
	_, ok := s.validCreds[id]
	return ok, nil
}

func (s *handlerRegistryStore) CreateArtifactRegistry(_ context.Context, item model.ArtifactRegistry) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.items[item.Id] = item
	return nil
}

func (s *handlerRegistryStore) UpdateArtifactRegistry(_ context.Context, item model.ArtifactRegistry) error {
	if _, ok := s.items[item.Id]; !ok {
		return repository.ErrNotFound
	}
	s.items[item.Id] = item
	return nil
}

func (s *handlerRegistryStore) DeleteArtifactRegistry(_ context.Context, id string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.items[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.items, id)
	return nil
}
