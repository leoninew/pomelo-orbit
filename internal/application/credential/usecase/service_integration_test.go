//go:build !unit

package credentialsvc

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	repositorysvc "github.com/leoninew/pomelo-orbit/internal/application/repository/usecase"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	credentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/credential"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
	vcsrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/repository"
)

func TestCredentialServiceEncryptsExportsAndRejectsDuplicates(t *testing.T) {
	service, database := newCredentialIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	plainData := "-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n-----END OPENSSH PRIVATE KEY-----\n"

	created, err := service.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{ProjectId: ciTestProjectId, Name: "GitHub Token", Type: "github_token", Data: plainData})
	if err != nil {
		t.Fatal(err)
	}
	if created.Id == "" || created.Name != "GitHub Token" || created.Type != "github_token" {
		t.Fatalf("unexpected credential: %+v", created)
	}
	if created.CreatedAt.IsZero() {
		t.Fatal("expected created credential timestamp to be set")
	}
	if !created.UpdatedAt.Equal(created.CreatedAt) {
		t.Fatal("expected newly created credential timestamps to match")
	}
	if created.EncryptedData == "" || created.EncryptedData == plainData {
		t.Fatalf("expected stored credential data to be encrypted")
	}
	decrypted, err := security.DecryptString(ciTestSecretKey, created.EncryptedData)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != plainData {
		t.Fatalf("unexpected decrypted credential data: %q", decrypted)
	}

	exported, err := service.ExportCredential(ctx, ciTestUserId, ciTestProjectId, created.Id)
	if err != nil {
		t.Fatal(err)
	}
	if exported.Version != credentialdto.CredentialExportVersion || exported.Name != "GitHub Token" || exported.Type != "github_token" || exported.Data != plainData {
		t.Fatalf("unexpected exported credential: %+v", exported)
	}

	if _, err := service.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{ProjectId: ciTestProjectId, Name: "GitHub Token", Type: "github_token", Data: "other"}); err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("expected duplicate credential create conflict, got %v", err)
	}

	other, err := service.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{ProjectId: ciTestProjectId, Name: "Other Token", Type: "github_token", Data: "other"})
	if err != nil {
		t.Fatal(err)
	}
	name := "GitHub Token"
	if _, err := service.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, other.Id, credentialdto.CredentialUpdateInput{Name: &name}); err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("expected duplicate credential update conflict, got %v", err)
	}

	if _, err := database.ExecContext(ctx, `UPDATE repository SET git_credential_id = ? WHERE id = ?`, created.Id, "01M327332NTE0VY4S5YRWJ2HZR"); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteCredential(ctx, ciTestUserId, ciTestProjectId, created.Id); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected referenced credential delete validation error, got %v", err)
	}
}

func TestCredentialServiceTracksUpdatesWithoutChangingCreationTime(t *testing.T) {
	service, database := newCredentialIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	created, err := service.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "Tracked credential", Type: "github_token", Data: "original-token",
	})
	if err != nil {
		t.Fatal(err)
	}

	created.CreatedAt = time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	created.UpdatedAt = created.CreatedAt
	if _, err := database.ExecContext(ctx, `UPDATE repository_credential SET created_at = ?, updated_at = ? WHERE id = ?`, created.CreatedAt, created.UpdatedAt, created.Id); err != nil {
		t.Fatal(err)
	}

	name := "Tracked renamed credential"
	data := "updated-token"
	previous := created
	for _, input := range []credentialdto.CredentialUpdateInput{{Name: &name}, {Data: &data}} {
		// A known prior timestamp avoids depending on the system clock resolution.
		previous.UpdatedAt = created.UpdatedAt
		if _, err := database.ExecContext(ctx, `UPDATE repository_credential SET updated_at = ? WHERE id = ?`, previous.UpdatedAt, created.Id); err != nil {
			t.Fatal(err)
		}
		updated, err := service.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, created.Id, input)
		if err != nil {
			t.Fatal(err)
		}
		if !updated.CreatedAt.Equal(created.CreatedAt) {
			t.Fatal("expected creation time to remain unchanged")
		}
		if !updated.UpdatedAt.After(previous.UpdatedAt) {
			t.Fatalf("expected update time to advance: previous=%v updated=%v", previous.UpdatedAt, updated.UpdatedAt)
		}
		previous = updated
	}
	items, err := service.ListCredentials(ctx, ciTestUserId, ciTestProjectId, 1, 10, "Tracked", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items.Items) != 1 || !items.Items[0].CreatedAt.Equal(created.CreatedAt) || !items.Items[0].UpdatedAt.Equal(previous.UpdatedAt) {
		t.Fatalf("unexpected listed credential timestamps: %+v", items.Items)
	}
}

