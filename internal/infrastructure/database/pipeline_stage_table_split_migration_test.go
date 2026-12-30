package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestPipelineStageTableSplitMigrationRoundTripAndConstraints(t *testing.T) {
	t.Parallel()
	database := openSQLiteAtVersion(t, 78)

	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('p-split', 'Split Project', 'p-split')`,
		`INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision) VALUES ('cred-split', 'Split Reg Cred', 'registry', '', 'ct', 1)`,
		`INSERT INTO artifact_registry (id, name, host, namespace, push_credential_id, pull_credential_id) VALUES ('reg-split', 'Split Reg', 'reg.split.test', 'ns', 'cred-split', 'cred-split')`,
		`INSERT INTO pipeline_stage (id, project_id, kind, pipeline_id, name, image, script, description, version, artifacts, depends_on, sort_order) VALUES
			('tmpl-active', NULL, 'template', NULL, 'split-build-tmpl', 'golang:1.24', 'go build ./...', 'Active template', 3, '[{"name":"pkg","collector":"file"}]', NULL, 0),
			('tmpl-extra', NULL, 'template', NULL, 'split-extra-tmpl', 'alpine:3', 'echo hi', 'Extra template', NULL, NULL, NULL, 0)`,
		`INSERT INTO pipeline (id, project_id, kind, name, description, variable_declarations, version) VALUES
			('pipe-tmpl', NULL, 'template', 'Split Template Pipeline', '', '[]', 1),
			('pipe-app', 'p-split', 'application', 'Split App Pipeline', '', '[]', 1)`,
		`INSERT INTO pipeline_stage_reference (
			id, pipeline_id, source_template_stage_id, source_template_stage_name,
			source_template_stage_version, source_template_stage_description,
			name, image, script, description, artifacts, depends_on, sort_order
		) VALUES
			('ref-live', 'pipe-tmpl', 'tmpl-active', 'split-build-tmpl', 3, 'Active template', 'build', 'golang:1.24', 'go build ./...', 'Live ref', '[{"name":"pkg","collector":"file"}]', '[]', 1),
			('ref-frozen', 'pipe-tmpl', 'tmpl-deleted', 'deleted-tmpl', 7, 'Removed template', 'legacy', 'alpine:3', 'echo frozen', 'Frozen ref', '[]', '["ref-live"]', 2)`,
		`INSERT INTO pipeline_stage (
			id, project_id, kind, pipeline_id, name, image, script, description, version,
			source_template_stage_id, source_template_stage_name, source_template_stage_version, source_template_stage_description,
			artifacts, depends_on, sort_order
		) VALUES
			('app-stage-1', 'p-split', 'application', 'pipe-app', 'push', 'docker:27', 'docker build .', 'Push image', NULL, 'tmpl-active', 'split-build-tmpl', 3, 'Active template', '[{"name":"img","collector":"docker_image","registry_id":"reg-split"}]', '[]', 1),
			('app-stage-2', 'p-split', 'application', 'pipe-app', 'verify', 'alpine:3', 'echo ok', 'Custom stage', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 2)`,
		`INSERT INTO pipeline_stage_registry (stage_id, registry_id) VALUES ('app-stage-1', 'reg-split')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed v78 %q: %v", stmt, err)
		}
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 79); err != nil {
		t.Fatalf("MigrateTo(79): %v", err)
	}

	// Verify legacy tables dropped and new tables/indexes created.
	for _, legacyTable := range []string{"pipeline_stage", "pipeline_stage_reference"} {
		var exists int
		if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, legacyTable).Scan(&exists); err != nil {
			t.Fatalf("check legacy table %s: %v", legacyTable, err)
		}
		if exists != 0 {
			t.Fatalf("legacy table %s should have been dropped in 000079", legacyTable)
		}
	}
	for _, idx := range []string{"idx_pipeline_stage_node_pipeline_sort", "idx_pipeline_stage_node_source_template", "idx_pipeline_stage_registry_target"} {
		var exists int
		if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx).Scan(&exists); err != nil {
			t.Fatalf("check index %s: %v", idx, err)
		}
		if exists != 1 {
			t.Fatalf("expected index %s to exist after 000079", idx)
		}
	}

	// Verify lossless backfill into pipeline_stage_template.
	var tmplVer int
	var tmplArtifacts string
	if err := database.QueryRow(`SELECT version, artifacts FROM pipeline_stage_template WHERE id = 'tmpl-active'`).Scan(&tmplVer, &tmplArtifacts); err != nil {
		t.Fatalf("query tmpl-active: %v", err)
	}
	if tmplVer != 3 || tmplArtifacts != `[{"name":"pkg","collector":"file"}]` {
		t.Fatalf("tmpl-active = (ver=%d, artifacts=%q)", tmplVer, tmplArtifacts)
	}
	if err := database.QueryRow(`SELECT version, artifacts FROM pipeline_stage_template WHERE id = 'tmpl-extra'`).Scan(&tmplVer, &tmplArtifacts); err != nil {
		t.Fatalf("query tmpl-extra: %v", err)
	}
	if tmplVer != 1 || tmplArtifacts != "[]" {
		t.Fatalf("tmpl-extra COALESCE = (ver=%d, artifacts=%q), want (1, [])", tmplVer, tmplArtifacts)
	}

	// Verify lossless backfill into pipeline_stage_node (template ref, deleted-template frozen ref, app stages).
	var srcId, srcName sql.NullString
	var srcVer sql.NullInt64
	var artifacts, dependsOn string
	if err := database.QueryRow(`
		SELECT source_template_stage_id, source_template_stage_name, source_template_stage_version, artifacts, depends_on
		FROM pipeline_stage_node WHERE id = 'ref-frozen'
	`).Scan(&srcId, &srcName, &srcVer, &artifacts, &dependsOn); err != nil {
		t.Fatalf("query ref-frozen: %v", err)
	}
	if !srcId.Valid || srcId.String != "tmpl-deleted" || !srcName.Valid || srcName.String != "deleted-tmpl" || !srcVer.Valid || srcVer.Int64 != 7 || dependsOn != `["ref-live"]` {
		t.Fatalf("ref-frozen mismatch: id=%+v name=%+v ver=%+v depends=%q", srcId, srcName, srcVer, dependsOn)
	}

	if err := database.QueryRow(`
		SELECT source_template_stage_id, artifacts, depends_on
		FROM pipeline_stage_node WHERE id = 'app-stage-2'
	`).Scan(&srcId, &artifacts, &dependsOn); err != nil {
		t.Fatalf("query app-stage-2: %v", err)
	}
	if srcId.Valid || artifacts != "[]" || dependsOn != "[]" {
		t.Fatalf("app-stage-2 mismatch: srcId=%+v artifacts=%q depends=%q", srcId, artifacts, dependsOn)
	}

	// Verify pipeline_stage_registry preserved.
	var bindingCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_stage_registry WHERE stage_id = 'app-stage-1' AND registry_id = 'reg-split'`).Scan(&bindingCount); err != nil {
		t.Fatalf("query pipeline_stage_registry: %v", err)
	}
	if bindingCount != 1 {
		t.Fatalf("pipeline_stage_registry count = %d, want 1", bindingCount)
	}

	assertZeroForeignKeyViolations(t, database)

	// Verify UNIQUE(name) on pipeline_stage_template.
	if _, err := database.Exec(`INSERT INTO pipeline_stage_template (id, name, image, script) VALUES ('tmpl-dup', 'split-build-tmpl', 'alpine', 'echo dup')`); err == nil {
		t.Fatal("expected UNIQUE(name) violation on pipeline_stage_template")
	}

	// Verify UNIQUE(pipeline_id, name) on pipeline_stage_node.
	if _, err := database.Exec(`INSERT INTO pipeline_stage_node (id, pipeline_id, name, image, script) VALUES ('node-dup', 'pipe-app', 'push', 'alpine', 'echo dup')`); err == nil {
		t.Fatal("expected UNIQUE(pipeline_id, name) violation on pipeline_stage_node")
	}

	// Verify deleting a stage template does NOT cascade or fail when referenced by frozen stage nodes.
	if _, err := database.Exec(`DELETE FROM pipeline_stage_template WHERE id = 'tmpl-extra'`); err != nil {
		t.Fatalf("delete unreferenced template: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO pipeline_stage_template (id, name, image, script, version, artifacts) VALUES ('tmpl-disposable', 'split-disposable', 'alpine', 'echo ok', 1, '[]')`); err != nil {
		t.Fatalf("insert disposable template: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('pipe-cascade', 'p-split', 'application', 'Cascade Pipe')`); err != nil {
		t.Fatalf("insert cascade pipeline: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO pipeline_stage_node (id, pipeline_id, source_template_stage_id, name, image, script) VALUES ('node-cascade', 'pipe-cascade', 'tmpl-disposable', 'step', 'alpine', 'echo ok')`); err != nil {
		t.Fatalf("insert cascade node: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO pipeline_stage_registry (stage_id, registry_id) VALUES ('node-cascade', 'reg-split')`); err != nil {
		t.Fatalf("insert cascade registry binding: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM pipeline_stage_template WHERE id = 'tmpl-disposable'`); err != nil {
		t.Fatalf("delete referenced stage template should succeed: %v", err)
	}
	var frozenNodeCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_stage_node WHERE id = 'node-cascade'`).Scan(&frozenNodeCount); err != nil || frozenNodeCount != 1 {
		t.Fatalf("frozen node after template deletion = %d, err = %v", frozenNodeCount, err)
	}

	// Verify ON DELETE CASCADE from pipeline -> pipeline_stage_node -> pipeline_stage_registry.
	if _, err := database.Exec(`DELETE FROM pipeline WHERE id = 'pipe-cascade'`); err != nil {
		t.Fatalf("delete cascade pipeline: %v", err)
	}
	for _, check := range []struct {
		label string
		query string
	}{
		{"node-cascade", `SELECT COUNT(*) FROM pipeline_stage_node WHERE id = 'node-cascade'`},
		{"registry-cascade", `SELECT COUNT(*) FROM pipeline_stage_registry WHERE stage_id = 'node-cascade'`},
	} {
		var count int
		if err := database.QueryRow(check.query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s after pipeline delete = %d, err = %v, want 0", check.label, count, err)
		}
	}

	// Verify down migration (79 -> 78) restores pipeline_stage, pipeline_stage_reference, and pipeline_stage_registry.
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 78); err != nil {
		t.Fatalf("MigrateTo(78) down: %v", err)
	}
	for _, newTable := range []string{"pipeline_stage_template", "pipeline_stage_node"} {
		var exists int
		if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, newTable).Scan(&exists); err != nil {
			t.Fatalf("check dropped table %s after down: %v", newTable, err)
		}
		if exists != 0 {
			t.Fatalf("table %s should be dropped after down migration", newTable)
		}
	}
	var restoredKind string
	var restoredProject sql.NullString
	if err := database.QueryRow(`SELECT kind, project_id FROM pipeline_stage WHERE id = 'tmpl-active'`).Scan(&restoredKind, &restoredProject); err != nil {
		t.Fatalf("query restored template stage: %v", err)
	}
	if restoredKind != "template" || restoredProject.Valid {
		t.Fatalf("restored template stage = (kind=%q, project=%+v)", restoredKind, restoredProject)
	}
	if err := database.QueryRow(`SELECT kind, project_id FROM pipeline_stage WHERE id = 'app-stage-1'`).Scan(&restoredKind, &restoredProject); err != nil {
		t.Fatalf("query restored app stage: %v", err)
	}
	if restoredKind != "application" || !restoredProject.Valid || restoredProject.String != "p-split" {
		t.Fatalf("restored app stage = (kind=%q, project=%+v)", restoredKind, restoredProject)
	}
	var restoredFrozenSrc string
	if err := database.QueryRow(`SELECT source_template_stage_id FROM pipeline_stage_reference WHERE id = 'ref-frozen'`).Scan(&restoredFrozenSrc); err != nil {
		t.Fatalf("query restored ref-frozen: %v", err)
	}
	if restoredFrozenSrc != "tmpl-deleted" {
		t.Fatalf("restored ref-frozen source_template_stage_id = %q, want tmpl-deleted", restoredFrozenSrc)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_stage_registry WHERE stage_id = 'app-stage-1' AND registry_id = 'reg-split'`).Scan(&bindingCount); err != nil || bindingCount != 1 {
		t.Fatalf("restored pipeline_stage_registry count = %d, err = %v", bindingCount, err)
	}
	assertZeroForeignKeyViolations(t, database)

	// Re-upgrade (78 -> 79) to confirm round-trip idempotency.
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 79); err != nil {
		t.Fatalf("re-upgrade MigrateTo(79): %v", err)
	}
	assertZeroForeignKeyViolations(t, database)
}

func assertZeroForeignKeyViolations(t *testing.T, database *sql.DB) {
	t.Helper()
	rows, err := database.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("PRAGMA foreign_key_check: %v", err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		var table, parent string
		var rowid, fkid sql.NullInt64
		_ = rows.Scan(&table, &rowid, &parent, &fkid)
		t.Fatalf("foreign_key_check violation: table=%s rowid=%v parent=%s fkid=%v", table, rowid, parent, fkid)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate foreign_key_check: %v", err)
	}
}
