package vcsrepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func openRepositoryTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, "sqlite"); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestListRepositoriesUsesNamedSQLiteParameters(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `
		INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "cred-1", "Gitea Token", "git", "token", "ciphertext", 1); err != nil {
		t.Fatal(err)
	}
	credentialId := "cred-1"
	repo := NewRepository(database)
	for _, item := range []model.Repository{
		{Id: "repository-1", Name: "Repository One", Code: "repository-one", RepositoryUrl: "https://example.test/one.git", GitCredentialId: &credentialId, VariableOverrides: "[]", DefaultBranch: "main"},
		{Id: "repository-2", Name: "Repository Two", Code: "repository-two", RepositoryUrl: "https://example.test/two.git", VariableOverrides: "[]", DefaultBranch: "main"},
	} {
		if err := repo.CreateRepository(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	filtered, err := repo.ListRepositories(ctx, 1, 1, "One")
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Id != "repository-1" {
		t.Fatalf("unexpected filtered page: %+v", filtered)
	}
	if filtered.Items[0].GitCredentialName == nil || *filtered.Items[0].GitCredentialName != "Gitea Token" {
		t.Fatalf("list git_credential_name = %v, want %q", filtered.Items[0].GitCredentialName, "Gitea Token")
	}

	loaded, err := repo.Repository(ctx, "repository-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.GitCredentialName == nil || *loaded.GitCredentialName != "Gitea Token" {
		t.Fatalf("detail git_credential_name = %v, want %q", loaded.GitCredentialName, "Gitea Token")
	}

	all, err := repo.ListRepositories(ctx, 1, 100, "Repository")
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 2 || len(all.Items) != 2 {
		t.Fatalf("unexpected global page: %+v", all)
	}
	if all.Items[0].Id == "repository-2" && all.Items[0].GitCredentialName != nil {
		t.Fatalf("unbound repository git_credential_name = %v, want nil", all.Items[0].GitCredentialName)
	}
}

func TestListRepositoriesCaseInsensitiveSearchAndPaginationBounds(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)
	baseline, err := repo.ListRepositories(ctx, 1, 20, "")
	if err != nil {
		t.Fatalf("baseline list: %v", err)
	}
	if err := repo.CreateRepository(ctx, model.Repository{
		Id: "repository-1", Name: "Frontend Portal", Code: "frontend-portal",
		RepositoryUrl: "https://Example.Test/Org/Portal.git", VariableOverrides: "[]", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	wantTotal := baseline.Total + 1

	for _, query := range []string{"portal", "PORTAL", "PoRtAl", "EXAMPLE.TEST"} {
		page, err := repo.ListRepositories(ctx, 1, 20, query)
		if err != nil {
			t.Fatalf("search %q: %v", query, err)
		}
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "repository-1" {
			t.Fatalf("search %q = %+v, want 1 match", query, page)
		}
	}

	overflow, err := repo.ListRepositories(ctx, math.MaxInt32, 20, "")
	if err != nil {
		t.Fatalf("overflow page: %v", err)
	}
	if overflow.Total != wantTotal || len(overflow.Items) != 0 {
		t.Fatalf("overflow page = %+v, want total=%d empty items", overflow, wantTotal)
	}

	beyond, err := repo.ListRepositories(ctx, 5, 20, "")
	if err != nil {
		t.Fatalf("out-of-range page: %v", err)
	}
	if beyond.Total != wantTotal || len(beyond.Items) != 0 {
		t.Fatalf("out-of-range page = %+v, want total=%d empty items", beyond, wantTotal)
	}
}

func TestRepositoryCodeIsGloballyUniqueAndErrorTranslation(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	if _, err := database.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	if err := repo.CreateRepository(ctx, model.Repository{
		Id: "repository-1", Name: "First", Code: "shared-code",
		RepositoryUrl: "https://example.test/first.git", VariableOverrides: "[]", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	item, err := repo.RepositoryByCode(ctx, "shared-code")
	if err != nil || item.Id != "repository-1" {
		t.Fatalf("repository by code = %+v, %v", item, err)
	}

	err = repo.CreateRepository(ctx, model.Repository{
		Id: "repository-2", Name: "Duplicate Code", Code: "shared-code",
		RepositoryUrl: "https://example.test/duplicate.git", VariableOverrides: "[]", DefaultBranch: "main",
	})
	if !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate code err = %v, want repository.ErrDuplicate", err)
	}

	err = repo.CreateRepository(ctx, model.Repository{
		Id: "repository-1", Name: "Duplicate Id", Code: "other-code",
		RepositoryUrl: "https://example.test/other.git", VariableOverrides: "[]", DefaultBranch: "main",
	})
	if !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate id err = %v, want repository.ErrDuplicate", err)
	}

	missingCred := "missing-cred"
	err = repo.CreateRepository(ctx, model.Repository{
		Id: "repository-3", Name: "Bad Cred", Code: "bad-cred",
		RepositoryUrl: "https://example.test/bad.git", GitCredentialId: &missingCred, VariableOverrides: "[]", DefaultBranch: "main",
	})
	if !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("missing credential FK err = %v, want repository.ErrMissingReference", err)
	}
}

func TestUpdateAndDeleteRepositoryErrorTranslationAndTimestamps(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)
	createdAt := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	if err := repo.CreateRepository(ctx, model.Repository{
		Id: "repository-1", Name: "Initial", Code: "initial",
		RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://example.test/init.git",
		VariableOverrides: "[]", DefaultBranch: "main", CreatedAt: createdAt, UpdatedAt: createdAt,
	}); err != nil {
		t.Fatal(err)
	}

	updatedAt := createdAt.Add(5 * time.Minute)
	if err := repo.UpdateRepository(ctx, model.Repository{
		Id: "repository-1", Name: "Renamed", Code: "initial",
		RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://example.test/renamed.git",
		VariableOverrides: "[]", DefaultBranch: "develop", UpdatedAt: updatedAt,
	}); err != nil {
		t.Fatalf("update repository: %v", err)
	}
	loaded, err := repo.Repository(ctx, "repository-1")
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("updated_at = %v, want %v", loaded.UpdatedAt, updatedAt)
	}

	if err := repo.UpdateRepository(ctx, model.Repository{Id: "missing-id", Name: "Missing"}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("update missing err = %v, want repository.ErrNotFound", err)
	}
	if err := repo.DeleteRepository(ctx, "missing-id"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("delete missing err = %v, want repository.ErrNotFound", err)
	}
	if err := repo.DeleteRepository(ctx, "repository-1"); err != nil {
		t.Fatalf("delete existing repository: %v", err)
	}
}

func TestRepositoryHasBoundPipelinesAcrossProjects(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	for _, project := range []struct {
		id   string
		code string
	}{
		{id: "project-1", code: "project-one"},
		{id: "project-2", code: "project-two"},
	} {
		if _, err := database.ExecContext(ctx, "INSERT INTO project (id, name, code) VALUES (?, ?, ?)", project.id, project.code, project.code); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO pipeline (id, project_id, kind, repository_id, name)
		VALUES (?, ?, ?, ?, ?), (?, ?, ?, ?, ?)
	`, "pipeline-1", "project-1", "application", "repository-1", "Build one", "pipeline-2", "project-2", "application", "repository-1", "Build two"); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(database)
	bound, err := repo.RepositoryHasBoundPipelines(ctx, "repository-1")
	if err != nil {
		t.Fatalf("check bound pipelines: %v", err)
	}
	if !bound {
		t.Fatal("expected repository to have a bound pipeline")
	}

	bound, err = repo.RepositoryHasBoundPipelines(ctx, "repository-2")
	if err != nil {
		t.Fatalf("check unrelated repository: %v", err)
	}
	if bound {
		t.Fatal("unrelated repository must not be reported as bound")
	}

	if _, err := database.ExecContext(ctx, "DELETE FROM pipeline WHERE id = ?", "pipeline-1"); err != nil {
		t.Fatal(err)
	}
	bound, err = repo.RepositoryHasBoundPipelines(ctx, "repository-1")
	if err != nil {
		t.Fatalf("check other project: %v", err)
	}
	if !bound {
		t.Fatal("another project binding must still be counted")
	}
}

