package repositorysvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestListRepositoriesChecksAuthAndReturnsPage(t *testing.T) {
	repoStore := &fakeRepositoryStore{
		page: repository.Page[model.Repository]{
			Items:   []model.Repository{{Id: "repo-1", Name: "Demo", Code: "demo"}},
			Total:   1,
			Page:    1,
			PerPage: 20,
		},
	}
	service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)

	if _, err := service.ListRepositories(context.Background(), "user-1", "", 1, 20, ""); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("missing project_id err = %v, want validation", err)
	}

	page, err := service.ListRepositories(context.Background(), "user-1", "project-1", 1, 20, "demo")
	if err != nil {
		t.Fatalf("list repositories: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "repo-1" {
		t.Fatalf("unexpected page: %+v", page)
	}

	nonMemberService := New(fakeProjectReader{member: false}, fakeCredentialStore{}, repoStore, nil, nil)
	if _, err := nonMemberService.ListRepositories(context.Background(), "user-2", "project-1", 1, 20, ""); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member err = %v, want forbidden", err)
	}
}

func TestCreateRepositorySetsTimestampsAndPersistsWhitelistedVariables(t *testing.T) {
	credId := "cred-1"
	credName := "Gitea Token"
	repoStore := &fakeRepositoryStore{}
	service := New(
		fakeProjectReader{member: true},
		fakeCredentialStore{names: map[string]string{credId: credName}},
		repoStore,
		nil,
		nil,
	)

	before := time.Now().UTC()
	detail, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
		ProjectId:       "project-1",
		Name:            "Orbit Web",
		Code:            "orbit-web",
		RepositoryUrl:   "https://example.test/orbit/web.git",
		GitCredentialId: &credId,
		VariableOverrides: []map[string]any{
			{
				"name":        "deploy_env",
				"description": "Target env",
				"default":     "staging",
				"value":       "prod",
				"secret":      true,
				"unknown_key": "must-be-dropped",
				"stage_id":    "stage-1",
			},
		},
	})
	if err != nil {
		t.Fatalf("create repository: %v", err)
	}
	after := time.Now().UTC()

	if detail.Repository.CreatedAt.IsZero() || detail.Repository.UpdatedAt.IsZero() {
		t.Fatalf("expected non-zero timestamps, got created=%v updated=%v", detail.Repository.CreatedAt, detail.Repository.UpdatedAt)
	}
	if detail.Repository.CreatedAt.Before(before) || detail.Repository.CreatedAt.After(after) {
		t.Fatalf("created_at %v outside [%v, %v]", detail.Repository.CreatedAt, before, after)
	}
	if !detail.Repository.CreatedAt.Equal(repoStore.created.CreatedAt) || !detail.Repository.UpdatedAt.Equal(repoStore.created.UpdatedAt) {
		t.Fatalf("returned timestamps do not match persisted timestamps")
	}
	if detail.Repository.DefaultBranch != "master" {
		t.Fatalf("default_branch = %q, want master", detail.Repository.DefaultBranch)
	}
	if detail.GitCredentialName == nil || *detail.GitCredentialName != credName {
		t.Fatalf("git_credential_name = %v, want %q", detail.GitCredentialName, credName)
	}

	var stored []map[string]any
	if err := json.Unmarshal([]byte(repoStore.created.VariableOverrides), &stored); err != nil {
		t.Fatalf("unmarshal stored variables: %v", err)
	}
	if len(stored) != 1 {
		t.Fatalf("stored variables len = %d, want 1", len(stored))
	}
	if _, exists := stored[0]["unknown_key"]; exists {
		t.Fatalf("unknown key must be stripped: %#v", stored[0])
	}
	if _, exists := stored[0]["stage_id"]; exists {
		t.Fatalf("stage_id must be stripped: %#v", stored[0])
	}
	if stored[0]["source"] != "repository_custom" || stored[0]["editable"] != true || stored[0]["secret"] != true {
		t.Fatalf("unexpected sanitized variable: %#v", stored[0])
	}
}

