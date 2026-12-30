package db

import (
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestArtifactRegistryTimestampsMigrationPreservesRegistriesAndReferences(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 63); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision) VALUES ('reg-cred', 'Registry cred', 'registry', '', 'encrypted-reg', 1)`,
		`INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES ('reg-1', 'Primary Registry', 'registry.example.com', 'orbit', 'reg-cred')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 64); err != nil {
		t.Fatal(err)
	}
	var name, host, namespace, credentialId string
	var createdAt, updatedAt time.Time
	if err := database.QueryRow(`
		SELECT name, host, namespace, credential_id, created_at, updated_at
		FROM artifact_registry
		WHERE id = 'reg-1'
	`).Scan(&name, &host, &namespace, &credentialId, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if name != "Primary Registry" || host != "registry.example.com" || namespace != "orbit" || credentialId != "reg-cred" {
		t.Fatalf("unexpected migrated artifact registry: name=%s host=%s namespace=%s credential_id=%s", name, host, namespace, credentialId)
	}
	if createdAt.IsZero() || updatedAt.IsZero() {
		t.Fatalf("expected non-zero timestamps, got created_at=%v updated_at=%v", createdAt, updatedAt)
	}
	var violations int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil {
		t.Fatal(err)
	}
	if violations != 0 {
		t.Fatalf("expected valid foreign keys after migration, got %d violations", violations)
	}
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 63); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT name FROM artifact_registry WHERE id = 'reg-1'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Primary Registry" {
		t.Fatalf("unexpected artifact registry after down migration: %s", name)
	}
}
