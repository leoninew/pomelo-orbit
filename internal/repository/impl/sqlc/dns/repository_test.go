package dnsrepo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	databaseinfra "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testDNSRepoSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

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

	store := NewRepository(database, testDNSRepoSecretKey)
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

func TestDNSConfigRepositoryLifecycleEncryptionAndCascadeDelete(t *testing.T) {
	t.Parallel()
	database := openDNSTestDB(t)
	ctx := context.Background()

	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-cfg-1', 'Cfg One', 'cfg-one')`,
		`INSERT INTO project (id, name, code) VALUES ('proj-cfg-2', 'Cfg Two', 'cfg-two')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database, testDNSRepoSecretKey)
	if _, err := store.DNSConfigByProject(ctx, "proj-cfg-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("initial DNSConfigByProject err = %v, want ErrNotFound", err)
	}

	const firstSecret = "cf-project-token-one"
	if err := store.UpsertDNSConfig(ctx, model.ProjectDNSConfig{
		ProjectId: "proj-cfg-1",
		Provider:  "cloudflare",
		ApiToken:  firstSecret,
	}); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := database.QueryRowContext(ctx, `SELECT api_token FROM project_dns_config WHERE project_id = 'proj-cfg-1'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == firstSecret || !security.IsFernetToken(raw) {
		t.Fatalf("stored api_token was not Fernet encrypted: %q", raw)
	}

	loaded, err := store.DNSConfigByProject(ctx, "proj-cfg-1")
	if err != nil || loaded.Provider != "cloudflare" || loaded.ApiToken != firstSecret {
		t.Fatalf("loaded = %+v err=%v", loaded, err)
	}

	// Update replaces encrypted secret and preserves created_at.
	const secondSecret = "cf-project-token-two"
	if err := store.UpsertDNSConfig(ctx, model.ProjectDNSConfig{
		ProjectId: "proj-cfg-1",
		Provider:  "cloudflare",
		ApiToken:  secondSecret,
	}); err != nil {
		t.Fatal(err)
	}
	updated, err := store.DNSConfigByProject(ctx, "proj-cfg-1")
	if err != nil || updated.ApiToken != secondSecret || !updated.CreatedAt.Equal(loaded.CreatedAt) {
		t.Fatalf("updated = %+v initial=%+v err=%v", updated, loaded, err)
	}

	// Plaintext rows fail closed on strict decrypt.
	if _, err := database.ExecContext(ctx, `UPDATE project_dns_config SET api_token = 'legacy-plaintext' WHERE project_id = 'proj-cfg-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DNSConfigByProject(ctx, "proj-cfg-1"); err == nil || !strings.Contains(err.Error(), "decrypt") {
		t.Fatalf("expected strict decrypt error for plaintext api_token, got %v", err)
	}

	// Delete is idempotent.
	if err := store.DeleteDNSConfig(ctx, "proj-cfg-1"); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteDNSConfig(ctx, "proj-cfg-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DNSConfigByProject(ctx, "proj-cfg-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("after delete err = %v, want ErrNotFound", err)
	}

	// Deleting project cascades project_dns_config rows.
	if err := store.UpsertDNSConfig(ctx, model.ProjectDNSConfig{
		ProjectId: "proj-cfg-2",
		Provider:  "cloudflare",
		ApiToken:  "cf-cascade-token",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM project WHERE id = 'proj-cfg-2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DNSConfigByProject(ctx, "proj-cfg-2"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("after project delete err = %v, want ErrNotFound", err)
	}
}
