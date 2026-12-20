package gatewayrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	databaseinfra "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testGatewayRepoSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func openGatewayTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestUpsertGatewayConfigLifecycleAndNetworkNameConsistency(t *testing.T) {
	t.Parallel()
	database := openGatewayTestDB(t)
	ctx := context.Background()

	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-gw-1', 'Gateway Project', 'proj-gw-1')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-gw-1', 'Traefik', 'traefik', 'gateway', 'proj-gw-1')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-base', 'app-gw-1', 'v1', 'unpublished')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-http', 'app-gw-1', 'v1 (http)', 'unpublished')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-dns', 'app-gw-1', 'v1 (dns)', 'unpublished')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-both', 'app-gw-1', 'v1 (http-dns)', 'unpublished')`,
		`INSERT INTO environment (id, project_id, code, platform, workspace_root, target_revision, gateway_application_id) VALUES ('env-gw-1', 'proj-gw-1', 'default', 'linux', '/srv/orbit', 1, 'app-gw-1')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status, runtime_directory, runtime_target_revision) VALUES ('svc-stopped', 'proj-gw-1', 'app-gw-1', 'ver-base', 'traefik-old', 'stopped', '/srv/old', 1)`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status, runtime_directory, runtime_target_revision) VALUES ('svc-running', 'proj-gw-1', 'app-gw-1', 'ver-base', 'traefik-default', 'running', '/srv/active', 3)`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database, testGatewayRepoSecretKey)
	if _, err := store.GatewayConfig(ctx, "app-gw-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing GatewayConfig error = %v, want ErrNotFound", err)
	}
	if _, err := store.GatewayConfigByProject(ctx, "proj-gw-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing GatewayConfigByProject error = %v, want ErrNotFound", err)
	}

	createdAt := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	initial := model.GatewayConfig{
		ApplicationId:           "app-gw-1",
		RestApiUrl:              "http://traefik:8080",
		RestApiHostUrl:          "http://127.0.0.1:8080",
		RestReadyTimeoutSeconds: 20,
		InternalDomain:          "internal.test",
		ExternalDomain:          "public.test",
		DefaultEntrypoint:       "web",
		TLSMode:                 "none",
		CreatedAt:               createdAt,
		UpdatedAt:               createdAt,
	}
	if err := store.UpsertGatewayConfig(ctx, initial); err != nil {
		t.Fatalf("initial UpsertGatewayConfig() error = %v", err)
	}

	if err := store.ReplaceGatewayVersionBindings(ctx, "app-gw-1", []model.GatewayVersionBinding{
		{Profile: "http-dns", VersionId: "ver-both"},
		{Profile: "dns", VersionId: "ver-dns"},
		{Profile: "base", VersionId: "ver-base"},
		{Profile: "http", VersionId: "ver-http"},
	}); err != nil {
		t.Fatalf("ReplaceGatewayVersionBindings() error = %v", err)
	}

	loadedByApp, err := store.GatewayConfig(ctx, "app-gw-1")
	if err != nil {
		t.Fatalf("GatewayConfig() error = %v", err)
	}
	loadedByProject, err := store.GatewayConfigByProject(ctx, "proj-gw-1")
	if err != nil {
		t.Fatalf("GatewayConfigByProject() error = %v", err)
	}
	for _, cfg := range []model.GatewayConfig{loadedByApp, loadedByProject} {
		if cfg.NetworkName != model.GatewayNetworkName() {
			t.Fatalf("NetworkName = %q, want %q", cfg.NetworkName, model.GatewayNetworkName())
		}
		if cfg.RuntimeServiceCode != "traefik-default" || cfg.RuntimeDirectory != "/srv/active" || cfg.RuntimeTargetRevision != 3 {
			t.Fatalf("runtime service projection = %+v", cfg)
		}
		if len(cfg.VersionBindings) != 4 ||
			cfg.VersionBindings[0].Profile != "base" ||
			cfg.VersionBindings[1].Profile != "http" ||
			cfg.VersionBindings[2].Profile != "dns" ||
			cfg.VersionBindings[3].Profile != "http-dns" {
			t.Fatalf("ordered version bindings = %+v", cfg.VersionBindings)
		}
	}

	updated := initial
	updated.InternalDomain = "updated.test"
	updated.TLSMode = "tls"
	updated.AcmeProfile = "dns"
	updated.AcmeEmail = "ops@updated.test"
	updated.DNSApiToken = "token-123"
	if err := store.UpsertGatewayConfig(ctx, updated); err != nil {
		t.Fatalf("update UpsertGatewayConfig() error = %v", err)
	}
	afterUpdate, err := store.GatewayConfig(ctx, "app-gw-1")
	if err != nil {
		t.Fatalf("GatewayConfig() after update error = %v", err)
	}
	if afterUpdate.InternalDomain != "updated.test" || afterUpdate.TLSMode != "tls" || afterUpdate.AcmeProfile != "dns" || afterUpdate.DNSApiToken != "token-123" {
		t.Fatalf("updated config = %+v", afterUpdate)
	}
	if !afterUpdate.CreatedAt.Equal(createdAt) {
		t.Fatalf("CreatedAt changed on update: got %v, want %v", afterUpdate.CreatedAt, createdAt)
	}

	if _, err := database.ExecContext(ctx, `
		CREATE TRIGGER fail_gw_binding_dns BEFORE INSERT ON gateway_acme_profile_version
		WHEN NEW.profile = 'dns'
		BEGIN SELECT RAISE(ABORT, 'forced binding failure'); END;
	`); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceGatewayVersionBindings(ctx, "app-gw-1", []model.GatewayVersionBinding{
		{Profile: "base", VersionId: "ver-http"},
		{Profile: "dns", VersionId: "ver-dns"},
	}); err == nil {
		t.Fatal("expected ReplaceGatewayVersionBindings to fail on dns trigger")
	}
	afterFailedReplace, err := store.GatewayConfig(ctx, "app-gw-1")
	if err != nil {
		t.Fatalf("GatewayConfig() after failed replace error = %v", err)
	}
	if len(afterFailedReplace.VersionBindings) != 4 || afterFailedReplace.VersionBindings[0].VersionId != "ver-base" {
		t.Fatalf("version bindings were not rolled back: %+v", afterFailedReplace.VersionBindings)
	}
	if _, err := database.ExecContext(ctx, `DROP TRIGGER fail_gw_binding_dns`); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteGatewayConfig(ctx, "app-gw-1"); err != nil {
		t.Fatalf("DeleteGatewayConfig() error = %v", err)
	}
	if _, err := store.GatewayConfig(ctx, "app-gw-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("GatewayConfig() after delete error = %v, want ErrNotFound", err)
	}
}

