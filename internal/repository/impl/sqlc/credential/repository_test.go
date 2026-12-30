package credentialrepo

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func openTestCredentialDB(t *testing.T) (*sql.DB, Repository) {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(t.Context(), `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	return database, NewRepository(database)
}

func TestCredentialRepositoryCRUDAndErrors(t *testing.T) {
	ctx := t.Context()
	database, repo := openTestCredentialDB(t)

	shanghai := time.FixedZone("CST", 8*3600)
	localCreated := time.Date(2026, time.May, 1, 10, 30, 0, 0, shanghai)
	gitCred := model.Credential{
		Id:            "cred-git-1",
		Name:          "GitHub Main",
		Type:          model.CredentialTypeGit,
		Subtype:       model.CredentialSubtypeGitHubToken,
		EncryptedData: "enc-git-1",
		Revision:      1,
		CreatedAt:     localCreated,
		UpdatedAt:     localCreated,
	}
	if err := repo.CreateCredential(ctx, gitCred); err != nil {
		t.Fatal(err)
	}

	// Duplicate primary key translates to ErrDuplicate.
	dupPK := gitCred
	dupPK.Name = "Different Name Same ID"
	if err := repo.CreateCredential(ctx, dupPK); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate PK err = %v, want ErrDuplicate", err)
	}

	// Duplicate name translates to ErrDuplicate.
	dupName := gitCred
	dupName.Id = "cred-git-2"
	if err := repo.CreateCredential(ctx, dupName); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate name err = %v, want ErrDuplicate", err)
	}

	// Zero timestamps are normalized to non-zero UTC.
	regCred := model.Credential{
		Id:            "cred-reg-1",
		Name:          "Harbor Registry",
		Type:          model.CredentialTypeRegistry,
		Subtype:       "",
		EncryptedData: "enc-reg-1",
		Revision:      1,
	}
	if err := repo.CreateCredential(ctx, regCred); err != nil {
		t.Fatal(err)
	}

	loadedGit, err := repo.Credential(ctx, gitCred.Id)
	if err != nil {
		t.Fatal(err)
	}
	if loadedGit.Name != gitCred.Name || loadedGit.EncryptedData != gitCred.EncryptedData {
		t.Fatalf("loaded git credential = %+v", loadedGit)
	}
	if loadedGit.CreatedAt.Location() != time.UTC || !loadedGit.CreatedAt.Equal(localCreated.UTC()) {
		t.Fatalf("expected UTC CreatedAt=%v, got %v (%s)", localCreated.UTC(), loadedGit.CreatedAt, loadedGit.CreatedAt.Location())
	}

	loadedReg, err := repo.RegistryCredential(ctx, regCred.Id)
	if err != nil {
		t.Fatal(err)
	}
	if loadedReg.CreatedAt.IsZero() || loadedReg.CreatedAt.Location() != time.UTC || loadedReg.UpdatedAt.Location() != time.UTC {
		t.Fatalf("expected normalized UTC timestamps, got created=%v updated=%v", loadedReg.CreatedAt, loadedReg.UpdatedAt)
	}

	if _, err := repo.GitCredential(ctx, regCred.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("GitCredential on registry err = %v, want ErrNotFound", err)
	}
	if _, err := repo.RegistryCredential(ctx, gitCred.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("RegistryCredential on git err = %v, want ErrNotFound", err)
	}

	byName, err := repo.CredentialByName(ctx, gitCred.Name)
	if err != nil || byName.Id != gitCred.Id {
		t.Fatalf("CredentialByName = %+v, err=%v", byName, err)
	}
	if _, err := repo.CredentialByName(ctx, "No Such Cred"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing CredentialByName err = %v, want ErrNotFound", err)
	}

	// GitCredentialName returns (nil, nil) on missing or non-git rows.
	namePtr, err := repo.GitCredentialName(ctx, gitCred.Id)
	if err != nil || namePtr == nil || *namePtr != gitCred.Name {
		t.Fatalf("GitCredentialName existing = %v, err=%v", namePtr, err)
	}
	if missingName, err := repo.GitCredentialName(ctx, "missing-cred"); err != nil || missingName != nil {
		t.Fatalf("GitCredentialName missing = %v, err=%v, want (nil, nil)", missingName, err)
	}
	if regName, err := repo.GitCredentialName(ctx, regCred.Id); err != nil || regName != nil {
		t.Fatalf("GitCredentialName registry = %v, err=%v, want (nil, nil)", regName, err)
	}

	// Update duplicate name -> ErrDuplicate.
	conflictUpdate := loadedGit
	conflictUpdate.Name = regCred.Name
	conflictUpdate.Revision++
	if err := repo.UpdateCredential(ctx, conflictUpdate); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("UpdateCredential duplicate name err = %v, want ErrDuplicate", err)
	}

	// Update missing -> ErrNotFound.
	missingUpdate := loadedGit
	missingUpdate.Id = "missing-cred"
	if err := repo.UpdateCredential(ctx, missingUpdate); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("UpdateCredential missing err = %v, want ErrNotFound", err)
	}

	// Update existing succeeds and normalizes UTC.
	loadedGit.Name = "GitHub Renamed"
	loadedGit.EncryptedData = "enc-git-2"
	loadedGit.Revision++
	loadedGit.UpdatedAt = time.Time{}
	if err := repo.UpdateCredential(ctx, loadedGit); err != nil {
		t.Fatal(err)
	}
	reloaded, err := repo.GitCredential(ctx, loadedGit.Id)
	if err != nil || reloaded.Name != "GitHub Renamed" || reloaded.Revision != 2 || reloaded.UpdatedAt.IsZero() || reloaded.UpdatedAt.Location() != time.UTC {
		t.Fatalf("reloaded updated credential = %+v, err=%v", reloaded, err)
	}

	// Delete missing -> ErrNotFound.
	if err := repo.DeleteCredential(ctx, "missing-cred"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("DeleteCredential missing err = %v, want ErrNotFound", err)
	}

	// Delete referenced by artifact_registry (push or pull) -> ErrReferenced with context.
	if _, err := database.ExecContext(ctx, `INSERT INTO artifact_registry (id, name, host, namespace, push_credential_id, pull_credential_id) VALUES ('ar-1', 'Harbor', 'harbor.example.test', 'team', ?, ?)`, regCred.Id, regCred.Id); err != nil {
		t.Fatal(err)
	}
	err = repo.DeleteCredential(ctx, regCred.Id)
	if !errors.Is(err, repository.ErrReferenced) || !strings.Contains(err.Error(), "delete credential "+regCred.Id) {
		t.Fatalf("DeleteCredential referenced err = %v, want contextual ErrReferenced", err)
	}

	// Unreference and delete succeeds.
	if _, err := database.ExecContext(ctx, `DELETE FROM artifact_registry WHERE id = 'ar-1'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteCredential(ctx, regCred.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Credential(ctx, regCred.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected deleted credential not found, got %v", err)
	}
}

func TestCredentialRepositoryListSearchAndPaginationBounds(t *testing.T) {
	ctx := t.Context()
	_, repo := openTestCredentialDB(t)

	seed := []model.Credential{
		{Id: "cred-1", Name: "AlphaGitHub", Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGitHubToken, EncryptedData: "e1", Revision: 1},
		{Id: "cred-2", Name: "BetaGitee", Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGiteeToken, EncryptedData: "e2", Revision: 1},
		{Id: "cred-3", Name: "GammaRegistry", Type: model.CredentialTypeRegistry, Subtype: "", EncryptedData: "e3", Revision: 1},
	}
	for _, item := range seed {
		if err := repo.CreateCredential(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	// Case-insensitive search across name, type, and subtype.
	byName, err := repo.ListCredentials(ctx, 1, 10, "ALPHAGITHUB", "")
	if err != nil || byName.Total != 1 || len(byName.Items) != 1 || byName.Items[0].Id != "cred-1" {
		t.Fatalf("case-insensitive name search = %+v, err=%v", byName, err)
	}
	bySubtype, err := repo.ListCredentials(ctx, 1, 10, "GITEE_TOKEN", "  git  ")
	if err != nil || bySubtype.Total != 1 || len(bySubtype.Items) != 1 || bySubtype.Items[0].Id != "cred-2" {
		t.Fatalf("case-insensitive subtype + trimmed type search = %+v, err=%v", bySubtype, err)
	}
	byType, err := repo.ListCredentials(ctx, 1, 10, "", " registry ")
	if err != nil || byType.Total != 1 || len(byType.Items) != 1 || byType.Items[0].Id != "cred-3" {
		t.Fatalf("trimmed registry type filter = %+v, err=%v", byType, err)
	}

	// Huge page triggers int64 overflow guard and returns empty items without SQL error.
	hugePage, err := repo.ListCredentials(ctx, math.MaxInt32, 20, "", "")
	if err != nil {
		t.Fatalf("huge page err = %v", err)
	}
	if hugePage.Total != 3 || len(hugePage.Items) != 0 {
		t.Fatalf("huge page = %+v, want total=3 items=[]", hugePage)
	}

	// Out-of-range page short-circuits cleanly.
	beyond, err := repo.ListCredentials(ctx, 5, 2, "", "")
	if err != nil || beyond.Total != 3 || len(beyond.Items) != 0 {
		t.Fatalf("beyond page = %+v, err=%v", beyond, err)
	}

	// Empty search result short-circuits cleanly.
	empty, err := repo.ListCredentials(ctx, 1, 10, "nonexistent-match", "")
	if err != nil || empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("empty page = %+v, err=%v", empty, err)
	}
}
