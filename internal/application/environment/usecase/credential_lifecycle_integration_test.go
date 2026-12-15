//go:build !unit

package environmentsvc

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func credentialLifecycleService(t *testing.T) (*sql.DB, Service) {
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
	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		"INSERT INTO project (id, name, code) VALUES ('project', 'Project', 'project')",
		"INSERT INTO project_member (project_id, user_id) VALUES ('project', 'user')",
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return database, testConfigurationEnvironmentService(database)
}

func lifecycleSSHInput() environmentdto.InitializationInput {
	return environmentdto.InitializationInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/orbit",
		AccessName:    "ssh-primary",
		SSH:           &environmentdto.SSHAccessInput{Host: "host", Port: 22, Username: "orbit"},
	}
}

func TestCredentialLifecycleReplacementAndAccessDeletion(t *testing.T) {
	database, service := credentialLifecycleService(t)
	ctx := context.Background()
	write := func(fn func(context.Context) error) {
		t.Helper()
		if err := tx.RunInTx(ctx, database, fn); err != nil {
			t.Fatal(err)
		}
	}
	input := lifecycleSSHInput()
	var firstAccessId string
	write(func(ctx context.Context) error {
		prepared, err := service.PrepareSSHInitialization(ctx, "user", "project", input)
		if err == nil {
			firstAccessId = prepared.Access.Id
		}
		return err
	})
	firstEnv, err := service.environments.EnvironmentByProject(ctx, "project")
	if err != nil {
		t.Fatal(err)
	}
	firstAccess, err := service.environments.EnvironmentAccess(ctx, firstAccessId)
	if err != nil {
		t.Fatal(err)
	}
	write(func(ctx context.Context) error {
		_, err := service.PrepareSSHInitialization(ctx, "user", "project", input)
		return err
	})
	repeatedAccess, err := service.environments.EnvironmentAccess(ctx, firstAccessId)
	if err != nil || repeatedAccess.Revision != firstAccess.Revision || repeatedAccess.SSH.CredentialId != firstAccess.SSH.CredentialId {
		t.Fatalf("repeat changed identity: %+v, %v", repeatedAccess, err)
	}
	definition, err := service.TargetDefinitionForUser(ctx, "user", "project")
	if err != nil {
		t.Fatal(err)
	}
	grant := TerminalGrant{ActorId: "user", ProjectId: "project", Target: environmentport.Target{Environment: firstEnv, Access: firstAccess}}
	if err := service.validateConnection(ctx, grant); err != nil {
		t.Fatal(err)
	}
	definition.Accesses[0].Credential.PrivateKey = "replacement private key"
	write(func(ctx context.Context) error {
		_, err := service.SaveTargetDefinitionForHandover(ctx, "user", "project", definition)
		return err
	})
	replacedAccesses, err := service.environments.ListEnvironmentAccesses(ctx, firstEnv.Id)
	if err != nil || len(replacedAccesses) != 1 {
		t.Fatalf("replaced accesses = %+v, err = %v", replacedAccesses, err)
	}
	replaced := replacedAccesses[0]
	if replaced.SSH.CredentialId == firstAccess.SSH.CredentialId || replaced.SSH.CredentialRevision != firstAccess.SSH.CredentialRevision {
		t.Fatal("replacement did not establish new credential identity at the same revision")
	}
	if err := service.validateConnection(ctx, grant); err == nil {
		t.Fatal("old connection accepted replacement credential")
	}

	// Deleting the SSH access removes its bound credential.
	write(func(ctx context.Context) error {
		_, err := service.DeleteAccessForUser(ctx, "user", "project", replaced.Id)
		return err
	})
	if _, err := service.environmentCredentials.EnvironmentCredentialByAccess(ctx, replaced.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("deleted SSH access retained key: %v", err)
	}

	// Creating a new SSH access starts without a key until PrepareSSHAccessForUser is called.
	var secondAccessId string
	write(func(ctx context.Context) error {
		view, err := service.CreateAccessForUser(ctx, "user", "project", environmentdto.CreateAccessInput{
			Name:       "ssh-secondary",
			TargetType: model.EnvironmentTargetTypeSSH,
			SSH:        input.SSH,
		})
		if err == nil && len(view.Accesses) == 1 {
			secondAccessId = view.Accesses[0].Id
		}
		return err
	})
	if _, err := service.environmentCredentials.EnvironmentCredentialByAccess(ctx, secondAccessId); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("new SSH access created key before prepare: %v", err)
	}
	write(func(ctx context.Context) error {
		_, err := service.PrepareSSHAccessForUser(ctx, "user", "project", secondAccessId)
		return err
	})
	newCredential, err := service.environmentCredentials.EnvironmentCredentialByAccess(ctx, secondAccessId)
	if err != nil || newCredential.Id == firstAccess.SSH.CredentialId || newCredential.Id == replaced.SSH.CredentialId {
		t.Fatalf("explicit prepare did not create new identity: %v", err)
	}
}