func TestGatewayRepositoryEncryptsDNSApiTokenAndRejectsPlaintext(t *testing.T) {
	ctx := context.Background()
	database := openGatewayTestDB(t)
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-enc', 'Enc', 'enc')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-enc', 'GW', 'gw', 'gateway', 'proj-enc')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database, testGatewayRepoSecretKey)
	const secret = "cf-secret-dns-token"
	cfg := model.GatewayConfig{
		ApplicationId:           "app-enc",
		RestApiUrl:              "http://traefik:8080",
		RestApiHostUrl:          "http://127.0.0.1:8080",
		RestReadyTimeoutSeconds: 20,
		InternalDomain:          "internal.test",
		DefaultEntrypoint:       "web",
		TLSMode:                 "none",
		AcmeProfile:             "dns",
		AcmeEmail:               "ops@example.test",
		DNSApiToken:             secret,
	}
	if err := store.UpsertGatewayConfig(ctx, cfg); err != nil {
		t.Fatalf("UpsertGatewayConfig failed: %v", err)
	}
	var raw string
	if err := database.QueryRowContext(ctx, `SELECT dns_api_token FROM gateway_config WHERE application_id = 'app-enc'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == secret || !security.IsFernetToken(raw) {
		t.Fatalf("stored dns_api_token was not Fernet encrypted: %q", raw)
	}
	loaded, err := store.GatewayConfig(ctx, "app-enc")
	if err != nil {
		t.Fatalf("GatewayConfig failed: %v", err)
	}
	if loaded.DNSApiToken != secret {
		t.Fatalf("loaded DNSApiToken = %q, want %q", loaded.DNSApiToken, secret)
	}
	encoded, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "DNSApiToken") {
		t.Fatalf("GatewayConfig JSON leaked DNSApiToken: %s", encoded)
	}

	if _, err := database.ExecContext(ctx, `UPDATE gateway_config SET dns_api_token = 'legacy-plaintext' WHERE application_id = 'app-enc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GatewayConfig(ctx, "app-enc"); err == nil {
		t.Fatal("expected strict decrypt error for plaintext dns_api_token")
	}
}
