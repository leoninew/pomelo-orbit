package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
)

func OpenDatabase(cfg config.Config) (*sql.DB, error) {
	return db.Open(cfg.Database)
}

func OpenMigrationDatabase(cfg config.Config) (*sql.DB, error) {
	return db.OpenForMigrations(cfg.Database)
}

func runStartupMigrations(cfg config.Config, logger *slog.Logger) error {
	migrationDB, err := OpenMigrationDatabase(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = migrationDB.Close() }()
	if err := RunMigrations(migrationDB, cfg.Database.Driver(), logger); err != nil {
		return err
	}
	return db.BackfillEncryptedSecrets(context.Background(), migrationDB, cfg.Jwt.SecretKey, logger)
}

func RunMigrations(database *sql.DB, driver string, logger *slog.Logger) error {
	before, err := MigrationVersion(database, driver)
	if err != nil {
		return fmt.Errorf("read schema migration version before migration: %w", err)
	}
	logger.Info("run schema migrations", "driver", driver, "from_version", before.Version, "dirty", before.Dirty)
	if err := db.MigrateUpWithLogger(database, driver, logger); err != nil {
		return err
	}
	after, err := MigrationVersion(database, driver)
	if err != nil {
		return fmt.Errorf("read schema migration version after migration: %w", err)
	}
	logger.Info("schema migrations complete", "driver", driver,
		"from_version", before.Version,
		"to_version", after.Version,
		"applied", after.Version != before.Version,
		"dirty", after.Dirty,
	)
	return nil
}

func MigrationVersion(database *sql.DB, driver string) (db.MigrationVersion, error) {
	return db.ReadMigrationVersion(database, driver)
}
