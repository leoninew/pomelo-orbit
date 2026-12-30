//go:build !unit

package applicationsvc

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	applicationrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/application"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
)

func TestCreateApplicationRollsBackWhenInitialVersionInsertFails(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO user (id, username, password_hash, email) VALUES ('user-1', 'user-1', 'hash', 'user-1@example.test')`,
		`INSERT INTO project_member (project_id, user_id) VALUES ('project-1', 'user-1')`,
		`CREATE TRIGGER fail_initial_version BEFORE INSERT ON version BEGIN SELECT RAISE(ABORT, 'injected version failure'); END`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	service := New(projectrepo.NewRepository(database), applicationrepo.NewRepository(database)).
		WithTransactionRunner(tx.NewTransactionRunner(database))

	_, err = service.CreateApplication(ctx, "user-1", applicationdto.ApplicationCreateInput{
		ProjectId: "project-1", Name: "Rollback App", Code: "rollback-app", Kind: "standard",
	})
	if err == nil {
		t.Fatal("expected initial version insert failure")
	}
	var count int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM application WHERE code = 'rollback-app'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("application row survived version failure rollback: count=%d", count)
	}
}