func TestCreateRepositoryConflictAndMissingCredential(t *testing.T) {
	t.Run("duplicate code precheck", func(t *testing.T) {
		repoStore := &fakeRepositoryStore{existingByCode: map[string]model.Repository{"dup": {Id: "repo-1", Code: "dup"}}}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:     "project-1",
			Name:          "Dup",
			Code:          "dup",
			RepositoryUrl: "https://example.test/dup.git",
		})
		if !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("err = %v, want conflict", err)
		}
	})

	t.Run("duplicate code race from db", func(t *testing.T) {
		repoStore := &fakeRepositoryStore{createErr: repository.ErrDuplicate}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:     "project-1",
			Name:          "Dup",
			Code:          "dup",
			RepositoryUrl: "https://example.test/dup.git",
		})
		if !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("err = %v, want conflict", err)
		}
	})

	t.Run("missing credential", func(t *testing.T) {
		credId := "missing-cred"
		repoStore := &fakeRepositoryStore{}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:       "project-1",
			Name:            "Demo",
			Code:            "demo",
			RepositoryUrl:   "https://example.test/demo.git",
			GitCredentialId: &credId,
		})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("err = %v, want validation", err)
		}
	})
}

func TestCreateAndUpdateRepositoryRemoteGitValidation(t *testing.T) {
	validUrls := []string{
		"https://example.com/org/repo.git",
		"http://localhost:3000/org/repo.git",
		"ssh://git@example.com:2222/org/repo.git",
		"git://example.com/org/repo.git",
		"git@github.com:org/repo.git",
	}
	for _, validUrl := range validUrls {
		repoStore := &fakeRepositoryStore{}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		if _, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:     "project-1",
			Name:          "Valid",
			Code:          "valid-repo",
			RepositoryUrl: validUrl,
			DefaultBranch: "release/v1.0",
		}); err != nil {
			t.Fatalf("valid url %q failed: %v", validUrl, err)
		}
	}

	invalidUrls := []string{
		"",
		"file:///etc/passwd",
		"--upload-pack=evil",
		"https://example.com/repo with space.git",
		"https://example.com/repo\nline.git",
		"https:///nohost",
		"not-a-git-url",
	}
	for _, invalidUrl := range invalidUrls {
		repoStore := &fakeRepositoryStore{}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		if _, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:     "project-1",
			Name:          "Invalid",
			Code:          "invalid-repo",
			RepositoryUrl: invalidUrl,
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid url %q err = %v, want validation", invalidUrl, err)
		}
	}

	for _, badBranch := range []string{"-u", "--orphan", "main branch", "main\nother"} {
		repoStore := &fakeRepositoryStore{}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)
		if _, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:     "project-1",
			Name:          "BadBranch",
			Code:          "bad-branch",
			RepositoryUrl: "https://example.com/org/repo.git",
			DefaultBranch: badBranch,
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid branch %q err = %v, want validation", badBranch, err)
		}
	}
}

func TestRepositoryLocalDirectoryValidationOnCreateAndUpdate(t *testing.T) {
	t.Run("disabled local source", func(t *testing.T) {
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, &fakeRepositoryStore{}, nil, nil)
		_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:      "project-1",
			Name:           "Local",
			Code:           "local-repo",
			RepositoryType: model.RepositoryTypeLocalDirectory,
			RepositoryUrl:  "/srv/repo",
		})
		if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "disabled") {
			t.Fatalf("err = %v, want disabled validation", err)
		}
	})

	t.Run("local source rejects git credential", func(t *testing.T) {
		credId := "cred-1"
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, &fakeRepositoryStore{}, fakeLocalSource{normalized: "/srv/repo"}, nil)
		_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:       "project-1",
			Name:            "Local",
			Code:            "local-repo",
			RepositoryType:  model.RepositoryTypeLocalDirectory,
			RepositoryUrl:   "/srv/repo",
			GitCredentialId: &credId,
		})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("err = %v, want validation", err)
		}
	})

	t.Run("local source normalizes path and propagates errors", func(t *testing.T) {
		repoStore := &fakeRepositoryStore{}
		service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, fakeLocalSource{normalized: "/normalized/repo"}, nil)
		detail, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:      "project-1",
			Name:           "Local",
			Code:           "local-repo",
			RepositoryType: model.RepositoryTypeLocalDirectory,
			RepositoryUrl:  "/raw/repo",
		})
		if err != nil {
			t.Fatalf("create local repo: %v", err)
		}
		if detail.Repository.RepositoryUrl != "/normalized/repo" {
			t.Fatalf("repository_url = %q, want /normalized/repo", detail.Repository.RepositoryUrl)
		}

		badService := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, fakeLocalSource{err: errors.New("must be an absolute path")}, nil)
		if _, err := badService.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
			ProjectId:      "project-1",
			Name:           "Local",
			Code:           "local-repo",
			RepositoryType: model.RepositoryTypeLocalDirectory,
			RepositoryUrl:  "relative/path",
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("err = %v, want validation", err)
		}
	})
}

