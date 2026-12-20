package servicerepo

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestDeleteServicePreservesDeploymentHistory(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind) VALUES ('app-1', 'App', 'app', 'standard')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-1', 'project-1', 'app-1', 'version-1', 'app-default', 'stopped')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO deployment (id, application_name, operation_type, trigger_type, status, is_rollback, service_id) VALUES ('deployment-1', 'App', 'deploy', 'manual', 'ran_to_completion', 0, 'service-1')`); err != nil {
		t.Fatal(err)
	}

	if err := NewRepository(database).DeleteService(ctx, "project-1", "service-1"); err != nil {
		t.Fatal(err)
	}
	var serviceId string
	if err := database.QueryRowContext(ctx, `SELECT service_id FROM deployment WHERE id = 'deployment-1'`).Scan(&serviceId); err != nil {
		t.Fatal(err)
	}
	if serviceId != "service-1" {
		t.Fatalf("expected preserved deployment service reference, got %q", serviceId)
	}
}

func TestListServicesByProjectSearchesApplicationNameAndServiceCode(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'Application', 'application-code', 'standard', 'project-1')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'version-label', 'unpublished')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-1', 'project-1', 'app-1', 'version-1', 'service-one', 'stopped')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-2', 'project-1', 'app-1', 'version-1', 'service-two', 'stopped')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewRepository(database)
	all, err := repository.ListServicesByProject(ctx, "project-1", "", "", "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 2 || len(all.Items) != 2 {
		t.Fatalf("unfiltered services = %#v", all)
	}

	matched, err := repository.ListServicesByProject(ctx, "project-1", "", "", "Application", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if matched.Total != 2 || len(matched.Items) != 2 {
		t.Fatalf("application name search = %#v", matched)
	}

	matched, err = repository.ListServicesByProject(ctx, "project-1", "", "", "service-two", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if matched.Total != 1 || len(matched.Items) != 1 || matched.Items[0].Code != "service-two" {
		t.Fatalf("service code search = %#v", matched)
	}

	for _, search := range []string{"application-code", "version-label"} {
		matched, err = repository.ListServicesByProject(ctx, "project-1", "", "", search, 1, 20)
		if err != nil {
			t.Fatal(err)
		}
		if matched.Total != 0 || len(matched.Items) != 0 {
			t.Fatalf("search %q unexpectedly matched %#v", search, matched)
		}
	}
}

func TestServiceQueriesDoNotCrossProjectScope(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project One', 'project-one')`,
		`INSERT INTO project (id, name, code) VALUES ('project-2', 'Project Two', 'project-two')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'Application One', 'application-one', 'standard', 'project-1')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-2', 'Application Two', 'application-two', 'standard', 'project-2')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-2', 'app-2', 'v1', 'unpublished')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-1', 'project-1', 'app-1', 'version-1', 'application-one-default', 'stopped')`,
		`INSERT INTO service_env (service_id, env_key, value) VALUES ('service-1', 'SECRET', 'project-one-value')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	service := NewRepository(database)
	if _, err := service.Service(ctx, "project-2", "service-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("foreign project service lookup error = %v, want not found", err)
	}
	env, err := service.ServiceEnvByService(ctx, "project-2", "service-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 0 {
		t.Fatalf("foreign project service environment = %#v, want none", env)
	}
}

func TestServiceListProjectionEmbedsAllServiceColumns(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-embed', 'Embed Project', 'project-embed')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-embed', 'Demo App', 'demo-app', 'standard', 'project-embed')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-embed', 'app-embed', 'v2.1.0', 'published')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status, deployment_directory, directory_target_revision, runtime_directory, runtime_target_revision, current_deployment_id)
		 VALUES ('svc-embed', 'project-embed', 'app-embed', 'ver-embed', 'demo-main', 'running', '/srv/deploy/demo', 4, '/srv/runtime/demo', 3, '01DEPLOYEMBEDTEST000000001')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database)
	listed, err := store.ListServicesByProject(ctx, "project-embed", "app-embed", "running", "demo", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if listed.Total != 1 || len(listed.Items) != 1 {
		t.Fatalf("listed services = %+v, want 1 item", listed)
	}
	itemById, err := store.ServiceListItem(ctx, "project-embed", "svc-embed")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range append(listed.Items, itemById) {
		if item.Id != "svc-embed" || item.ProjectId != "project-embed" || item.ApplicationId != "app-embed" ||
			item.VersionId != "ver-embed" || item.Code != "demo-main" || item.Status != "running" {
			t.Fatalf("embedded service identity = %+v", item)
		}
		if item.DeploymentDirectory != "/srv/deploy/demo" || item.DirectoryTargetRevision != 4 ||
			item.RuntimeDirectory != "/srv/runtime/demo" || item.RuntimeTargetRevision != 3 ||
			item.CurrentDeploymentId == nil || *item.CurrentDeploymentId != "01DEPLOYEMBEDTEST000000001" {
			t.Fatalf("embedded service directories/deployment = %+v", item)
		}
		if item.ApplicationName != "Demo App" || item.ApplicationCode != "demo-app" ||
			item.ApplicationKind != "standard" || item.VersionLabel != "v2.1.0" {
			t.Fatalf("joined display labels = %+v", item)
		}
	}
	if _, err := store.ServiceListItem(ctx, "project-embed", "missing-id"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing ServiceListItem error = %v, want ErrNotFound", err)
	}
}

func TestReplaceServiceEnvRollsBackAtomically(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-env', 'Env Project', 'project-env')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-env', 'Env App', 'env-app', 'standard', 'project-env')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-env', 'app-env', 'v1', 'published')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('svc-env', 'project-env', 'app-env', 'ver-env', 'env-main', 'stopped')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	store := NewRepository(database)
	if err := store.ReplaceServiceEnv(ctx, "project-env", "svc-env", []model.ServiceEnv{{Key: "KEEP", Value: "yes"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `
		CREATE TRIGGER fail_bad_service_env BEFORE INSERT ON service_env
		WHEN NEW.env_key = 'FAIL'
		BEGIN SELECT RAISE(ABORT, 'forced env failure'); END;
	`); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceServiceEnv(ctx, "project-env", "svc-env", []model.ServiceEnv{
		{Key: "NEW", Value: "1"},
		{Key: "FAIL", Value: "2"},
	}); err == nil {
		t.Fatal("expected ReplaceServiceEnv to fail on trigger")
	}
	env, err := store.ServiceEnvByService(ctx, "project-env", "svc-env")
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 1 || env[0].Key != "KEEP" || env[0].Value != "yes" {
		t.Fatalf("service env was not rolled back: %+v", env)
	}
}
