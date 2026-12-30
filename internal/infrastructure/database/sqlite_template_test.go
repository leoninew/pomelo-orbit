package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

type sqliteSnapshot struct {
	bytes       []byte
	foreignKeys int
}

var (
	sqliteSnapshotsOnce sync.Once
	sqliteSnapshots     map[uint]sqliteSnapshot
	sqliteLatestSnap    sqliteSnapshot
	sqliteSnapshotsErr  error
)

// sqliteTemplateCheckpoints lists the sorted historical migration versions
// cloned by migration upgrade/rollback tests so the suite runs migrations 1..latest
// once per process instead of repeating thousands of historical DDL steps.
var sqliteTemplateCheckpoints = []uint{
	36, 38, 39, 42, 44, 46, 48, 49, 50, 51, 54, 56, 57,
	61, 63, 64, 65, 66, 67, 68, 69, 71, 75, 76, 77, 78,
}

func initSQLiteSnapshots() error {
	sqliteSnapshotsOnce.Do(func() {
		dir, err := os.MkdirTemp("", "pomelo-orbit-sqlite-snapshots-*")
		if err != nil {
			sqliteSnapshotsErr = fmt.Errorf("create sqlite snapshot dir: %w", err)
			return
		}
		defer func() { _ = os.RemoveAll(dir) }()

		database, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			sqliteSnapshotsErr = fmt.Errorf("open memory template db: %w", err)
			return
		}
		defer func() { _ = database.Close() }()
		database.SetMaxOpenConns(1)

		capture := func(name string) (sqliteSnapshot, error) {
			var fk int
			if err := database.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
				return sqliteSnapshot{}, fmt.Errorf("read foreign_keys pragma (%s): %w", name, err)
			}
			snapPath := filepath.Join(dir, name+".db")
			if _, err := database.Exec(`VACUUM INTO ?`, snapPath); err != nil {
				return sqliteSnapshot{}, fmt.Errorf("vacuum snapshot %s: %w", name, err)
			}
			data, err := os.ReadFile(snapPath)
			if err != nil {
				return sqliteSnapshot{}, fmt.Errorf("read snapshot %s: %w", name, err)
			}
			return sqliteSnapshot{bytes: data, foreignKeys: fk}, nil
		}

		sqliteSnapshots = make(map[uint]sqliteSnapshot, len(sqliteTemplateCheckpoints))
		for _, version := range sqliteTemplateCheckpoints {
			if err := MigrateTo(database, config.DatabaseDriverSQLite, version); err != nil {
				sqliteSnapshotsErr = fmt.Errorf("migrate template to %d: %w", version, err)
				return
			}
			snap, err := capture(fmt.Sprintf("v%d", version))
			if err != nil {
				sqliteSnapshotsErr = err
				return
			}
			sqliteSnapshots[version] = snap
		}
		if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
			sqliteSnapshotsErr = fmt.Errorf("migrate template to latest: %w", err)
			return
		}
		snap, err := capture("latest")
		if err != nil {
			sqliteSnapshotsErr = err
			return
		}
		sqliteLatestSnap = snap
	})
	return sqliteSnapshotsErr
}

func openClonedSQLiteSnapshot(t *testing.T, snap sqliteSnapshot, forceForeignKeysOn bool) *sql.DB {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(dst, snap.bytes, 0o600); err != nil {
		t.Fatalf("write cloned sqlite snapshot: %v", err)
	}
	database, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dst))
	if err != nil {
		t.Fatalf("open cloned sqlite snapshot: %v", err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })

	fkPragma := "OFF"
	if forceForeignKeysOn || snap.foreignKeys == 1 {
		fkPragma = "ON"
	}
	if _, err := database.Exec(`PRAGMA synchronous = OFF; PRAGMA journal_mode = MEMORY; PRAGMA foreign_keys = ` + fkPragma); err != nil {
		t.Fatalf("configure cloned sqlite snapshot pragmas: %v", err)
	}
	return database
}

// openLatestMigratedSQLiteDB clones the pre-migrated latest-schema SQLite template
// into an isolated per-test directory so tests that do not exercise step-by-step
// migrations avoid re-running all DDL migrations from version 0.
func openLatestMigratedSQLiteDB(t *testing.T) *sql.DB {
	t.Helper()
	if err := initSQLiteSnapshots(); err != nil {
		t.Fatal(err)
	}
	return openClonedSQLiteSnapshot(t, sqliteLatestSnap, true)
}

// openSQLiteAtVersion clones a pre-migrated SQLite snapshot at a specific historical
// schema version so upgrade/rollback tests start directly at version N without
// redundantly re-executing migrations 1..N.
func openSQLiteAtVersion(t *testing.T, version uint) *sql.DB {
	t.Helper()
	if err := initSQLiteSnapshots(); err != nil {
		t.Fatal(err)
	}
	snap, ok := sqliteSnapshots[version]
	if !ok {
		t.Fatalf("missing pre-built sqlite snapshot for version %d", version)
	}
	return openClonedSQLiteSnapshot(t, snap, false)
}

func openSQLiteAtVersionWithForeignKeys(t *testing.T, version uint) *sql.DB {
	t.Helper()
	if err := initSQLiteSnapshots(); err != nil {
		t.Fatal(err)
	}
	snap, ok := sqliteSnapshots[version]
	if !ok {
		t.Fatalf("missing pre-built sqlite snapshot for version %d", version)
	}
	return openClonedSQLiteSnapshot(t, snap, true)
}
