package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/config"
)

const (
	backfillTestKeyA = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	backfillTestKeyB = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB="
)

func TestBackfillEncryptedSecretsEncryptsIdempotentlyAndStripsOptions(t *testing.T) {
	ctx := context.Background()
	database, err := Open(config.DatabaseConfig{
		Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "backfill.db")),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	seedBackfillFixtures(t, database, "cf-plain-token", "-----BEGIN PRIVATE KEY-----\nroute-key\n-----END PRIVATE KEY-----", `{"force_recreate":true,"gateway_config":{"ApplicationId":"app-gw","InternalDomain":"internal.test","DNSApiToken":"cf-legacy-snapshot"}}`)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := BackfillEncryptedSecrets(ctx, database, backfillTestKeyA, logger); err != nil {
		t.Fatalf("first backfill failed: %v", err)
	}

	var storedToken, storedKey, storedOpts string
	if err := database.QueryRow("SELECT api_token FROM project_dns_config WHERE project_id = 'proj-1'").Scan(&storedToken); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT cert_key FROM route WHERE id = 'route-1'").Scan(&storedKey); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT options_json FROM deployment WHERE id = 'dep-1'").Scan(&storedOpts); err != nil {
		t.Fatal(err)
	}

	if storedToken == "cf-plain-token" || !security.IsFernetToken(storedToken) {
		t.Fatalf("project_dns_config.api_token was not encrypted: %q", storedToken)
	}
	if plain, err := security.DecryptString(backfillTestKeyA, storedToken); err != nil || plain != "cf-plain-token" {
		t.Fatalf("decrypt dns token = %q, %v", plain, err)
	}
	if storedKey == "-----BEGIN PRIVATE KEY-----\nroute-key\n-----END PRIVATE KEY-----" || !security.IsFernetToken(storedKey) {
		t.Fatalf("route.cert_key was not encrypted: %q", storedKey)
	}
	if plain, err := security.DecryptString(backfillTestKeyA, storedKey); err != nil || plain != "-----BEGIN PRIVATE KEY-----\nroute-key\n-----END PRIVATE KEY-----" {
		t.Fatalf("decrypt route cert_key = %q, %v", plain, err)
	}
	if strings.Contains(storedOpts, "DNSApiToken") || strings.Contains(storedOpts, "cf-legacy-snapshot") {
		t.Fatalf("deployment.options_json still contains DNSApiToken: %s", storedOpts)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(storedOpts), &parsed); err != nil {
		t.Fatalf("options_json invalid after strip: %v", err)
	}
	if gw, ok := parsed["gateway_config"].(map[string]any); !ok || gw["InternalDomain"] != "internal.test" {
		t.Fatalf("options_json lost unrelated gateway_config fields: %s", storedOpts)
	}

	// Re-run must be strictly idempotent (ciphertext unchanged).
	if err := BackfillEncryptedSecrets(ctx, database, backfillTestKeyA, logger); err != nil {
		t.Fatalf("second backfill failed: %v", err)
	}
	var tokenAfter, keyAfter string
	if err := database.QueryRow("SELECT api_token FROM project_dns_config WHERE project_id = 'proj-1'").Scan(&tokenAfter); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT cert_key FROM route WHERE id = 'route-1'").Scan(&keyAfter); err != nil {
		t.Fatal(err)
	}
	if tokenAfter != storedToken || keyAfter != storedKey {
		t.Fatalf("second backfill re-encrypted existing ciphertext")
	}
}

func TestBackfillEncryptedSecretsFailsFastOnWrongKey(t *testing.T) {
	ctx := context.Background()
	database, err := Open(config.DatabaseConfig{
		Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "backfill-wrong-key.db")),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	encryptedToken, err := security.EncryptString(backfillTestKeyA, "cf-secret")
	if err != nil {
		t.Fatal(err)
	}
	encryptedKey, err := security.EncryptString(backfillTestKeyA, "route-secret-key")
	if err != nil {
		t.Fatal(err)
	}
	seedBackfillFixtures(t, database, encryptedToken, encryptedKey, `{"gateway_config":{"InternalDomain":"internal.test","DNSApiToken":"cf-legacy"}}`)

	err = BackfillEncryptedSecrets(ctx, database, backfillTestKeyB, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("expected wrong key backfill to fail fast")
	}
	if !strings.Contains(err.Error(), "cannot be decrypted") {
		t.Fatalf("unexpected error: %v", err)
	}

	// Ensure transaction rolled back: stored values untouched.
	var storedToken, storedOpts string
	if err := database.QueryRow("SELECT api_token FROM project_dns_config WHERE project_id = 'proj-1'").Scan(&storedToken); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT options_json FROM deployment WHERE id = 'dep-1'").Scan(&storedOpts); err != nil {
		t.Fatal(err)
	}
	if storedToken != encryptedToken {
		t.Fatalf("project_dns_config.api_token changed after failed backfill")
	}
	if !strings.Contains(storedOpts, "DNSApiToken") {
		t.Fatalf("deployment.options_json modified despite rolled-back backfill")
	}
}

func seedBackfillFixtures(t *testing.T, database *sql.DB, token, certKey, optionsJSON string) {
	t.Helper()
	statements := []struct {
		query string
		args  []any
	}{
		{"INSERT INTO project (id, name, code, is_active) VALUES ('proj-1', 'Demo', 'demo', 1)", nil},
		{"INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-gw', 'Gateway', 'gateway', 'gateway', 'proj-1')", nil},
		{"INSERT INTO gateway_config (application_id, rest_api_url, rest_api_host_url, internal_domain) VALUES ('app-gw', 'http://traefik:8080', 'http://127.0.0.1:8080', 'internal.test')", nil},
		{"INSERT INTO project_dns_config (project_id, provider, api_token) VALUES ('proj-1', 'cloudflare', ?)", []any{token}},
		{"INSERT INTO route (id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_key, cert_type, project_id) VALUES ('route-1', 'Route', 'http', 'app.test', '/', 'http://svc:8080', 1, 1, ?, 'custom', 'proj-1')", []any{certKey}},
		{"INSERT INTO deployment (id, application_id, application_name, operation_type, trigger_type, status, is_rollback, project_id, options_json) VALUES ('dep-1', 'app-gw', 'Gateway', 'deploy', 'manual', 'ran_to_completion', 0, 'proj-1', ?)", []any{optionsJSON}},
	}
	for _, stmt := range statements {
		if _, err := database.Exec(stmt.query, stmt.args...); err != nil {
			t.Fatalf("seed %s: %v", stmt.query, err)
		}
	}
}