func TestRepositoryVariableValidationRejectsInvalidDeclarations(t *testing.T) {
	cases := []struct {
		name      string
		variables []map[string]any
		wantText  string
	}{
		{name: "empty name", variables: []map[string]any{{"name": "   "}}, wantText: "required"},
		{name: "invalid identifier", variables: []map[string]any{{"name": "1bad-name"}}, wantText: "Invalid repository variable name"},
		{name: "builtin override", variables: []map[string]any{{"name": "repository_ref"}}, wantText: "system context"},
		{name: "duplicate name", variables: []map[string]any{{"name": "app_env"}, {"name": "app_env"}}, wantText: "Duplicate repository variable"},
		{name: "non-string description", variables: []map[string]any{{"name": "app_env", "description": 123}}, wantText: "description must be a string"},
		{name: "non-bool secret", variables: []map[string]any{{"name": "app_env", "secret": "yes"}}, wantText: "secret must be a boolean"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, &fakeRepositoryStore{}, nil, nil)
			_, err := service.CreateRepository(context.Background(), "user-1", repositorydto.RepositoryCreateInput{
				ProjectId:         "project-1",
				Name:              "Demo",
				Code:              "demo",
				RepositoryUrl:     "https://example.test/demo.git",
				VariableOverrides: tc.variables,
			})
			if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("err = %v, want validation containing %q", err, tc.wantText)
			}
		})
	}
}

func TestUpdateAndGetRepositoryBehavior(t *testing.T) {
	initialTime := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	repoStore := &fakeRepositoryStore{
		item: model.Repository{
			Id:                "repo-1",
			Name:              "Old",
			Code:              "old",
			RepositoryType:    model.RepositoryTypeRemoteGit,
			RepositoryUrl:     "https://example.test/old.git",
			VariableOverrides: "[]",
			DefaultBranch:     "main",
			CreatedAt:         initialTime,
			UpdatedAt:         initialTime,
		},
	}
	service := New(fakeProjectReader{member: true}, fakeCredentialStore{}, repoStore, nil, nil)

	loaded, err := service.RepositoryForUser(context.Background(), "user-1", "project-1", "repo-1")
	if err != nil || loaded.Repository.Id != "repo-1" {
		t.Fatalf("get repository = %+v, %v", loaded, err)
	}

	newName := "Updated"
	newBranch := "develop"
	updated, err := service.UpdateRepository(context.Background(), "user-1", "project-1", "repo-1", repositorydto.RepositoryUpdateInput{
		Name:          &newName,
		DefaultBranch: &newBranch,
	})
	if err != nil {
		t.Fatalf("update repository: %v", err)
	}
	if updated.Repository.Name != "Updated" || updated.Repository.DefaultBranch != "develop" {
		t.Fatalf("unexpected updated repository: %+v", updated.Repository)
	}
	if !updated.Repository.UpdatedAt.After(initialTime) {
		t.Fatalf("updated_at %v should be after %v", updated.Repository.UpdatedAt, initialTime)
	}
	if !updated.Repository.UpdatedAt.Equal(repoStore.updated.UpdatedAt) {
		t.Fatalf("returned updated_at does not match persisted updated_at")
	}

	repoStore.updateErr = repository.ErrNotFound
	if _, err := service.UpdateRepository(context.Background(), "user-1", "project-1", "repo-1", repositorydto.RepositoryUpdateInput{Name: &newName}); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("update missing err = %v, want not found", err)
	}
}

