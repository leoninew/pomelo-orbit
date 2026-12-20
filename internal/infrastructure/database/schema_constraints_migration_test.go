package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestSchemaConstraintsAndIndexesMigrationRoundTrip(t *testing.T) {
	database, err := Open(config.DatabaseConfig{Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "schema72.db"))})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 71); err != nil {
		t.Fatalf("MigrateTo(71) error = %v", err)
	}

	// Pre-seed rows across tables affected by migration 000072.
	for _, stmt := range []string{
		`INSERT INTO project (id, name, code) VALUES ('p72', 'Proj 72', 'proj-72')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app72', 'App 72', 'app-72', 'standard', 'p72')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver72', 'app72', 'v1', 'published')`,
		`INSERT INTO version_component (id, version_id, name, image, pull_policy) VALUES ('vc72', 'ver72', 'web', 'nginx:1.26', 'missing')`,
		`INSERT INTO version_component_mount (component_id, source_type, source, target, read_only, source_is_host_path, content, content_masked, mode, ignore_if_exists, position, shared)
		 VALUES ('vc72', 'directory', './data', '/data', 0, 0, 'secret', 1, '', 0, 0, 1)`,
		`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('svc72', 'p72', 'app72', 'web-main', 'ver72', 'stopped')`,
		`INSERT INTO service_component (id, service_id, source_version_component_id, component_name, restart_policy, status, container_user, group_add_json)
		 VALUES ('sc72', 'svc72', 'vc72', 'web', 'unless-stopped', 'active', '1000:1000', '["100"]')`,
		`INSERT INTO service_component_mount (id, service_component_id, target, state) VALUES ('scm72', 'sc72', '/data', 'override')`,
		`INSERT INTO deployment (id, project_id, application_id, application_name, operation_type, trigger_type, env_file, status, is_rollback)
		 VALUES ('dep72', 'p72', 'app72', 'App 72', 'deploy', 'manual', 'FOO=bar', 'ran_to_completion', 0)`,
		`INSERT INTO route (id, project_id, name, protocol, domain, path_prefix, target_url, enabled, cert_type)
		 VALUES ('rt72', 'p72', 'web', 'http', 'web.example.test', '/', 'http://web:80', 1, 'manual')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed failed (%s): %v", stmt, err)
		}
	}

	addedIndexes := []string{
		"uq_service_component_mount_target",
		"idx_deployment_project_id",
		"idx_deployment_project_status_id",
		"idx_deployment_env_access_status",
		"idx_pipeline_run_project_id",
		"idx_pipeline_run_env_access_status",
		"idx_route_project_id",
		"idx_route_project_enabled_name_id",
		"idx_environment_access_ssh_target",
	}
	droppedIndexes := []string{
		"idx_role_code",
		"idx_role_name",
		"idx_permission_code",
		"idx_project_code",
		"idx_user_email",
		"idx_role_permission_role_id",
		"idx_user_role_user_id",
		"idx_pipeline_snapshot_pipeline",
		"idx_pipeline_stage_run_run",
		"idx_service_component_service",
		"idx_service_component_mount_component",
		"idx_deployment_project",
		"idx_pipeline_run_project",
		"idx_route_project",
	}

	assertUpState := func() {
		t.Helper()
		// Relaxed restart_policy CHECK accepts on-failure & always, rejects invalid values.
		for _, policy := range []string{"on-failure", "always", "no", "unless-stopped"} {
			if _, err := database.Exec(`UPDATE service_component SET restart_policy = ? WHERE id = 'sc72'`, policy); err != nil {
				t.Fatalf("expected restart_policy %q to succeed: %v", policy, err)
			}
		}
		if _, err := database.Exec(`UPDATE service_component SET restart_policy = 'bogus' WHERE id = 'sc72'`); err == nil {
			t.Fatal("expected invalid restart_policy to be rejected")
		}

		// container_user and group_add_json preserved across rebuild.
		var user, groupAdd string
		if err := database.QueryRow(`SELECT container_user, group_add_json FROM service_component WHERE id = 'sc72'`).Scan(&user, &groupAdd); err != nil {
			t.Fatal(err)
		}
		if user != "1000:1000" || groupAdd != `["100"]` {
			t.Fatalf("service_component identity lost: user=%q group_add=%q", user, groupAdd)
		}

		// 000045 non-cascading FK on source_version_component_id preserved.
		assertNonCascadingFK(t, database, "service_component", "source_version_component_id")

		// Unique target constraint on service_component_mount.
		if _, err := database.Exec(`INSERT INTO service_component_mount (id, service_component_id, target, state) VALUES ('scm72-dup', 'sc72', '/data', 'deleted')`); err == nil {
			t.Fatal("expected duplicate service_component_mount target to be rejected")
		}

		// route.revision defaults to 1.
		var revision int64
		if err := database.QueryRow(`SELECT revision FROM route WHERE id = 'rt72'`).Scan(&revision); err != nil || revision != 1 {
			t.Fatalf("route.revision = %d err=%v, want 1", revision, err)
		}

		// Dead columns removed; shared preserved.
		if hasColumn(t, database, "deployment", "env_file") {
			t.Fatal("deployment.env_file should be dropped")
		}
		if hasColumn(t, database, "version_component_mount", "content_masked") {
			t.Fatal("version_component_mount.content_masked should be dropped")
		}
		var shared int
		if err := database.QueryRow(`SELECT shared FROM version_component_mount WHERE component_id = 'vc72'`).Scan(&shared); err != nil || shared != 1 {
			t.Fatalf("version_component_mount.shared = %d err=%v, want 1", shared, err)
		}

		for _, idx := range addedIndexes {
			if !hasIndex(t, database, idx) {
				t.Fatalf("expected index %q to exist", idx)
			}
		}
		for _, idx := range droppedIndexes {
			if hasIndex(t, database, idx) {
				t.Fatalf("expected redundant index %q to be dropped", idx)
			}
		}
		assertForeignKeysClean(t, database)
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("MigrateUp(72) error = %v", err)
	}
	assertUpState()

	// Restore valid old restart_policy before rolling back to v71 CHECK.
	if _, err := database.Exec(`UPDATE service_component SET restart_policy = 'unless-stopped' WHERE id = 'sc72'`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 71); err != nil {
		t.Fatalf("MigrateTo(71) rollback error = %v", err)
	}
	if !hasColumn(t, database, "deployment", "env_file") {
		t.Fatal("deployment.env_file should be restored after rollback")
	}
	if !hasColumn(t, database, "version_component_mount", "content_masked") {
		t.Fatal("version_component_mount.content_masked should be restored after rollback")
	}
	if hasColumn(t, database, "route", "revision") {
		t.Fatal("route.revision should be removed after rollback")
	}
	for _, idx := range addedIndexes {
		if hasIndex(t, database, idx) {
			t.Fatalf("index %q should be dropped after rollback", idx)
		}
	}
	for _, idx := range droppedIndexes {
		if !hasIndex(t, database, idx) {
			t.Fatalf("redundant index %q should be restored after rollback", idx)
		}
	}
	if _, err := database.Exec(`UPDATE service_component SET restart_policy = 'always' WHERE id = 'sc72'`); err == nil {
		t.Fatal("expected rolled-back CHECK to reject 'always'")
	}
	assertNonCascadingFK(t, database, "service_component", "source_version_component_id")
	assertForeignKeysClean(t, database)

	// Re-apply migration 000072 to verify idempotent up->down->up cycle.
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("second MigrateUp(72) error = %v", err)
	}
	assertUpState()
}

func hasColumn(t *testing.T, database *sql.DB, table, column string) bool {
	t.Helper()
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count > 0
}

func hasIndex(t *testing.T, database *sql.DB, indexName string) bool {
	t.Helper()
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, indexName).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count > 0
}

func assertNonCascadingFK(t *testing.T, database *sql.DB, table, fromColumn string) {
	t.Helper()
	rows, err := database.Query(`SELECT "from", on_delete FROM pragma_foreign_key_list(?)`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var from, onDelete string
		if err := rows.Scan(&from, &onDelete); err != nil {
			t.Fatal(err)
		}
		if from == fromColumn {
			if onDelete != "NO ACTION" {
				t.Fatalf("%s.%s FK on_delete = %q, want NO ACTION", table, fromColumn, onDelete)
			}
			return
		}
	}
	t.Fatalf("FK for %s.%s not found", table, fromColumn)
}

func assertForeignKeysClean(t *testing.T, database *sql.DB) {
	t.Helper()
	var fkEnabled int
	if err := database.QueryRow(`PRAGMA foreign_keys`).Scan(&fkEnabled); err != nil {
		t.Fatal(err)
	}
	if fkEnabled != 1 {
		t.Fatalf("PRAGMA foreign_keys = %d, want 1", fkEnabled)
	}
	rows, err := database.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Fatal("PRAGMA foreign_key_check reported violations")
	}
}
