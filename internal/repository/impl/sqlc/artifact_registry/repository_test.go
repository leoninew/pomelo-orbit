package artifactregistryrepo

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	credentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/credential"
)

func TestArtifactRegistryPersistence(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO repository_credential (id, name, type, subtype, encrypted_data) VALUES
		('registry-credential', 'Registry credential', 'registry', '', 'ciphertext'),
		('git-credential', 'Git credential', 'git', 'git_ssh', 'ciphertext')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database)
	for id, want := range map[string]bool{"registry-credential": true, "git-credential": false, "missing": false} {
		if exists, err := store.ArtifactRegistryCredentialExists(ctx, id); err != nil || exists != want {
			t.Fatalf("credential %s: exists=%t, want %t, err=%v", id, exists, want, err)
		}
	}
	first := model.ArtifactRegistry{Id: "registry-1", Name: "First", Host: "registry.example.test:5000", Namespace: "team", CredentialId: "registry-credential"}
	second := model.ArtifactRegistry{Id: "registry-2", Name: "Second", Host: "registry.example.test", CredentialId: "registry-credential"}
	for _, item := range []model.ArtifactRegistry{first, second} {
		if err := store.CreateArtifactRegistry(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	if page, err := store.ListArtifactRegistries(ctx, 2, 1, ""); err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Id != first.Id {
		t.Fatalf("unexpected second page: %+v, %v", page, err)
	}
	if page, err := store.ListArtifactRegistries(ctx, 1, 20, "TEAM"); err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].CredentialName != "Registry credential" {
		t.Fatalf("unexpected filtered page: %+v, %v", page, err)
	}
	first.Name = second.Name
	if err := store.UpdateArtifactRegistry(ctx, first); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("expected name conflict: %v", err)
	}
	first.Name = "Renamed"
	first.Namespace = ""
	if err := store.UpdateArtifactRegistry(ctx, first); err != nil {
		t.Fatal(err)
	}
	if loaded, err := store.ArtifactRegistry(ctx, first.Id); err != nil || loaded.Name != first.Name || loaded.Namespace != "" || loaded.CredentialName != "Registry credential" {
		t.Fatalf("unexpected updated registry: %+v, %v", loaded, err)
	}
	credentials := credentialrepo.NewRepository(database)
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('scoped', 'Scoped', 'scoped');
		INSERT INTO repository_credential (id, name, type, encrypted_data, project_id) VALUES ('scoped-token', 'Scoped token', 'registry', 'ciphertext', 'scoped')`); err != nil {
		t.Fatal(err)
	}
	if token, err := credentials.RegistryCredential(ctx, first.CredentialId); err != nil || token.Id != first.CredentialId || token.EncryptedData != "ciphertext" {
		t.Fatalf("registry token: %+v, %v", token, err)
	}
	for _, id := range []string{"git-credential", "scoped-token"} {
		if _, err := credentials.RegistryCredential(ctx, id); !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("registry token %s: %v", id, err)
		}
	}
	if err := credentials.DeleteCredential(ctx, first.CredentialId); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("expected credential in use to be protected: %v", err)
	}
	for _, id := range []string{first.Id, second.Id} {
		if err := store.DeleteArtifactRegistry(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteArtifactRegistry(ctx, first.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected deleting missing registry to fail: %v", err)
	}
	if err := credentials.DeleteCredential(ctx, first.CredentialId); err != nil {
		t.Fatalf("delete unreferenced credential: %v", err)
	}
	if err := store.CreateArtifactRegistry(ctx, first); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("expected missing credential to be rejected by foreign key: %v", err)
	}
}