func TestDeleteRepositoryRejectsBoundPipelinesWithValidation(t *testing.T) {
	projectId := "project-1"
	repositoryStore := &fakeRepositoryStore{
		item:  model.Repository{Id: "repository-1"},
		bound: true,
	}
	service := New(fakeProjectReader{member: true}, nil, repositoryStore, nil, nil)

	err := service.DeleteRepository(context.Background(), "user-1", projectId, "repository-1")
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("error = %v, want validation", err)
	}
	if !strings.Contains(err.Error(), "bound to pipelines") {
		t.Fatalf("error = %q, want pipeline binding guidance", err)
	}
	if repositoryStore.deleted {
		t.Fatal("repository must remain while pipelines are bound")
	}
	if !repositoryStore.boundChecked {
		t.Fatal("repository pipeline bindings must be checked before deletion")
	}
}

func TestDeleteRepositoryAllowsDeletionAndMapsErrors(t *testing.T) {
	projectId := "project-1"
	repositoryStore := &fakeRepositoryStore{
		item: model.Repository{Id: "repository-1"},
	}
	service := New(fakeProjectReader{member: true}, nil, repositoryStore, nil, nil)

	if err := service.DeleteRepository(context.Background(), "user-1", projectId, "repository-1"); err != nil {
		t.Fatalf("delete repository: %v", err)
	}
	if !repositoryStore.boundChecked {
		t.Fatal("repository pipeline bindings must be checked before deletion")
	}
	if !repositoryStore.deleted {
		t.Fatal("repository should be deleted when no pipeline is bound")
	}

	repositoryStore.deleteErr = repository.ErrReferenced
	if err := service.DeleteRepository(context.Background(), "user-1", projectId, "repository-1"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("delete referenced err = %v, want conflict", err)
	}

	repositoryStore.deleteErr = repository.ErrNotFound
	if err := service.DeleteRepository(context.Background(), "user-1", projectId, "repository-1"); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("delete missing err = %v, want not found", err)
	}
}

type fakeProjectReader struct {
	repository.ProjectReader
	member bool
}

func (fakeProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}

func (f fakeProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return f.member, nil
}

type fakeCredentialStore struct {
	repository.CredentialStore
	names map[string]string
}

func (f fakeCredentialStore) GitCredentialName(_ context.Context, id string) (*string, error) {
	if name, ok := f.names[id]; ok {
		return &name, nil
	}
	return nil, nil
}

type fakeLocalSource struct {
	normalized string
	err        error
}

func (f fakeLocalSource) Validate(context.Context, string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.normalized, nil
}

func (f fakeLocalSource) DockerHostPath(context.Context, string) (string, error) {
	return f.normalized, f.err
}

type fakeRepositoryStore struct {
	repository.RepositoryStore
	page           repository.Page[model.Repository]
	item           model.Repository
	existingByCode map[string]model.Repository
	created        model.Repository
	updated        model.Repository
	createErr      error
	updateErr      error
	deleteErr      error
	bound          bool
	boundChecked   bool
	deleted        bool
}

func (s *fakeRepositoryStore) ListRepositories(context.Context, int, int, string) (repository.Page[model.Repository], error) {
	return s.page, nil
}

func (s *fakeRepositoryStore) Repository(_ context.Context, id string) (model.Repository, error) {
	if s.item.Id == id {
		return s.item, nil
	}
	return model.Repository{}, repository.ErrNotFound
}

func (s *fakeRepositoryStore) RepositoryByCode(_ context.Context, code string) (model.Repository, error) {
	if existing, ok := s.existingByCode[code]; ok {
		return existing, nil
	}
	return model.Repository{}, repository.ErrNotFound
}

func (s *fakeRepositoryStore) CreateRepository(_ context.Context, item model.Repository) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.created = item
	return nil
}

func (s *fakeRepositoryStore) UpdateRepository(_ context.Context, item model.Repository) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	s.updated = item
	return nil
}

func (s *fakeRepositoryStore) RepositoryHasBoundPipelines(context.Context, string) (bool, error) {
	s.boundChecked = true
	return s.bound, nil
}

func (s *fakeRepositoryStore) DeleteRepository(context.Context, string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = true
	return nil
}
