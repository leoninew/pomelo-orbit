package sqlcommon

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestTranslateErrorMapsNoRowsToErrNotFound(t *testing.T) {
	err := TranslateError(sql.ErrNoRows)

	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatal("expected repository not-found error")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("expected original SQL no-rows cause to be preserved")
	}
	if err.Error() != sql.ErrNoRows.Error() {
		t.Fatalf("expected error text %q, got %q", sql.ErrNoRows, err)
	}
}

func TestTranslateErrorPreservesNonNoRowsError(t *testing.T) {
	original := fmt.Errorf("query failed: %w", errors.New("connection lost"))

	if err := TranslateError(original); err != original {
		t.Fatalf("expected original error to be returned, got %v", err)
	}
}

func TestIsUniqueViolationDetectsSQLitePrimaryKey(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if _, err := database.Exec(`CREATE TABLE items (id TEXT PRIMARY KEY, code TEXT UNIQUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO items (id, code) VALUES ('id-1', 'code-1')`); err != nil {
		t.Fatal(err)
	}

	_, pkErr := database.Exec(`INSERT INTO items (id, code) VALUES ('id-1', 'code-2')`)
	if !IsUniqueViolation(pkErr) {
		t.Fatalf("expected SQLITE_CONSTRAINT_PRIMARYKEY to match IsUniqueViolation, got %v", pkErr)
	}

	_, uniqueErr := database.Exec(`INSERT INTO items (id, code) VALUES ('id-2', 'code-1')`)
	if !IsUniqueViolation(uniqueErr) {
		t.Fatalf("expected SQLITE_CONSTRAINT_UNIQUE to match IsUniqueViolation, got %v", uniqueErr)
	}

	if IsUniqueViolation(errors.New("unrelated error")) {
		t.Fatal("unrelated error must not match IsUniqueViolation")
	}
}

func TestTranslateWriteAndDeleteErrors(t *testing.T) {
	if TranslateWriteError(nil) != nil || TranslateDeleteError(nil) != nil {
		t.Fatal("nil errors must remain nil")
	}

	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE parent (id TEXT PRIMARY KEY)`,
		`CREATE TABLE child (id TEXT PRIMARY KEY, parent_id TEXT NOT NULL REFERENCES parent(id))`,
		`INSERT INTO parent (id) VALUES ('p1')`,
		`INSERT INTO child (id, parent_id) VALUES ('c1', 'p1')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	_, dupErr := database.Exec(`INSERT INTO parent (id) VALUES ('p1')`)
	if translated := TranslateWriteError(dupErr); !errors.Is(translated, repository.ErrDuplicate) || !errors.Is(translated, dupErr) {
		t.Fatalf("TranslateWriteError(dup) = %v, want ErrDuplicate wrapping cause", translated)
	}

	_, fkInsertErr := database.Exec(`INSERT INTO child (id, parent_id) VALUES ('c2', 'missing')`)
	if translated := TranslateWriteError(fkInsertErr); !errors.Is(translated, repository.ErrMissingReference) || !errors.Is(translated, fkInsertErr) {
		t.Fatalf("TranslateWriteError(fk) = %v, want ErrMissingReference wrapping cause", translated)
	}

	_, fkDeleteErr := database.Exec(`DELETE FROM parent WHERE id = 'p1'`)
	if translated := TranslateDeleteError(fkDeleteErr); !errors.Is(translated, repository.ErrReferenced) || !errors.Is(translated, fkDeleteErr) {
		t.Fatalf("TranslateDeleteError(fk) = %v, want ErrReferenced wrapping cause", translated)
	}

	if translated := TranslateWriteError(sql.ErrNoRows); !errors.Is(translated, repository.ErrNotFound) {
		t.Fatalf("TranslateWriteError(ErrNoRows) = %v, want ErrNotFound", translated)
	}
	if translated := TranslateDeleteError(sql.ErrNoRows); !errors.Is(translated, repository.ErrNotFound) {
		t.Fatalf("TranslateDeleteError(ErrNoRows) = %v, want ErrNotFound", translated)
	}
}
