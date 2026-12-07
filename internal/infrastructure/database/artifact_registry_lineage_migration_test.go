package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestArtifactRegistryLineageMigrationRoundTrip(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	const driver = config.DatabaseDriverSQLite
	if err := MigrateTo(database, driver, 61); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO artifact (id, pipeline_run_id, pipeline_stage_id, stage_name, collector, name)
		VALUES ('image', 'run', 'stage', 'Build', 'docker_image', 'app')`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateTo(database, driver, 62); err != nil {
		t.Fatal(err)
	}
	var registryId, registryName sql.NullString
	const query = `SELECT artifact_registry_id, artifact_registry_name FROM artifact WHERE id = 'image'`
	if err := database.QueryRow(query).Scan(&registryId, &registryName); err != nil || registryId.Valid || registryName.Valid {
		t.Fatalf("historical artifact: id=%v name=%v err=%v", registryId, registryName, err)
	}
	if _, err := database.Exec(`PRAGMA foreign_keys = ON;
		INSERT INTO repository_credential (id, name, type, encrypted_data) VALUES ('push', 'Push', 'registry', 'ciphertext');
		INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES ('registry', 'Builds', 'registry.example.test', '', 'push');
		UPDATE artifact SET artifact_registry_id='registry', artifact_registry_name='Builds' WHERE id='image';
		DELETE FROM artifact_registry WHERE id='registry'`); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(query).Scan(&registryId, &registryName); err != nil || registryId.Valid || !registryName.Valid || registryName.String != "Builds" {
		t.Fatalf("deleted registry: id=%v name=%v err=%v", registryId, registryName, err)
	}
	if err := MigrateTo(database, driver, 61); err != nil {
		t.Fatal(err)
	}
	var columns int
	var name string
	if err := database.QueryRow(`SELECT name, (SELECT count(*) FROM pragma_table_info('artifact') WHERE name IN ('artifact_registry_id', 'artifact_registry_name')) FROM artifact WHERE id='image'`).Scan(&name, &columns); err != nil || name != "app" || columns != 0 {
		t.Fatalf("rolled back artifact: name=%q lineage columns=%d err=%v", name, columns, err)
	}
}
