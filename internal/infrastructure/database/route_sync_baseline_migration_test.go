package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestRouteSyncBaselineMigrationUpAndDown(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 64); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project', 'proj')`,
		`INSERT INTO route (id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_type, acme_challenge, project_id)
		 VALUES ('route-1', 'api', 'http', 'api.example.test', '/', 'http://app:8080', 1, 0, 'manual', 'http', 'proj-1')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	var syncedConfigHash string
	var syncedAt sql.NullTime
	if err := database.QueryRow(`SELECT synced_config_hash, synced_at FROM route WHERE id = 'route-1'`).Scan(&syncedConfigHash, &syncedAt); err != nil {
		t.Fatal(err)
	}
	if syncedConfigHash != "" || syncedAt.Valid {
		t.Fatalf("unexpected initial baseline: hash=%q synced_at=%+v", syncedConfigHash, syncedAt)
	}

	var violations int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil {
		t.Fatal(err)
	}
	if violations != 0 {
		t.Fatalf("expected valid foreign keys after migration, got %d violations", violations)
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 64); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := database.QueryRow(`SELECT name FROM route WHERE id = 'route-1'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "api" {
		t.Fatalf("unexpected route name after down migration: %s", name)
	}
}
