package db

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestSchemaCleanupFKIndexesMigrationRoundTrip(t *testing.T) {
	t.Parallel()
	database := openSQLiteAtVersionWithForeignKeys(t, 77)

	// Seed valid rows alongside pre-existing orphan/dangling rows that 000078 must clean idempotently.
	for _, stmt := range []string{
		`PRAGMA foreign_keys = OFF`,
		`INSERT INTO user (id, username, password_hash, email) VALUES ('u-valid', 'valid78', 'hash', 'valid78@example.test')`,
		`INSERT INTO role (id, code, name) VALUES ('r-valid', 'role78', 'Role 78')`,
		`INSERT INTO project (id, name, code) VALUES ('p-valid', 'Proj 78', 'proj-78')`,
		`INSERT INTO user_role (user_id, role_id) VALUES ('u-valid', 'r-valid'), ('u-orphan', 'r-valid')`,
		`INSERT INTO project_member (project_id, user_id) VALUES ('p-valid', 'u-valid'), ('p-valid', 'u-orphan')`,
		`INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, project_id) VALUES ('cred-valid', 'Cred 78', 'git', 'token', 'enc', NULL)`,
		`INSERT INTO repository (id, name, code, repository_type, repository_url, git_credential_id, project_id) VALUES ('repo-valid', 'Repo 78', 'repo-78', 'remote_git', 'https://example.test/repo.git', 'cred-valid', NULL)`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-valid', 'App 78', 'app-78', 'standard', 'p-valid')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-valid', 'app-valid', 'v1', 'published')`,
		`INSERT INTO version_component (id, version_id, name, image, pull_policy) VALUES ('vc-valid', 'ver-valid', 'web', 'nginx:1.27', 'missing')`,
		`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES
			('svc-valid', 'p-valid', 'app-valid', 'svc-valid', 'ver-valid', 'stopped'),
			('svc-stale', 'p-missing', 'app-valid', 'svc-stale', 'ver-valid', 'stopped'),
			('svc-orphan', 'p-orphan', 'app-missing', 'svc-orphan', 'ver-valid', 'stopped')`,
		`INSERT INTO service_env (service_id, env_key, value) VALUES ('svc-orphan', 'K', 'V')`,
		`INSERT INTO service_component (id, service_id, source_version_component_id, component_name, status) VALUES ('sc-orphan', 'svc-orphan', 'vc-valid', 'web', 'active')`,
		`INSERT INTO service_component_env (service_component_id, env_key, value, state) VALUES ('sc-orphan', 'K', 'V', 'override')`,
		`INSERT INTO environment (id, project_id, code, platform, workspace_root, target_revision, gateway_application_id) VALUES
			('env-valid', 'p-valid', 'env-valid', 'linux', '/srv/orbit', 1, 'app-orphan'),
			('env-orphan', 'p-orphan', 'env-orphan', 'linux', '/srv/orphan', 1, NULL)`,
		`INSERT INTO environment_access (id, environment_id, name, target_type, local_slot) VALUES ('ea-orphan', 'env-orphan', 'Local', 'local', 1)`,
		`INSERT INTO environment_credential (id, access_id, public_key, encrypted_private_key) VALUES ('ec-orphan', 'ea-orphan', 'pub', 'priv')`,
		`INSERT INTO environment_node_access (environment_id, node_id, access_id) VALUES ('env-orphan', 'node-1', 'ea-orphan')`,
		`INSERT INTO pipeline (id, project_id, kind, name) VALUES
			('pipe-valid', 'p-valid', 'application', 'Pipe Valid'),
			('pipe-orphan', 'p-orphan', 'application', 'Pipe Orphan')`,
		`INSERT INTO pipeline_run (id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref, variables_snapshot, status)
		 VALUES ('run-valid', 'p-valid', 'repo-valid', 'Repo 78', 'snap-1', 'pipe-valid', 'Pipe Valid', 1, 'manual', 'main', '[]', 'ran_to_completion')`,
		`INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status) VALUES
			('sr-valid', 'run-valid', 'st-1', 'Build', 'ran_to_completion'),
			('sr-orphan', 'run-orphan', 'st-1', 'Build', 'ran_to_completion')`,
		`INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label) VALUES
			('run-valid', 'app-valid', 'App 78', 'ver-valid', 'v1'),
			('run-orphan', 'app-valid', 'App 78', 'ver-valid', 'v1')`,
		`INSERT INTO pipeline_run_output (id, project_id, pipeline_run_id, pipeline_stage_id, stage_name, collector, name, value, value_format, image_ref, local_image_sha256, source_output_id) VALUES
			('out-src', 'p-valid', 'run-valid', 'st-1', 'Build', 'command', 'commit', 'abc', 'git_object_id', NULL, NULL, NULL),
			('out-file', 'p-valid', 'run-valid', 'st-1', 'Build', 'file', 'artifact', NULL, NULL, 'legacy:tag', 'sha256:old', 'out-src')`,
		`PRAGMA foreign_keys = ON`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed statement failed (%s): %v", stmt, err)
		}
	}

	newIndexes := []string{
		"idx_background_task_poll",
		"idx_pipeline_stage_run_run_id",
		"idx_service_project_app",
		"idx_service_version_id",
		"idx_route_service_id",
		"idx_deployment_service_id_id",
	}

	assertUpState := func() {
		t.Helper()
		// 1. Dead columns removed.
		for _, tc := range []struct{ table, column string }{
			{"repository", "project_id"},
			{"repository_credential", "project_id"},
			{"pipeline_run_output", "image_ref"},
			{"pipeline_run_output", "local_image_sha256"},
			{"pipeline_run_output", "source_output_id"},
		} {
			if hasColumn(t, database, tc.table, tc.column) {
				t.Fatalf("%s.%s should be removed in 000078", tc.table, tc.column)
			}
		}

		// 2. Old dead index gone; idx_repository_credential_type rebuilt on (type, id); 6 new indexes present.
		if hasIndex(t, database, "idx_repository_project_id") {
			t.Fatal("idx_repository_project_id should not exist")
		}
		if cols := indexColumns(t, database, "idx_repository_credential_type"); strings.Join(cols, ",") != "type,id" {
			t.Fatalf("idx_repository_credential_type columns = %v, want [type id]", cols)
		}
		for _, idx := range newIndexes {
			if !hasIndex(t, database, idx) {
				t.Fatalf("expected index %q to exist", idx)
			}
		}

		// 3. Orphan cleanup & valid row preservation.
		assertRowCount := func(query string, want int) {
			t.Helper()
			var got int
			if err := database.QueryRow(query).Scan(&got); err != nil {
				t.Fatalf("query %q: %v", query, err)
			}
			if got != want {
				t.Fatalf("query %q = %d, want %d", query, got, want)
			}
		}
		assertRowCount(`SELECT COUNT(*) FROM user_role WHERE user_id = 'u-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM user_role WHERE user_id = 'u-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM project_member WHERE user_id = 'u-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM project_member WHERE user_id = 'u-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM service WHERE id = 'svc-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM service_component WHERE id = 'sc-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM service WHERE id = 'svc-stale' AND project_id = 'p-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM service WHERE id = 'svc-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM environment WHERE id = 'env-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM environment_access WHERE id = 'ea-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM environment_credential WHERE id = 'ec-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM environment_node_access WHERE environment_id = 'env-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM environment WHERE id = 'env-valid' AND gateway_application_id IS NULL`, 1)
		assertRowCount(`SELECT COUNT(*) FROM pipeline_stage_run WHERE id = 'sr-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM pipeline_stage_run WHERE id = 'sr-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM pipeline_run_version_binding WHERE pipeline_run_id = 'run-orphan'`, 0)
		assertRowCount(`SELECT COUNT(*) FROM pipeline_run_version_binding WHERE pipeline_run_id = 'run-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM pipeline WHERE id = 'pipe-orphan' AND project_id IS NULL`, 1)
		assertRowCount(`SELECT COUNT(*) FROM pipeline WHERE id = 'pipe-valid' AND project_id = 'p-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM pipeline_run_output WHERE id IN ('out-src', 'out-file')`, 2)
		assertRowCount(`SELECT COUNT(*) FROM repository WHERE id = 'repo-valid'`, 1)
		assertRowCount(`SELECT COUNT(*) FROM repository_credential WHERE id = 'cred-valid'`, 1)

		// 4. All 8 new physical FKs reject dangling inserts.
		for _, badInsert := range []string{
			`INSERT INTO user_role (user_id, role_id) VALUES ('missing-u', 'r-valid')`,
			`INSERT INTO project_member (project_id, user_id) VALUES ('p-valid', 'missing-u')`,
			`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('svc-bad', 'missing-p', 'app-valid', 'svc-bad', 'ver-valid', 'stopped')`,
			`INSERT INTO environment (id, project_id, code, platform, target_revision) VALUES ('env-bad', 'missing-p', 'env-bad', 'linux', 1)`,
			`UPDATE environment SET gateway_application_id = 'missing-app' WHERE id = 'env-valid'`,
			`INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status) VALUES ('sr-bad', 'missing-run', 'st-1', 'Build', 'waiting')`,
			`INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label) VALUES ('missing-run', 'app-valid', 'App', 'ver-valid', 'v1')`,
			`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('pipe-bad', 'missing-p', 'application', 'Bad Pipe')`,
		} {
			if _, err := database.Exec(badInsert); err == nil {
				t.Fatalf("expected FK violation for %q", badInsert)
			}
		}

		// 5. Historical audit tables remain decoupled from application/service/version.
		if _, err := database.Exec(`
			INSERT INTO deployment (id, project_id, application_id, application_name, service_id, version_id, operation_type, trigger_type, status, is_rollback)
			VALUES ('dep-audit', 'p-valid', 'deleted-app', 'Deleted App', 'deleted-svc', 'deleted-ver', 'deploy', 'manual', 'ran_to_completion', 0)
		`); err != nil {
			t.Fatalf("deployment audit insert should not be blocked by FKs: %v", err)
		}
		if _, err := database.Exec(`DELETE FROM deployment WHERE id = 'dep-audit'`); err != nil {
			t.Fatal(err)
		}

		assertForeignKeysClean(t, database)
	}

	// 77 -> 78
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 78); err != nil {
		t.Fatalf("MigrateTo(78) error = %v", err)
	}
	assertUpState()

	// Verify ON DELETE CASCADE works for user_role, project_member, pipeline_stage_run, pipeline_run_version_binding.
	for _, stmt := range []string{
		`INSERT INTO user (id, username, password_hash, email) VALUES ('u-cascade', 'cascade78', 'hash', 'cascade78@example.test')`,
		`INSERT INTO user_role (user_id, role_id) VALUES ('u-cascade', 'r-valid')`,
		`INSERT INTO project_member (project_id, user_id) VALUES ('p-valid', 'u-cascade')`,
		`DELETE FROM user WHERE id = 'u-cascade'`,
		`INSERT INTO pipeline_run (id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref, variables_snapshot, status)
		 VALUES ('run-cascade', 'p-valid', 'repo-valid', 'Repo 78', 'snap-1', 'pipe-valid', 'Pipe Valid', 1, 'manual', 'main', '[]', 'ran_to_completion')`,
		`INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status) VALUES ('sr-cascade', 'run-cascade', 'st-1', 'Build', 'ran_to_completion')`,
		`INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label) VALUES ('run-cascade', 'app-valid', 'App 78', 'ver-valid', 'v1')`,
		`DELETE FROM pipeline_run WHERE id = 'run-cascade'`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("cascade check %q: %v", stmt, err)
		}
	}
	for _, check := range []string{
		`SELECT COUNT(*) FROM user_role WHERE user_id = 'u-cascade'`,
		`SELECT COUNT(*) FROM project_member WHERE user_id = 'u-cascade'`,
		`SELECT COUNT(*) FROM pipeline_stage_run WHERE pipeline_run_id = 'run-cascade'`,
		`SELECT COUNT(*) FROM pipeline_run_version_binding WHERE pipeline_run_id = 'run-cascade'`,
	} {
		var count int
		if err := database.QueryRow(check).Scan(&count); err != nil || count != 0 {
			t.Fatalf("cascade delete %q = %d err=%v, want 0", check, count, err)
		}
	}

	// 78 -> 77 rollback
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 77); err != nil {
		t.Fatalf("rollback 78 -> 77 error = %v", err)
	}
	for _, tc := range []struct{ table, column string }{
		{"repository", "project_id"},
		{"repository_credential", "project_id"},
		{"pipeline_run_output", "image_ref"},
		{"pipeline_run_output", "local_image_sha256"},
		{"pipeline_run_output", "source_output_id"},
	} {
		if !hasColumn(t, database, tc.table, tc.column) {
			t.Fatalf("%s.%s should be restored after rollback to 77", tc.table, tc.column)
		}
	}
	if cols := indexColumns(t, database, "idx_repository_credential_type"); strings.Join(cols, ",") != "project_id,type,id" {
		t.Fatalf("idx_repository_credential_type after rollback = %v, want [project_id type id]", cols)
	}
	for _, idx := range newIndexes {
		if hasIndex(t, database, idx) {
			t.Fatalf("index %q should be dropped after rollback to 77", idx)
		}
	}
	assertForeignKeysClean(t, database)

	// 77 -> 78 re-apply
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 78); err != nil {
		t.Fatalf("re-apply 77 -> 78 error = %v", err)
	}
	assertUpState()
}

func indexColumns(t *testing.T, database *sql.DB, indexName string) []string {
	t.Helper()
	rows, err := database.Query(`SELECT name FROM pragma_index_info(?) ORDER BY seqno`, indexName)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var cols []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}
