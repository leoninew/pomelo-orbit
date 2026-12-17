package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/leoninew/pomelo-orbit/internal/bootstrap"
	"github.com/leoninew/pomelo-orbit/internal/config"
	database "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
)

type migrateApp interface {
	Migrate() error
	MigrationVersion() (database.MigrationVersion, error)
}

var (
	loadConfig = config.Load
	newLogger  = bootstrap.NewLogger
	newApp     = func(cfg config.Config, logger *slog.Logger) migrateApp {
		return bootstrap.New(cfg, logger)
	}
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr))
}

func runMain(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	statusOnly := flags.Bool("status", false, "print migration version and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := loadConfig()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "load config failed: %v\n", err)
		return 1
	}

	logger, closeLogger, err := newLogger(cfg)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "init logger failed: %v\n", err)
		return 1
	}
	defer func() {
		if err := closeLogger(); err != nil {
			logger.Error("close logger failed", "error", err)
		}
	}()

	app := newApp(cfg, logger)

	if *statusOnly {
		version, err := app.MigrationVersion()
		if err != nil {
			logger.Error("read migration version failed", "error", err)
			return 1
		}
		state := "clean"
		if version.Dirty {
			state = "dirty"
		}
		_, _ = fmt.Fprintf(stdout, "version=%d state=%s\n", version.Version, state)
		return 0
	}

	if err := app.Migrate(); err != nil {
		logger.Error("migration failed", "error", err)
		return 1
	}
	logger.Info("migration complete")
	return 0
}