func TestCredentialWriteFailureRollsBackCallerTransaction(t *testing.T) {
	for _, scenario := range []string{"new environment", "existing uninitialized", "replace credential"} {
		t.Run(scenario, func(t *testing.T) {
			database, service := credentialLifecycleService(t)
			ctx := context.Background()
			input := lifecycleSSHInput()
			if scenario != "new environment" {
				if err := tx.RunInTx(ctx, database, func(ctx context.Context) error {
					if scenario == "replace credential" {
						_, err := service.PrepareSSHInitialization(ctx, "user", "project", input)
						return err
					}
					_, err := service.SaveInitialization(ctx, "user", "project", input)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			beforeEnv, beforeErr := service.environments.EnvironmentByProject(ctx, "project")
			var beforeAccesses []model.EnvironmentAccess
			var definition environmentdto.TargetDefinition
			var oldCredential model.EnvironmentCredential
			if beforeErr == nil {
				var err error
				beforeAccesses, err = service.environments.ListEnvironmentAccesses(ctx, beforeEnv.Id)
				if err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "replace credential" {
				var err error
				definition, err = service.TargetDefinitionForUser(ctx, "user", "project")
				if err != nil {
					t.Fatal(err)
				}
				oldCredential, err = service.environmentCredentials.EnvironmentCredentialByAccess(ctx, beforeAccesses[0].Id)
				if err != nil {
					t.Fatal(err)
				}
				definition.Accesses[0].SSH.Host = "changed-host"
			}
			if _, err := database.Exec(`CREATE TRIGGER fail_credential BEFORE INSERT ON environment_credential BEGIN SELECT RAISE(ABORT, 'credential write failed'); END`); err != nil {
				t.Fatal(err)
			}
			input.SSH.Host = "changed-host"
			err := tx.RunInTx(ctx, database, func(ctx context.Context) error {
				if scenario == "replace credential" {
					_, err := service.SaveTargetDefinitionForHandover(ctx, "user", "project", definition)
					return err
				}
				_, err := service.PrepareSSHInitialization(ctx, "user", "project", input)
				return err
			})
			if err == nil {
				t.Fatal("injected credential failure succeeded")
			}
			afterEnv, afterErr := service.environments.EnvironmentByProject(ctx, "project")
			if scenario == "new environment" {
				if !errors.Is(beforeErr, repository.ErrNotFound) || !errors.Is(afterErr, repository.ErrNotFound) {
					t.Fatalf("parent survived rollback: %v", afterErr)
				}
			} else {
				afterAccesses, listErr := service.environments.ListEnvironmentAccesses(ctx, afterEnv.Id)
				if afterErr != nil || listErr != nil || !reflect.DeepEqual(beforeEnv, afterEnv) || !reflect.DeepEqual(beforeAccesses, afterAccesses) {
					t.Fatalf("parent not restored: before=%+v/%+v after=%+v/%+v err=%v/%v", beforeEnv, beforeAccesses, afterEnv, afterAccesses, afterErr, listErr)
				}
			}
			if scenario == "replace credential" {
				current, err := service.environmentCredentials.EnvironmentCredentialByAccess(ctx, beforeAccesses[0].Id)
				if err != nil || !reflect.DeepEqual(oldCredential, current) {
					t.Fatalf("old credential not restored: %v", err)
				}
			} else {
				var count int
				if err := database.QueryRow("SELECT COUNT(*) FROM environment_credential").Scan(&count); err != nil || count != 0 {
					t.Fatalf("credential survived rollback: count=%d err=%v", count, err)
				}
			}
		})
	}
}
