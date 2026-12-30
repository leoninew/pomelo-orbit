package environmentcredentialrepo

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	_ "modernc.org/sqlite"
)

func TestCredentialBelongsToExistingEnvironmentAccess(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}
	credentials, environments := NewRepository(database), environmentrepo.NewRepository(database)
	credential := model.EnvironmentCredential{Id: "key", AccessId: "access-1", PublicKey: "public", EncryptedPrivateKey: "encrypted", Revision: 2, CreatedAt: time.Now().UTC()}
	if err := credentials.CreateEnvironmentCredential(ctx, credential); err == nil {
		t.Fatal("created credential without parent access")
	}
	environment := model.Environment{
		Id: "env", ProjectId: "project", Code: "project",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
	}
	if err := environments.CreateEnvironment(ctx, environment); err != nil {
		t.Fatal(err)
	}
	access := model.EnvironmentAccess{
		Id: "access-1", EnvironmentId: "env", Name: "SSH", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "host", Port: 22, Username: "orbit", CredentialId: "ignored", CredentialRevision: 99, HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
	}
	if err := environments.CreateEnvironmentAccess(ctx, access); err != nil {
		t.Fatal(err)
	}
	if err := credentials.CreateEnvironmentCredential(ctx, credential); err != nil {
		t.Fatal(err)
	}
	duplicate := credential
	duplicate.Id = "duplicate"
	if err := credentials.CreateEnvironmentCredential(ctx, duplicate); err == nil {
		t.Fatal("created two current credentials for one environment access")
	}
	if _, err := credentials.EnvironmentCredentialByAccess(ctx, "other"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-access read: %v", err)
	}
	if err := environments.UpdateEnvironmentAccess(ctx, access); err != nil {
		t.Fatal(err)
	}
	loaded, err := environments.EnvironmentAccess(ctx, "access-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SSH.CredentialId != credential.Id || loaded.SSH.CredentialRevision != 2 {
		t.Fatalf("access write changed credential identity: %+v", loaded.SSH)
	}
	stored, err := credentials.EnvironmentCredentialByAccess(ctx, "access-1")
	if err != nil || stored.AccessId != "access-1" || stored.EncryptedPrivateKey != "encrypted" {
		t.Fatalf("stored credential: %+v, %v", stored, err)
	}
	if _, err := database.Exec("DELETE FROM environment_access WHERE id = 'access-1'"); err == nil {
		t.Fatal("deleted parent access with a current credential")
	}
	if err := credentials.DeleteEnvironmentCredential(ctx, "access-1"); err != nil {
		t.Fatal(err)
	}
	loaded, err = environments.EnvironmentAccess(ctx, "access-1")
	if err != nil || loaded.SSH.CredentialId != "" || loaded.SSH.CredentialRevision != 0 {
		t.Fatalf("deleted credential still projected: %+v, %v", loaded.SSH, err)
	}
}
