package dnsrepo

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	databaseinfra "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
)

func openDNSTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestDNSZoneRepositoryLifecycleAndCascadeDelete(t *testing.T) {
	t.Parallel()
	database := openDNSTestDB(t)
	ctx := context.Background()

	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-dns-1', 'DNS One', 'dns-one')`,
		`INSERT INTO project (id, name, code) VALUES ('proj-dns-2', 'DNS Two', 'dns-two')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database)
	const (
		zoneA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		zoneB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	items, err := store.ListEnabledZones(ctx, "proj-dns-1")
	if err != nil || len(items) != 0 {
		t.Fatalf("initial ListEnabledZones = %#v, err=%v", items, err)
	}
	has, err := store.HasEnabledZone(ctx, "proj-dns-1", zoneA)
	if err != nil || has {
		t.Fatalf("initial HasEnabledZone = %v, err=%v", has, err)
	}

	if err := store.EnableZone(ctx, "proj-dns-1", zoneB, "z-last.test"); err != nil {
		t.Fatal(err)
	}
	if err := store.EnableZone(ctx, "proj-dns-1", zoneA, "a-first.test"); err != nil {
		t.Fatal(err)
	}
	// Idempotent same-name enable.
	if err := store.EnableZone(ctx, "proj-dns-1", zoneA, "a-first.test"); err != nil {
		t.Fatal(err)
	}
	// Update cached zone name on rename.
	if err := store.EnableZone(ctx, "proj-dns-1", zoneA, "b-renamed.test"); err != nil {
		t.Fatal(err)
	}
	// Isolated per project.
	if err := store.EnableZone(ctx, "proj-dns-2", zoneA, "other.test"); err != nil {
		t.Fatal(err)
	}

	items, err = store.ListEnabledZones(ctx, "proj-dns-1")
	if err != nil || len(items) != 2 || items[0].ZoneId != zoneA || items[0].ZoneName != "b-renamed.test" || items[1].ZoneId != zoneB {
		t.Fatalf("ListEnabledZones = %#v, err=%v", items, err)
	}
	has, err = store.HasEnabledZone(ctx, "proj-dns-1", zoneA)
	if err != nil || !has {
		t.Fatalf("HasEnabledZone(enabled) = %v, err=%v", has, err)
	}
	has, err = store.HasEnabledZone(ctx, "proj-dns-2", zoneB)
	if err != nil || has {
		t.Fatalf("HasEnabledZone(other project) = %v, err=%v", has, err)
	}

	// Disable is idempotent.
	if err := store.DisableZone(ctx, "proj-dns-1", zoneB); err != nil {
		t.Fatal(err)
	}
	if err := store.DisableZone(ctx, "proj-dns-1", zoneB); err != nil {
		t.Fatal(err)
	}
	items, err = store.ListEnabledZones(ctx, "proj-dns-1")
	if err != nil || len(items) != 1 || items[0].ZoneId != zoneA {
		t.Fatalf("after disable ListEnabledZones = %#v, err=%v", items, err)
	}

	// Deleting the project cascades project_dns_zone rows.
	if _, err := database.ExecContext(ctx, `DELETE FROM project WHERE id = 'proj-dns-1'`); err != nil {
		t.Fatal(err)
	}
	items, err = store.ListEnabledZones(ctx, "proj-dns-1")
	if err != nil || len(items) != 0 {
		t.Fatalf("after cascade delete proj-dns-1 = %#v, err=%v", items, err)
	}
	otherItems, err := store.ListEnabledZones(ctx, "proj-dns-2")
	if err != nil || len(otherItems) != 1 || otherItems[0].ZoneId != zoneA {
		t.Fatalf("proj-dns-2 should remain intact = %#v, err=%v", otherItems, err)
	}
}
