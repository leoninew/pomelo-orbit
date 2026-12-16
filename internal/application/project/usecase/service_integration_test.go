//go:build !unit

package projectsvc

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"

	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
	userrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/user"
)

const projectTestUserId = "01KKX2YNPF6VJ9N7QYCWG61KVK"

func TestProjectServiceCreateUpdateMembersAndDeprecate(t *testing.T) {
	service, database := newProjectIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()

	created, err := service.Create(ctx, projectTestUserId, testProjectCreateInput(t, "Second Project", "second"))
	if err != nil {
		t.Fatal(err)
	}
	if created.Id == "" || created.Code != "second" || !created.IsActive {
		t.Fatalf("unexpected created project: %+v", created)
	}
	_, err = environmentrepo.NewRepository(database).EnvironmentByProject(ctx, created.Id)
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected no environment for new project, got %v", err)
	}
	loaded, err := service.LoadForUser(ctx, created.Id, projectTestUserId)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.Update(ctx, loaded, projectdto.SaveInput{Name: "Second Project Updated"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Second Project Updated" || updated.Code != "second" {
		t.Fatalf("unexpected updated project: %+v", updated)
	}
	members, err := service.Members(ctx, updated.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0].Username != "admin" {
		t.Fatalf("unexpected project members: %+v", members)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO user (id, username, password_hash, status, oauth_provider, oauth_provider_id, email, auth_source, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "member-user", "member", "hash", "enabled", "", "", "member@example.test", "password"); err != nil {
		t.Fatal(err)
	}
	members, err = service.AddMember(ctx, updated.Id, "member-user")
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 {
		t.Fatalf("unexpected members after add: %+v", members)
	}
	members, err = service.RemoveMember(ctx, updated.Id, "member-user")
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 {
		t.Fatalf("unexpected members after remove: %+v", members)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind, project_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "app-1", "App One", "app-one", "standard", updated.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status, created_at, updated_at) VALUES (?, ?, ?, ?, datetime('now'), datetime('now'))`, "ver-1", "app-1", "1.0.0", "released"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO service (id, project_id, application_id, code, version_id, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "svc-1", updated.Id, "app-1", "svc-one", "ver-1", "running"); err != nil {
		t.Fatal(err)
	}
	if err := service.Deprecate(ctx, updated, projectTestUserId); err != nil {
		t.Fatal(err)
	}
	deprecated, err := service.LoadForUser(ctx, updated.Id, projectTestUserId)
	if err != nil {
		t.Fatal(err)
	}
	if deprecated.IsActive {
		t.Fatalf("expected deprecated project, got %+v", deprecated)
	}
	if err := service.Restore(ctx, deprecated); err != nil {
		t.Fatal(err)
	}
	restored, err := service.LoadForUser(ctx, updated.Id, projectTestUserId)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.IsActive {
		t.Fatalf("expected restored project, got %+v", restored)
	}
	if err := service.Delete(ctx, restored); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected active project deletion validation error, got %v", err)
	}
	if err := service.Deprecate(ctx, restored, projectTestUserId); err != nil {
		t.Fatal(err)
	}
	deprecated, err = service.LoadForUser(ctx, updated.Id, projectTestUserId)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, deprecated); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected project deletion with application/service to fail, got %v", err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM service WHERE project_id = ?`, updated.Id); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, deprecated); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected project deletion with application to fail, got %v", err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM version WHERE application_id = ?`, "app-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM application WHERE project_id = ?`, updated.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment (id, project_id, code, platform, target_revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "env-1", updated.Id, "second-env", "linux", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment_access (id, environment_id, name, target_type, host, port, username, host_identity_policy, revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "env-acc-1", "env-1", "ssh-primary", "ssh", "10.0.0.10", 22, "orbit", "negotiated", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment_node_access (environment_id, node_id, access_id, updated_at) VALUES (?, ?, ?, datetime('now'))`, "env-1", "node-a", "env-acc-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment_credential (id, access_id, public_key, encrypted_private_key, revision, created_at) VALUES (?, ?, ?, ?, ?, datetime('now'))`, "env-cred-1", "env-acc-1", "ssh-ed25519 AAAA", "encrypted", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO route (id, project_id, name, protocol, domain, path_prefix, target_url, enabled, cert_type) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, "route-1", updated.Id, "route", "http", "example.test", "/", "http://localhost:8080", 1, "none"); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, deprecated); err != nil {
		t.Fatal(err)
	}
	if _, err := service.LoadForUser(ctx, updated.Id, projectTestUserId); err == nil || !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("expected deleted project not found, got %v", err)
	}
}

func TestProjectServiceRejectsDuplicateCodeAndLastActiveDeprecation(t *testing.T) {
	service, database := newProjectIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	if _, err := service.Create(ctx, projectTestUserId, testProjectCreateInput(t, "Duplicate", "default")); err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("expected duplicate code conflict, got %v", err)
	}
	defaultProject, err := service.LoadForUser(ctx, "01KRRKK0K3T519ZQZES3M4QA9Z", projectTestUserId)
	if err != nil {
		t.Fatal(err)
	}
	_, err = environmentrepo.NewRepository(database).EnvironmentByProject(ctx, defaultProject.Id)
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected seeded project to have no environment, got %v", err)
	}
	if err := service.Deprecate(ctx, defaultProject, projectTestUserId); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected last active project deprecation validation error, got %v", err)
	}
}

func newProjectIntegrationService(t *testing.T) (Service, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	projectStore := projectrepo.NewRepository(database)
	return New(
		projectStore,
		userrepo.NewRepository(database),
	), database
}

func testProjectCreateInput(t *testing.T, name string, code string) projectdto.CreateInput {
	t.Helper()
	return projectdto.CreateInput{
		Name: name,
		Code: code,
	}
}
