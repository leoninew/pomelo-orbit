package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestArtifactRegistryFirstClassMigrationBackfillAndForeignKeys(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 76); err != nil {
		t.Fatalf("MigrateTo(76): %v", err)
	}
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('p1', 'P1', 'p1')`,
		`INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision) VALUES ('c1', 'C1', 'registry', '', 'ct', 1)`,
		`INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES ('r1', 'R1', 'harbor.example.test', 'team', 'c1')`,
		`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('pipe1', 'p1', 'application', 'Pipe')`,
		`INSERT INTO pipeline_stage (id, project_id, kind, pipeline_id, name, image, script) VALUES ('st1', 'p1', 'application', 'pipe1', 'Stage', 'alpine', 'echo ok')`,
		`INSERT INTO pipeline_stage_registry (stage_id, registry_id) VALUES ('st1', 'r1')`,
		`PRAGMA foreign_keys = OFF`,
		`INSERT INTO registry_artifact (id, project_id, storage_type, artifact_registry_id, artifact_registry_name, registry_host, registry_namespace, image_name, tag, image_ref, local_image_sha256, name, pipeline_run_id, pipeline_stage_id, stage_name) VALUES
			('ra-match', 'p1', 'registry', 'r1', 'R1', 'harbor.example.test', 'team', 'api', 'v1', 'harbor.example.test/team/api:v1', 'sha256:1', 'api', 'run1', 'st1', 'Stage'),
			('ra-deleted-reg', 'p1', 'registry', 'r-deleted', 'Deleted', 'old.example.test', 'team', 'legacy', 'v1', 'old.example.test/team/legacy:v1', 'sha256:3', 'legacy', 'run1', 'st1', 'Stage'),
			('ra-local', 'p1', 'local', NULL, '', '', '', 'worker', 'v1', 'worker:v1', 'sha256:2', 'worker', 'run1', 'st1', 'Stage')`,
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('app1', 'p1', 'App', 'app', 'standard')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('v1', 'app1', 'v1', 'unpublished')`,
		`INSERT INTO version_component (id, version_id, name, image, artifact_id, pull_policy) VALUES
			('vc-match', 'v1', 'api', 'harbor.example.test/team/api:v1', 'ra-match', 'missing'),
			('vc-dirty', 'v1', 'api-dirty', 'harbor.example.test/team/api:v2', 'ra-match', 'missing'),
			('vc-deleted-reg', 'v1', 'legacy', 'old.example.test/team/legacy:v1', 'ra-deleted-reg', 'missing'),
			('vc-local', 'v1', 'worker', 'worker:v1', 'ra-local', 'missing'),
			('vc-manual', 'v1', 'db', 'postgres:16', NULL, 'missing')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("MigrateUp(77): %v", err)
	}

	var pushCred, pullCred sql.NullString
	if err := database.QueryRow(`SELECT push_credential_id, pull_credential_id FROM artifact_registry WHERE id = 'r1'`).Scan(&pushCred, &pullCred); err != nil {
		t.Fatalf("query artifact_registry: %v", err)
	}
	if !pushCred.Valid || pushCred.String != "c1" || !pullCred.Valid || pullCred.String != "c1" {
		t.Fatalf("unexpected credentials after backfill: push=%+v pull=%+v", pushCred, pullCred)
	}

	for id, want := range map[string]sql.NullString{
		"vc-match":       {String: "r1", Valid: true},
		"vc-dirty":       {Valid: false},
		"vc-deleted-reg": {Valid: false},
		"vc-local":       {Valid: false},
		"vc-manual":      {Valid: false},
	} {
		var got sql.NullString
		if err := database.QueryRow(`SELECT artifact_registry_id FROM version_component WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatalf("query %s: %v", id, err)
		}
		if got != want {
			t.Fatalf("component %s artifact_registry_id = %+v, want %+v", id, got, want)
		}
	}

	for _, table := range []string{"artifact_registry", "version_component", "pipeline_stage_registry"} {
		var violations int
		if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check(?)`, table).Scan(&violations); err != nil {
			t.Fatalf("foreign_key_check(%s): %v", table, err)
		}
		if violations != 0 {
			t.Fatalf("expected 0 foreign key violations on %s, got %d", table, violations)
		}
	}

	if _, err := database.Exec(`DELETE FROM artifact_registry WHERE id = 'r1'`); err == nil {
		t.Fatal("expected deleting referenced artifact_registry to fail FK check")
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 76); err != nil {
		t.Fatalf("MigrateTo(76) down: %v", err)
	}
	var credId string
	if err := database.QueryRow(`SELECT credential_id FROM artifact_registry WHERE id = 'r1'`).Scan(&credId); err != nil {
		t.Fatalf("query artifact_registry after down: %v", err)
	}
	if credId != "c1" {
		t.Fatalf("expected credential_id=c1 after down migration, got %q", credId)
	}
}
