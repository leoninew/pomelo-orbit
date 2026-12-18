package db

import (
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestRouteStripPrefixMigrationUpAndDown(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 69); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project', 'proj')`,
		`INSERT INTO route (id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_type, acme_challenge, project_id)
		 VALUES ('route-1', 'api', 'http', 'api.example.test', '/v1', 'http://app:8080', 1, 0, 'manual', 'http', 'proj-1')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	var stripPrefix int
	if err := database.QueryRow(`SELECT strip_prefix FROM route WHERE id = 'route-1'`).Scan(&stripPrefix); err != nil {
		t.Fatal(err)
	}
	if stripPrefix != 0 {
		t.Fatalf("strip_prefix default = %d, want 0", stripPrefix)
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 69); err != nil {
		t.Fatal(err)
	}
	var pathPrefix string
	if err := database.QueryRow(`SELECT path_prefix FROM route WHERE id = 'route-1'`).Scan(&pathPrefix); err != nil {
		t.Fatal(err)
	}
	if pathPrefix != "/v1" {
		t.Fatalf("unexpected route path_prefix after down migration: %s", pathPrefix)
	}
}
