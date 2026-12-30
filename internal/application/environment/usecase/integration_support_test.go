//go:build !unit

package environmentsvc

import (
	"context"
	"database/sql"
	"runtime"
	"testing"

	_ "modernc.org/sqlite"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	environmentcredentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment_credential"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
)

type integrationProjectSeed struct {
	id     string
	name   string
	code   string
	userId string
}

func openEnvironmentIntegrationDB(t *testing.T, seeds ...integrationProjectSeed) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, seed := range seeds {
		name := seed.name
		if name == "" {
			name = seed.id
		}
		code := seed.code
		if code == "" {
			code = seed.id
		}
		if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, seed.id, name, code); err != nil {
			t.Fatal(err)
		}
		if seed.userId != "" {
			if _, err := database.ExecContext(ctx, `INSERT OR IGNORE INTO user (id, username, password_hash, email) VALUES (?, ?, 'hash', ?)`, seed.userId, seed.userId, seed.userId+"@example.test"); err != nil {
				t.Fatal(err)
			}
			if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, seed.id, seed.userId); err != nil {
				t.Fatal(err)
			}
		}
	}
	return database
}

func testConfigurationEnvironmentService(database *sql.DB) Service {
	platform := model.EnvironmentPlatformLinux
	if runtime.GOOS == "windows" {
		platform = model.EnvironmentPlatformWindows
	}
	return New(
		environmentrepo.NewRepository(database),
		projectrepo.NewRepository(database),
		environmentcredentialrepo.NewRepository(database),
		testCredentialSecret,
		nil,
		nil,
	).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: platform}).WithTransactionRunner(tx.NewTransactionRunner(database))
}