func TestNonRepositoryCredentialCannotBeReadOrBoundAsRepositoryCredential(t *testing.T) {
	service, database := newCredentialIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	const credentialId = "legacy-deployment-credential"
	if _, err := database.ExecContext(ctx, `INSERT INTO repository_credential (id, name, type, encrypted_data, revision) VALUES (?, ?, ?, ?, 1)`,
		credentialId, "Legacy deployment key", "deployment_ssh_private_key", "legacy-secret"); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CredentialDetailForUser(ctx, ciTestUserId, ciTestProjectId, credentialId); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("expected non-repository credential detail to be unavailable, got %v", err)
	}
	if _, err := service.ExportCredential(ctx, ciTestUserId, ciTestProjectId, credentialId); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("expected non-repository credential export to be unavailable, got %v", err)
	}
	name, err := credentialrepo.NewRepository(database).GitCredentialName(ctx, credentialId)
	if err != nil || name != nil {
		t.Fatalf("expected non-repository credential to be unavailable for repository binding, name=%v err=%v", name, err)
	}
}

func TestCredentialUsageFiltersBeforePaginationAndIsolatesGitBinding(t *testing.T) {
	service, database := newCredentialIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := t.Context()
	credentials := credentialrepo.NewRepository(database)
	repos := repositorysvc.New(projectrepo.NewRepository(database), credentials, vcsrepo.NewRepository(database), nil, nil)
	if _, err := database.Exec(`WITH RECURSIVE ids(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM ids WHERE n<101)
		INSERT INTO repository_credential (id,name,type,encrypted_data) SELECT printf('z%03d',n),printf('usage-%03d',n),'registry_token','fixture' FROM ids;
		INSERT INTO repository_credential (id,name,type,encrypted_data) VALUES ('a','usage-a','git_ssh','fixture')`); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		usage             string
		page, total, size int
		first             string
	}{{"git", 1, 1, 1, "a"}, {"registry", 2, 101, 1, "z001"}, {"", 2, 102, 2, "z001"}} {
		page, err := service.ListCredentials(ctx, ciTestUserId, ciTestProjectId, test.page, 100, "usage-", test.usage)
		if err != nil || page.Total != test.total || len(page.Items) != test.size || page.Items[0].Id != test.first {
			t.Fatalf("usage %q: total=%d size=%d err=%v", test.usage, page.Total, len(page.Items), err)
		}
	}
	gitId, registryId := "a", "z001"
	gitInput := repositorydto.RepositoryCreateInput{ProjectId: ciTestProjectId, Code: "usage", Name: "Usage", RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://example.test/source.git", GitCredentialId: &registryId}
	if _, err := repos.CreateRepository(ctx, ciTestUserId, gitInput); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("bind registry credential to Git: %v", err)
	}
	gitInput.GitCredentialId = &gitId
	createdRepo, err := repos.CreateRepository(ctx, ciTestUserId, gitInput)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repos.UpdateRepository(ctx, ciTestUserId, ciTestProjectId, createdRepo.Repository.Id, repositorydto.RepositoryUpdateInput{GitCredentialId: &registryId}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("replace Git credential with registry credential: %v", err)
	}
	if _, err := credentials.GitCredential(ctx, registryId); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("load registry credential for Git execution: %v", err)
	}
}

func newCredentialIntegrationService(t *testing.T) (Service, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	service := New(
		projectrepo.NewRepository(database),
		credentialrepo.NewRepository(database),
		vcsrepo.NewRepository(database),
		ciTestSecretKey,
	)
	return service, database
}
