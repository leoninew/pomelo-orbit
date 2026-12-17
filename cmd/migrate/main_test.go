package main

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
	database "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
)

type fakeMigrateApp struct {
	migrateErr error
	version    database.MigrationVersion
	versionErr error
}

func (f fakeMigrateApp) Migrate() error { return f.migrateErr }
func (f fakeMigrateApp) MigrationVersion() (database.MigrationVersion, error) {
	return f.version, f.versionErr
}

func TestRunMainClosesLoggerAcrossSuccessAndFailurePaths(t *testing.T) {
	origLoad := loadConfig
	origLogger := newLogger
	origApp := newApp
	t.Cleanup(func() {
		loadConfig = origLoad
		newLogger = origLogger
		newApp = origApp
	})

	for _, tc := range []struct {
		name       string
		args       []string
		app        fakeMigrateApp
		wantCode   int
		wantStdout string
	}{
		{
			name:     "migrate success",
			args:     nil,
			app:      fakeMigrateApp{},
			wantCode: 0,
		},
		{
			name:     "migrate failure still closes logger",
			args:     nil,
			app:      fakeMigrateApp{migrateErr: errors.New("boom")},
			wantCode: 1,
		},
		{
			name:       "status clean",
			args:       []string{"-status"},
			app:        fakeMigrateApp{version: database.MigrationVersion{Version: 12, Dirty: false}},
			wantCode:   0,
			wantStdout: "version=12 state=clean\n",
		},
		{
			name:       "status dirty",
			args:       []string{"-status"},
			app:        fakeMigrateApp{version: database.MigrationVersion{Version: 12, Dirty: true}},
			wantCode:   0,
			wantStdout: "version=12 state=dirty\n",
		},
		{
			name:     "status failure still closes logger",
			args:     []string{"-status"},
			app:      fakeMigrateApp{versionErr: errors.New("db unavailable")},
			wantCode: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loggerClosed := false
			loadConfig = func() (config.Config, error) { return config.Config{}, nil }
			newLogger = func(config.Config) (*slog.Logger, func() error, error) {
				return slog.New(slog.NewTextHandler(io.Discard, nil)), func() error {
					loggerClosed = true
					return nil
				}, nil
			}
			newApp = func(config.Config, *slog.Logger) migrateApp { return tc.app }

			var stdout, stderr bytes.Buffer
			code := runMain(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr=%q)", code, tc.wantCode, stderr.String())
			}
			if !loggerClosed {
				t.Fatal("expected closeLogger defer to run before returning")
			}
			if tc.wantStdout != "" && stdout.String() != tc.wantStdout {
				t.Fatalf("stdout = %q, want %q", stdout.String(), tc.wantStdout)
			}
		})
	}

	t.Run("invalid flag returns 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runMain([]string{"-unknown-flag"}, &stdout, &stderr); code != 2 {
			t.Fatalf("invalid flag code = %d, want 2", code)
		}
	})

	t.Run("config load failure returns 1", func(t *testing.T) {
		loadConfig = func() (config.Config, error) { return config.Config{}, errors.New("bad config") }
		var stdout, stderr bytes.Buffer
		if code := runMain(nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "load config failed") {
			t.Fatalf("config error code=%d stderr=%q", code, stderr.String())
		}
	})
}