func TestRepositoriesByIdsHandlesEmptyDuplicatesPartialAndCredentials(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)
	if got, err := repo.RepositoriesByIds(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty RepositoriesByIds = (%+v, %v)", got, err)
	}

	if _, err := database.ExecContext(ctx, `
		INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "cred-batch", "Batch Git Token", "git", "token", "ciphertext", 1); err != nil {
		t.Fatal(err)
	}
	credId := "cred-batch"
	for _, item := range []model.Repository{
		{Id: "repo-a", Name: "Repo A", Code: "repo-a", RepositoryUrl: "https://example.test/a.git", GitCredentialId: &credId, VariableOverrides: "[]", DefaultBranch: "main"},
		{Id: "repo-b", Name: "Repo B", Code: "repo-b", RepositoryUrl: "https://example.test/b.git", VariableOverrides: "[]", DefaultBranch: "develop"},
	} {
		if err := repo.CreateRepository(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.RepositoriesByIds(ctx, []string{"repo-a", "repo-a", "missing-repo", "repo-b"})
	if err != nil {
		t.Fatalf("RepositoriesByIds: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("RepositoriesByIds len = %d, want 2: %+v", len(got), got)
	}
	if got["repo-a"].GitCredentialName == nil || *got["repo-a"].GitCredentialName != "Batch Git Token" {
		t.Fatalf("repo-a git credential name = %v, want Batch Git Token", got["repo-a"].GitCredentialName)
	}
	if got["repo-b"].GitCredentialName != nil || got["repo-b"].DefaultBranch != "develop" {
		t.Fatalf("repo-b = %+v", got["repo-b"])
	}
}
