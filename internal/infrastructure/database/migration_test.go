package db

import (
	"database/sql"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"
	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	migrationfiles "github.com/leoninew/pomelo-orbit/sql"
)

const (
	seededGatewayApplicationId = "01M10RRA8F863EJ2N9TC3Z2EC1"
	seededGatewayBaseVersionId = "01M10RRA8F863EJ2N9TDN9JSBW"
	seededGatewayBaseComponent = "01M10RRA8F863EJ2N9TN8CWTEY"
)

func TestDatabaseMigrationFilesAlign(t *testing.T) {
	t.Helper()

	migrationsByDriver := map[string]map[string]map[string]struct{}{
		config.DatabaseDriverSQLite:   migrationDirections(t, config.DatabaseDriverSQLite),
		config.DatabaseDriverMySQL:    migrationDirections(t, config.DatabaseDriverMySQL),
		config.DatabaseDriverPostgres: migrationDirections(t, config.DatabaseDriverPostgres),
	}
	for driver, migrations := range migrationsByDriver {
		for migration, directions := range migrations {
			for otherDriver, otherMigrations := range migrationsByDriver {
				if _, ok := otherMigrations[migration]; !ok {
					t.Errorf("%s is missing %s migration %s", otherDriver, driver, migration)
				}
			}
			assertMigrationDirections(t, driver, migration, directions)
		}
	}
}

func migrationDirections(t *testing.T, driver string) map[string]map[string]struct{} {
	t.Helper()

	entries, err := fs.ReadDir(migrationfiles.Files, path.Join(migrationsRoot, driver))
	if err != nil {
		t.Fatalf("read %s migrations: %v", driver, err)
	}

	migrations := make(map[string]map[string]struct{}, len(entries)/2)
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("unexpected migration directory %s", entry.Name())
		}
		parts := strings.Split(entry.Name(), ".")
		if len(parts) != 3 || parts[2] != "sql" || !strings.Contains(parts[0], "_") {
			t.Fatalf("invalid migration file %s", entry.Name())
		}
		direction := parts[1]
		if direction != "up" && direction != "down" {
			t.Fatalf("invalid migration direction in %s", entry.Name())
		}
		if migrations[parts[0]] == nil {
			migrations[parts[0]] = make(map[string]struct{}, 2)
		}
		if _, exists := migrations[parts[0]][direction]; exists {
			t.Fatalf("duplicate %s migration %s", direction, parts[0])
		}
		migrations[parts[0]][direction] = struct{}{}
	}
	return migrations
}

func assertMigrationDirections(t *testing.T, driver, migration string, directions map[string]struct{}) {
	t.Helper()
	for _, direction := range []string{"up", "down"} {
		if _, ok := directions[direction]; !ok {
			t.Errorf("%s migration %s is missing %s", driver, migration, direction)
		}
	}
}

func openMemoryDb(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func TestMigrateUpSQLite(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("repeat migrate up: %v", err)
	}
}

func TestMigrateGatewayDomainsSQLite(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 48); err != nil {
		t.Fatalf("migrate to previous schema: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-domains', 'Project', 'project-domains')`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('gateway-domains', 'project-domains', 'Traefik', 'traefik', 'standard')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, rest_api_host_url, base_domain) VALUES ('gateway-domains', 'http://traefik:8080', 'http://127.0.0.1:8080', 'internal.example.test')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed previous schema: %v", err)
		}
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate gateway domains: %v", err)
	}
	var internalDomain, externalDomain string
	if err := database.QueryRow(`SELECT internal_domain, external_domain FROM gateway_config WHERE application_id = 'gateway-domains'`).Scan(&internalDomain, &externalDomain); err != nil {
		t.Fatalf("load gateway domains: %v", err)
	}
	if internalDomain != "internal.example.test" || externalDomain != "" {
		t.Fatalf("gateway domains = %q, %q", internalDomain, externalDomain)
	}
}

func TestMigrateUpSQLiteRemovesServiceInstanceAndEnvironmentState(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 42); err != nil {
		t.Fatalf("migrate to pre-removal schema: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('01MREMOVESERVICE0000000001', 'Removal test', 'removal-test')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('01MREMOVESERVICE0000000002', 'Application', 'application', 'standard', '01MREMOVESERVICE0000000001')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('01MREMOVESERVICE0000000003', '01MREMOVESERVICE0000000002', 'v1', 'unpublished')`,
		`INSERT INTO version_component (id, version_id, name, image, pull_policy) VALUES ('01MREMOVESERVICE0000000004', '01MREMOVESERVICE0000000003', 'web', 'nginx:latest', 'missing')`,
		`INSERT INTO service (id, project_id, application_id, instance_key, code, version_id, status) VALUES ('01MREMOVESERVICE0000000005', '01MREMOVESERVICE0000000001', '01MREMOVESERVICE0000000002', 'default', 'application-default', '01MREMOVESERVICE0000000003', 'stopped')`,
		`INSERT INTO service_component (id, service_id, source_version_component_id, component_name, status) VALUES ('01MREMOVESERVICE0000000006', '01MREMOVESERVICE0000000005', '01MREMOVESERVICE0000000004', 'web', 'active')`,
		`INSERT INTO environment (id, project_id, code, state, target_type, target_revision) VALUES ('01MREMOVESERVICE0000000007', '01MREMOVESERVICE0000000001', 'removal-test', 'active', 'local', 1)`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed pre-removal schema: %v", err)
		}
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate current schema: %v", err)
	}
	for _, tableColumn := range []struct {
		table  string
		column string
	}{
		{table: "service", column: "instance_key"},
		{table: "environment", column: "state"},
	} {
		var count int
		if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, tableColumn.table, tableColumn.column).Scan(&count); err != nil {
			t.Fatalf("inspect %s.%s: %v", tableColumn.table, tableColumn.column, err)
		}
		if count != 0 {
			t.Fatalf("%s still has %s", tableColumn.table, tableColumn.column)
		}
	}
	var code string
	if err := database.QueryRow(`SELECT code FROM service WHERE id = '01MREMOVESERVICE0000000005'`).Scan(&code); err != nil {
		t.Fatalf("load migrated Service: %v", err)
	}
	if code != "application-default" {
		t.Fatalf("migrated service code = %q", code)
	}
	var components int
	if err := database.QueryRow(`SELECT COUNT(*) FROM service_component WHERE service_id = '01MREMOVESERVICE0000000005'`).Scan(&components); err != nil {
		t.Fatalf("count migrated service components: %v", err)
	}
	if components != 1 {
		t.Fatalf("migrated service components = %d, want 1", components)
	}
	if _, err := database.Exec(`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('01MREMOVESERVICE0000000008', '01MREMOVESERVICE0000000001', '01MREMOVESERVICE0000000002', 'application-preview', '01MREMOVESERVICE0000000003', 'stopped')`); err != nil {
		t.Fatalf("create a second service for application: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('01MREMOVESERVICE0000000009', '01MREMOVESERVICE0000000001', '01MREMOVESERVICE0000000002', 'application-default', '01MREMOVESERVICE0000000003', 'stopped')`); err == nil {
		t.Fatal("duplicate project service code was accepted")
	}
}

func TestMigrateUpSQLiteRestrictsCrossDomainDeletes(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 44); err != nil {
		t.Fatalf("migrate to pre-restriction schema: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('app-1', 'project-1', 'Application', 'application', 'standard')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`,
		`INSERT INTO version_component (id, version_id, name, image, pull_policy) VALUES ('component-1', 'version-1', 'web', 'nginx:latest', 'missing')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, rest_ready_timeout_seconds, base_domain, default_entrypoint, tls_mode) VALUES ('app-1', 'http://127.0.0.1:8080', 20, 'example.test', 'web', 'none')`,
		`INSERT INTO gateway_acme_profile_version (application_id, profile, version_id) VALUES ('app-1', 'base', 'version-1')`,
		`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('service-1', 'project-1', 'app-1', 'application-default', 'version-1', 'stopped')`,
		`INSERT INTO service_component (id, service_id, source_version_component_id, component_name, status) VALUES ('service-component-1', 'service-1', 'component-1', 'web', 'active')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed pre-restriction schema: %v", err)
		}
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate current schema: %v", err)
	}
	var foreignKeys int
	if err := database.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("read foreign key enforcement: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign key enforcement=%d, want 1", foreignKeys)
	}
	for _, statement := range []string{
		`DELETE FROM application WHERE id = 'app-1'`,
		`DELETE FROM version WHERE id = 'version-1'`,
		`DELETE FROM version_component WHERE id = 'component-1'`,
	} {
		if _, err := database.Exec(statement); err == nil {
			t.Fatalf("cross-domain delete succeeded: %s", statement)
		}
	}
	for _, table := range []string{
		"application",
		"version",
		"version_component",
		"gateway_config",
		"gateway_acme_profile_version",
		"service",
		"service_component",
	} {
		var count int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("%s rows=%d, want 1", table, count)
		}
	}
}

func TestMigrateUpSQLiteAddsGatewayHostEndpointAndRemovesFactoryDashboardRoute(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 46); err != nil {
		t.Fatalf("migrate to pre-host-endpoint schema: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-47', 'Project', 'project-47')`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('gateway-47', 'project-47', 'Traefik', 'traefik', 'standard')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, rest_ready_timeout_seconds, base_domain, default_entrypoint, tls_mode) VALUES ('gateway-47', 'http://traefik:8080', 20, 'example.test', 'web', 'none')`,
		`INSERT INTO route (id, project_id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_type, acme_challenge) VALUES ('factory-route-47', 'project-47', 'traefik', 'http', 'traefik-dashboard.example.test', '/', 'http://traefik-traefik:8080', 0, 0, 'manual', 'http')`,
		`INSERT INTO route (id, project_id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_type, acme_challenge) VALUES ('user-route-47', 'project-47', 'traefik', 'http', 'traefik-dashboard.example.test', '/', 'http://user-proxy:8080', 0, 0, 'manual', 'http')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed pre-host-endpoint schema: %v", err)
		}
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate current schema: %v", err)
	}
	var hostEndpoint string
	if err := database.QueryRow(`SELECT rest_api_host_url FROM gateway_config WHERE application_id = 'gateway-47'`).Scan(&hostEndpoint); err != nil {
		t.Fatalf("load migrated Gateway host endpoint: %v", err)
	}
	if hostEndpoint != model.GatewayRestApiHostUrl {
		t.Fatalf("Gateway host endpoint = %q", hostEndpoint)
	}
	for routeId, want := range map[string]int{"factory-route-47": 0, "user-route-47": 1} {
		var count int
		if err := database.QueryRow(`SELECT COUNT(*) FROM route WHERE id = ?`, routeId).Scan(&count); err != nil {
			t.Fatalf("count migrated route %s: %v", routeId, err)
		}
		if count != want {
			t.Fatalf("migrated route %s count = %d, want %d", routeId, count, want)
		}
	}
}

func TestMigrateUpSQLiteSeedsExportedData(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	for table, want := range map[string]int{
		"application":                  0,
		"gateway_config":               0,
		"user":                         1,
		"project":                      1,
		"permission":                   9,
		"role":                         1,
		"pipeline":                     3,
		"pipeline_stage":               7,
		"pipeline_stage_reference":     6,
		"route":                        0,
		"service":                      0,
		"service_component":            0,
		"version":                      0,
		"version_component":            0,
		"version_component_endpoint":   0,
		"version_component_mount":      0,
		"gateway_acme_profile_version": 0,
		"environment":                  0,
	} {
		var got int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&got); err != nil {
			t.Fatalf("count %s rows: %v", table, err)
		}
		if got != want {
			t.Fatalf("%s rows=%d, want %d", table, got, want)
		}
	}

	rows, err := database.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatalf("run foreign key check: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close foreign key check: %v", err)
		}
	}()
	if rows.Next() {
		t.Fatal("foreign key check found violations")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate foreign key check: %v", err)
	}
}

func TestMigrateUpSQLiteDropsGatewayConfigComponentName(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 39); err != nil {
		t.Fatalf("migrate to environment schema: %v", err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('gateway_config') WHERE name = 'traefik_component_name'`).Scan(&count); err != nil {
		t.Fatalf("inspect gateway_config before drop: %v", err)
	}
	if count != 1 {
		t.Fatalf("traefik_component_name columns=%d, want 1 before 000040", count)
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate remaining: %v", err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('gateway_config') WHERE name = 'traefik_component_name'`).Scan(&count); err != nil {
		t.Fatalf("inspect gateway_config after drop: %v", err)
	}
	if count != 0 {
		t.Fatal("gateway_config still has traefik_component_name")
	}
}

func TestMigrateToSQLiteReplacesHistoricalGatewaySeed(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 36); err != nil {
		t.Fatalf("migrate to runtime schema: %v", err)
	}

	for _, statement := range []string{
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('01M01MP0950ECGK2DS1FWYNC0B', 'Legacy Traefik', 'traefik', 'gateway', '01KRRKK0K3T519ZQZES3M4QA9Z')`,
		`INSERT INTO version (id, application_id, label, status, component_summary) VALUES ('01M01MP0950ECGK2DS1J4N4P50', '01M01MP0950ECGK2DS1FWYNC0B', 'traefik:3.6', 'unpublished', 'traefik')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, base_domain, default_entrypoint, tls_mode) VALUES ('01M01MP0950ECGK2DS1FWYNC0B', 'http://localhost:8080', 'lvh.me', 'web', 'none')`,
		`INSERT INTO version_component (id, version_id, name, image, pull_policy) VALUES ('01M01MP096R73Z3MG28P91CSPN', '01M01MP0950ECGK2DS1J4N4P50', 'traefik', 'traefik:3.6', 'missing')`,
		`INSERT INTO service (id, application_id, instance_key, code, version_id, status) VALUES ('01M01RHDXW3ZXC7YKNT54RWM1M', '01M01MP0950ECGK2DS1FWYNC0B', 'default', 'traefik-default', '01M01MP0950ECGK2DS1J4N4P50', 'stopped')`,
		`INSERT INTO service_component (id, service_id, source_version_component_id, component_name, status) VALUES ('01M01RHDXW3ZXC7YKNT8GDNQNB', '01M01RHDXW3ZXC7YKNT54RWM1M', '01M01MP096R73Z3MG28P91CSPN', 'traefik', 'active')`,
		`INSERT INTO route (id, name, protocol, domain, path_prefix, target_url, enabled, https_enabled, cert_type, acme_challenge, project_id) VALUES ('01M01ZNW6CPQCB7P5PN669HWJ9', 'traefik', 'http', 'traefik-dashboard.lvh.me', '/', 'http://traefik-traefik:8080', 1, 0, 'manual', 'http', '01KRRKK0K3T519ZQZES3M4QA9Z')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed historical Gateway fixture: %v", err)
		}
	}
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 37); err != nil {
		t.Fatalf("migrate Gateway seed: %v", err)
	}

	for table, id := range map[string]string{
		"application": "01M01MP0950ECGK2DS1FWYNC0B",
		"route":       "01M01ZNW6CPQCB7P5PN669HWJ9",
	} {
		var count int
		if err := database.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&count); err != nil {
			t.Fatalf("count historical %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("historical %s seed was not removed", table)
		}
	}
	var versions, bindings int
	if err := database.QueryRow(`SELECT COUNT(*) FROM version WHERE application_id = ?`, seededGatewayApplicationId).Scan(&versions); err != nil {
		t.Fatalf("count replacement Gateway Versions: %v", err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM gateway_acme_profile_version WHERE application_id = ?`, seededGatewayApplicationId).Scan(&bindings); err != nil {
		t.Fatalf("count replacement Gateway bindings: %v", err)
	}
	if versions != 0 || bindings != 0 {
		t.Fatalf("replacement Gateway topology: Versions=%d bindings=%d", versions, bindings)
	}
}

func TestMigrateToSQLiteAdoptsLegacyGatewayEnvironment(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 38); err != nil {
		t.Fatalf("migrate to develop baseline: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('01M2LEGACYGATEWAY0000000001', 'Traefik', 'traefik', 'standard', '01KRRKK0K3T519ZQZES3M4QA9Z')`,
		`INSERT INTO version (id, application_id, label, status, component_summary) VALUES ('01M2LEGACYGATEWAY0000000002', '01M2LEGACYGATEWAY0000000001', 'traefik:3.6', 'unpublished', 'traefik')`,
		`INSERT INTO gateway_config (application_id, traefik_component_name, rest_api_url, rest_ready_timeout_seconds, base_domain, default_entrypoint, tls_mode, acme_profile, acme_email, dns_api_token) VALUES ('01M2LEGACYGATEWAY0000000001', 'traefik', 'http://localhost:8080', 20, 'lvh.me', 'web', 'none', '', '', '')`,
		`INSERT INTO service (id, application_id, instance_key, code, version_id, status) VALUES ('01M2LEGACYGATEWAY0000000003', '01M2LEGACYGATEWAY0000000001', 'default', 'traefik-default', '01M2LEGACYGATEWAY0000000002', 'stopped')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed develop Gateway fixture: %v", err)
		}
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate current schema: %v", err)
	}
	var platform, gatewayApplicationId string
	var workspaceRoot sql.NullString
	var environmentId string
	if err := database.QueryRow(`SELECT id, platform, workspace_root, gateway_application_id FROM environment WHERE project_id = '01KRRKK0K3T519ZQZES3M4QA9Z'`).Scan(&environmentId, &platform, &workspaceRoot, &gatewayApplicationId); err != nil {
		t.Fatalf("load adopted environment: %v", err)
	}
	if platform != model.EnvironmentPlatformLinux || workspaceRoot.Valid || gatewayApplicationId != "01M2LEGACYGATEWAY0000000001" {
		t.Fatalf("adopted environment = platform:%q workspace:%v gateway:%q", platform, workspaceRoot, gatewayApplicationId)
	}
	var targetType string
	var localNodeId sql.NullString
	if err := database.QueryRow(`SELECT target_type, local_node_id FROM environment_access WHERE environment_id = ?`, environmentId).Scan(&targetType, &localNodeId); err != nil {
		t.Fatalf("load adopted environment access: %v", err)
	}
	if targetType != model.EnvironmentTargetTypeLocal || localNodeId.Valid {
		t.Fatalf("adopted environment access = target_type:%q local_node_id:%v", targetType, localNodeId)
	}
}

func TestSQLiteSystemSeedIdsAreULIDs(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	for _, table := range []string{
		"user",
		"project",
		"permission",
		"role",
		"pipeline",
		"pipeline_stage",
		"pipeline_stage_reference",
	} {
		rows, err := database.Query("SELECT id FROM " + table)
		if err != nil {
			t.Fatalf("list %s Ids: %v", table, err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				t.Fatalf("scan %s Id: %v", table, err)
			}
			if _, err := ulid.ParseStrict(id); err != nil {
				_ = rows.Close()
				t.Fatalf("%s has non-ULID Id %q: %v", table, id, err)
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			t.Fatalf("iterate %s Ids: %v", table, err)
		}
		if err := rows.Close(); err != nil {
			t.Fatalf("close %s Ids: %v", table, err)
		}
	}
}

func TestMigrateUpSQLiteAllowsMultipleActivePipelineRunsForRepository(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	for _, id := range []string{"run-1", "run-2"} {
		if _, err := database.Exec(`
            INSERT INTO pipeline_run (
                id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name,
                pipeline_version, trigger, repository_ref, variables_snapshot, status
            ) VALUES (?, 'repository-1', 'Repository', 'snapshot-1', 'pipeline-1', 'Pipeline', 1, 'manual', 'main', '[]', 'waiting_to_run')
        `, id); err != nil {
			t.Fatalf("insert active pipeline run %s: %v", id, err)
		}
	}
}

func TestMigrateUpSQLiteAllowsMultipleActiveDeploymentsForService(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	for _, id := range []string{"deployment-1", "deployment-2"} {
		if _, err := database.Exec(`
            INSERT INTO deployment (
                id, application_name, operation_type, trigger_type, status, is_rollback, service_id
            ) VALUES (?, 'Application', 'deploy', 'manual', 'waiting_to_run', 0, 'service-1')
        `, id); err != nil {
			t.Fatalf("insert active deployment %s: %v", id, err)
		}
	}
}

func TestMigrateUpSQLitePreservesFrozenStageReferenceAfterTemplateDeletion(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	if _, err := database.Exec(`
        INSERT INTO pipeline_stage (id, project_id, kind, name, image, script, description, version)
        VALUES ('stage-template', 'project-1', 'template', 'build', 'golang:1.24', 'go build ./...', '', 1)
    `); err != nil {
		t.Fatalf("insert template stage: %v", err)
	}
	if _, err := database.Exec(`
        INSERT INTO pipeline (id, project_id, kind, name, description, variable_declarations, version)
        VALUES ('template-pipeline', 'project-1', 'template', 'pipeline', '', '[]', 1)
    `); err != nil {
		t.Fatalf("insert template pipeline: %v", err)
	}
	if _, err := database.Exec(`
        INSERT INTO pipeline_stage_reference (
            id, pipeline_id, source_template_stage_id, source_template_stage_name,
            source_template_stage_version, source_template_stage_description,
            name, image, script, description, depends_on, sort_order
        ) VALUES (
			'reference-1', 'template-pipeline', 'stage-template', 'build', 1, '',
            'build', 'golang:1.24', 'go build ./...', '', '[]', 0
        )
    `); err != nil {
		t.Fatalf("insert stage reference: %v", err)
	}
	if _, err := database.Exec(`
        DELETE FROM pipeline_stage WHERE id = 'stage-template'
    `); err != nil {
		t.Fatalf("delete template stage: %v", err)
	}
	var references int
	if err := database.QueryRow("SELECT COUNT(*) FROM pipeline_stage_reference WHERE id = 'reference-1'").Scan(&references); err != nil {
		t.Fatalf("count stage references: %v", err)
	}
	if references != 1 {
		t.Fatal("template stage deletion must not remove frozen references")
	}
}

func TestSQLiteSeedContainsExportedPipelineLibrary(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	for table, want := range map[string]int{
		"pipeline":                 3,
		"pipeline_stage":           7,
		"pipeline_stage_reference": 6,
	} {
		var got int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&got); err != nil {
			t.Fatalf("count %s rows: %v", table, err)
		}
		if got != want {
			t.Fatalf("%s rows=%d, want %d", table, got, want)
		}
	}
	for table := range map[string]struct{}{"pipeline": {}, "pipeline_stage": {}} {
		var projectOwnedTemplates int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table + " WHERE kind = 'template' AND project_id IS NOT NULL").Scan(&projectOwnedTemplates); err != nil {
			t.Fatalf("count project-owned template %s rows: %v", table, err)
		}
		if projectOwnedTemplates != 0 {
			t.Fatalf("project-owned template %s rows = %d, want 0", table, projectOwnedTemplates)
		}
	}
	var applicationPipelineProjectId sql.NullString
	if err := database.QueryRow("SELECT project_id FROM pipeline WHERE kind = 'application'").Scan(&applicationPipelineProjectId); err != nil {
		t.Fatalf("read application pipeline project: %v", err)
	}
	if !applicationPipelineProjectId.Valid {
		t.Fatal("application pipeline project_id is NULL")
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT version FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PD7JG1YW'", 3},
		{"SELECT version FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PF8M85XG'", 4},
		{"SELECT version FROM pipeline WHERE id = '01M391Y93NTCXQ6J8H34VBMJJR'", 13},
		{"SELECT version FROM pipeline WHERE id = '01M391Y93NTCXQ6J8H38DXEN8Q'", 2},
		{"SELECT source_template_stage_version FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PTZ4KKAB'", 3},
		{"SELECT source_template_stage_version FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PVB697C5'", 4},
		{"SELECT sort_order FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PD7JG1YW'", 1},
		{"SELECT sort_order FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PF8M85XG'", 2},
		{"SELECT sort_order FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PGA57NVR'", 3},
		{"SELECT sort_order FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PM30KXV1'", 4},
		{"SELECT sort_order FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PNFD2Q02'", 5},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PTZ4KKAB'", 1},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PVB697C5'", 2},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PX20TZ25'", 1},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09Q0AV391Y'", 2},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09Q43VEYT7'", 3},
		{"SELECT sort_order FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09Q4NAGD3M'", 4},
	} {
		var got int
		if err := database.QueryRow(check.query).Scan(&got); err != nil {
			t.Fatalf("read refreshed template seed: %v", err)
		}
		if got != check.want {
			t.Fatalf("seeded template value=%d, want %d", got, check.want)
		}
	}
}

func TestPipelineRunTargetMigrationPreservesExistingRuns(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.Exec(`CREATE TABLE pipeline_run (id TEXT PRIMARY KEY, status TEXT NOT NULL);
		INSERT INTO pipeline_run (id, status) VALUES ('existing', 'ran_to_completion')`); err != nil {
		t.Fatal(err)
	}
	migrationPath := path.Join(migrationsRoot, config.DatabaseDriverSQLite, "000048_pipeline_run_target.up.sql")
	migrationSQL, err := fs.ReadFile(migrationfiles.Files, migrationPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(migrationSQL)); err != nil {
		t.Fatalf("apply pipeline run target migration: %v", err)
	}
	var status string
	var environmentId, credentialId sql.NullString
	if err := database.QueryRow(`SELECT status, environment_id, ssh_credential_id FROM pipeline_run WHERE id = 'existing'`).Scan(
		&status, &environmentId, &credentialId,
	); err != nil || status != "ran_to_completion" || environmentId.Valid || credentialId.Valid {
		t.Fatalf("historical run after migration: status=%q env=%v credential=%v err=%v", status, environmentId, credentialId, err)
	}
	if _, err := database.Exec(`UPDATE pipeline_run SET environment_id = 'env', environment_target_type = 'ssh',
		environment_target_revision = 2, ssh_credential_id = 'key', ssh_credential_revision = 3 WHERE id = 'existing'`); err != nil {
		t.Fatal(err)
	}
	migrationPath = path.Join(migrationsRoot, config.DatabaseDriverSQLite, "000048_pipeline_run_target.down.sql")
	migrationSQL, err = fs.ReadFile(migrationfiles.Files, migrationPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(string(migrationSQL)); err != nil {
		t.Fatalf("rollback pipeline run target migration: %v", err)
	}
	if err := database.QueryRow(`SELECT status FROM pipeline_run WHERE id = 'existing'`).Scan(&status); err != nil || status != "ran_to_completion" {
		t.Fatalf("historical run after rollback: status=%q err=%v", status, err)
	}
}

func TestMigrateEnvironmentMultiAccessSQLite(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 66); err != nil {
		t.Fatalf("migrate to 66: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-local', 'Local Project', 'proj-local')`,
		`INSERT INTO project (id, name, code) VALUES ('proj-ssh', 'SSH Project', 'proj-ssh')`,
		`INSERT INTO environment (id, project_id, code, target_type, platform, workspace_root, target_revision, last_probe_revision, last_probe_status) VALUES ('env-local', 'proj-local', 'proj-local', 'local', NULL, 'C:\orbit', 2, 2, 'succeeded')`,
		`INSERT INTO environment (id, project_id, code, target_type, platform, host, port, username, workspace_root, host_key_fingerprint, host_identity_policy, target_revision, last_probe_revision, last_probe_status) VALUES ('env-ssh', 'proj-ssh', 'proj-ssh', 'ssh', 'linux', '192.0.2.10', 2222, 'deploy', '/srv/orbit', 'SHA256:abc123', 'stable', 3, 3, 'succeeded')`,
		`INSERT INTO environment_credential (id, environment_id, public_key, encrypted_private_key, revision) VALUES ('cred-ssh', 'env-ssh', 'ssh-ed25519 AAAA', 'enc-key', 2)`,
		`INSERT INTO deployment (id, project_id, application_name, operation_type, trigger_type, status, is_rollback, environment_id, environment_target_type, environment_target_revision, ssh_credential_id, ssh_credential_revision) VALUES ('dep-1', 'proj-ssh', 'App', 'deploy', 'manual', 'ran_to_completion', 0, 'env-ssh', 'ssh', 3, 'cred-ssh', 2)`,
		`INSERT INTO pipeline_run (id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref, variables_snapshot, status, environment_id, environment_target_type, environment_target_revision) VALUES ('run-1', 'proj-local', 'repo-1', 'Repo', 'snap-1', 'pipe-1', 'Pipe', 1, 'manual', 'main', '[]', 'ran_to_completion', 'env-local', 'local', 2)`,
		`INSERT INTO background_task (id, task_type, payload_json, status, attempts, max_attempts) VALUES ('task-1', 'deploy', '{}', 'pending', 0, 1)`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed v66 data: %v", err)
		}
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up to 67: %v", err)
	}

	var localPlatform, sshPlatform string
	if err := database.QueryRow(`SELECT platform FROM environment WHERE id = 'env-local'`).Scan(&localPlatform); err != nil || localPlatform != model.EnvironmentPlatformWindows {
		t.Fatalf("local environment platform = %q, err = %v", localPlatform, err)
	}
	if err := database.QueryRow(`SELECT platform FROM environment WHERE id = 'env-ssh'`).Scan(&sshPlatform); err != nil || sshPlatform != model.EnvironmentPlatformLinux {
		t.Fatalf("ssh environment platform = %q, err = %v", sshPlatform, err)
	}

	var localName, localType string
	var localSlot int64
	var localNodeId sql.NullString
	var localRev int64
	if err := database.QueryRow(`SELECT name, target_type, local_slot, local_node_id, revision FROM environment_access WHERE id = 'env-local'`).Scan(&localName, &localType, &localSlot, &localNodeId, &localRev); err != nil {
		t.Fatalf("load migrated local access: %v", err)
	}
	if localName != "Local" || localType != "local" || localSlot != 1 || localNodeId.Valid || localRev != 2 {
		t.Fatalf("migrated local access = name:%q type:%q slot:%d node:%v rev:%d", localName, localType, localSlot, localNodeId, localRev)
	}

	var sshHost, sshPolicy, sshCredAccessId string
	var sshPort int64
	if err := database.QueryRow(`SELECT host, port, host_identity_policy FROM environment_access WHERE id = 'env-ssh'`).Scan(&sshHost, &sshPort, &sshPolicy); err != nil {
		t.Fatalf("load migrated ssh access: %v", err)
	}
	if sshHost != "192.0.2.10" || sshPort != 2222 || sshPolicy != "stable" {
		t.Fatalf("migrated ssh access = host:%q port:%d policy:%q", sshHost, sshPort, sshPolicy)
	}
	if err := database.QueryRow(`SELECT access_id FROM environment_credential WHERE id = 'cred-ssh'`).Scan(&sshCredAccessId); err != nil || sshCredAccessId != "env-ssh" {
		t.Fatalf("migrated credential access_id = %q, err = %v", sshCredAccessId, err)
	}

	// Single-local constraint via local_slot while permitting multiple ssh accesses.
	if _, err := database.Exec(`INSERT INTO environment_access (id, environment_id, name, target_type, local_slot, local_node_id, revision) VALUES ('env-local-2', 'env-local', 'Local 2', 'local', 1, 'node-a', 1)`); err == nil {
		t.Fatal("expected unique constraint failure on second local access")
	}
	if _, err := database.Exec(`INSERT INTO environment_access (id, environment_id, name, target_type, host, port, username, revision) VALUES ('env-ssh-2', 'env-ssh', 'SSH LAN', 'ssh', '10.0.0.10', 22, 'deploy', 1)`); err != nil {
		t.Fatalf("expected second ssh access to succeed, got %v", err)
	}

	var depAccessId string
	var depAccessRev int64
	if err := database.QueryRow(`SELECT environment_access_id, environment_access_revision FROM deployment WHERE id = 'dep-1'`).Scan(&depAccessId, &depAccessRev); err != nil || depAccessId != "env-ssh" || depAccessRev != 3 {
		t.Fatalf("deployment snapshot backfill = %q/%d, err = %v", depAccessId, depAccessRev, err)
	}
	var runAccessId string
	var runAccessRev int64
	if err := database.QueryRow(`SELECT environment_access_id, environment_access_revision FROM pipeline_run WHERE id = 'run-1'`).Scan(&runAccessId, &runAccessRev); err != nil || runAccessId != "env-local" || runAccessRev != 2 {
		t.Fatalf("pipeline_run snapshot backfill = %q/%d, err = %v", runAccessId, runAccessRev, err)
	}
	var taskNodeId string
	if err := database.QueryRow(`SELECT target_node_id FROM background_task WHERE id = 'task-1'`).Scan(&taskNodeId); err != nil || taskNodeId != "" {
		t.Fatalf("background_task target_node_id = %q, err = %v", taskNodeId, err)
	}

	// Verify foreign key integrity, downgrade to 66, and re-upgrade to 67.
	rows, err := database.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatalf("foreign key check: %v", err)
	}
	if rows.Next() {
		_ = rows.Close()
		t.Fatal("foreign key check failed after 000067 up")
	}
	_ = rows.Close()

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 66); err != nil {
		t.Fatalf("migrate down to 66: %v", err)
	}
	var restoredType, restoredHost, restoredCredEnvId string
	if err := database.QueryRow(`SELECT target_type, host FROM environment WHERE id = 'env-ssh'`).Scan(&restoredType, &restoredHost); err != nil || restoredType != "ssh" || restoredHost != "192.0.2.10" {
		t.Fatalf("restored ssh environment = %q/%q, err = %v", restoredType, restoredHost, err)
	}
	if err := database.QueryRow(`SELECT environment_id FROM environment_credential WHERE id = 'cred-ssh'`).Scan(&restoredCredEnvId); err != nil || restoredCredEnvId != "env-ssh" {
		t.Fatalf("restored credential environment_id = %q, err = %v", restoredCredEnvId, err)
	}
	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("re-migrate up to 67: %v", err)
	}
}

func TestGitCloneLockCleanupMigrationUpdatesDefaultAndPreservesCustomScripts(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 68); err != nil {
		t.Fatalf("migrate to 68: %v", err)
	}
	const customScript = "set -e\necho custom-clone"
	if _, err := database.Exec(`INSERT INTO pipeline_stage (id, project_id, kind, pipeline_id, name, image, script, description, source_template_stage_id, source_template_stage_name, source_template_stage_version, source_template_stage_description, artifacts, depends_on, sort_order)
		VALUES ('custom-clone-stage', '01KRRKK0K3T519ZQZES3M4QA9Z', 'application', '01M391Y93NTCXQ6J8H38DXEN8Q', 'git clone custom', 'alpine/git', ?, 'Custom clone', '01M38WMQDCY38G5B09PD7JG1YW', 'git clone', 2, 'Clone source repository', '[]', '[]', 9)`, customScript); err != nil {
		t.Fatalf("insert custom stage: %v", err)
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up to 69: %v", err)
	}

	const lockCleanupSnippet = "find /workspace/.git -type f -name '*.lock' -exec rm -f {} +"
	for _, query := range []string{
		`SELECT script FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PD7JG1YW'`,
		`SELECT script FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PQ7QYWMA'`,
		`SELECT script FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PTZ4KKAB'`,
		`SELECT script FROM pipeline_stage_reference WHERE id = '01M38WMQDCY38G5B09PX20TZ25'`,
	} {
		var script string
		if err := database.QueryRow(query).Scan(&script); err != nil {
			t.Fatalf("query %s: %v", query, err)
		}
		if !strings.Contains(script, lockCleanupSnippet) {
			t.Fatalf("migrated script missing lock cleanup (%s): %q", query, script)
		}
	}

	var gotCustom string
	var gotCustomVersion int
	if err := database.QueryRow(`SELECT script, source_template_stage_version FROM pipeline_stage WHERE id = 'custom-clone-stage'`).Scan(&gotCustom, &gotCustomVersion); err != nil {
		t.Fatalf("query custom stage: %v", err)
	}
	if gotCustom != customScript || gotCustomVersion != 2 {
		t.Fatalf("custom stage was modified: script=%q version=%d", gotCustom, gotCustomVersion)
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 68); err != nil {
		t.Fatalf("migrate down to 68: %v", err)
	}
	var rolledBackScript string
	var rolledBackVersion int
	if err := database.QueryRow(`SELECT script, version FROM pipeline_stage WHERE id = '01M38WMQDCY38G5B09PD7JG1YW'`).Scan(&rolledBackScript, &rolledBackVersion); err != nil {
		t.Fatalf("query rolled back template: %v", err)
	}
	if strings.Contains(rolledBackScript, lockCleanupSnippet) || rolledBackVersion != 2 {
		t.Fatalf("rollback did not restore template: version=%d script=%q", rolledBackVersion, rolledBackScript)
	}
}

func TestMigrateProjectDNSConfigSQLite(t *testing.T) {
	database := openMemoryDb(t)
	if err := MigrateTo(database, config.DatabaseDriverSQLite, 75); err != nil {
		t.Fatalf("migrate to 75: %v", err)
	}
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-with-tok', 'With Token', 'with-tok')`,
		`INSERT INTO project (id, name, code) VALUES ('proj-no-tok', 'No Token', 'no-tok')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-with-tok', 'GW1', 'gw1', 'gateway', 'proj-with-tok')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-no-tok', 'GW2', 'gw2', 'gateway', 'proj-no-tok')`,
		`INSERT INTO environment (id, project_id, code, platform, target_revision, gateway_application_id) VALUES ('env-with-tok', 'proj-with-tok', 'with-tok', 'linux', 1, 'app-with-tok')`,
		`INSERT INTO environment (id, project_id, code, platform, target_revision, gateway_application_id) VALUES ('env-no-tok', 'proj-no-tok', 'no-tok', 'linux', 1, 'app-no-tok')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, rest_api_host_url, internal_domain, dns_api_token) VALUES ('app-with-tok', 'http://traefik:8080', 'http://127.0.0.1:8080', 'a.test', 'enc-token-value')`,
		`INSERT INTO gateway_config (application_id, rest_api_url, rest_api_host_url, internal_domain, dns_api_token) VALUES ('app-no-tok', 'http://traefik:8080', 'http://127.0.0.1:8080', 'b.test', '   ')`,
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed v75 fixture: %v", err)
		}
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate up to 76: %v", err)
	}
	var provider, token string
	if err := database.QueryRow(`SELECT provider, api_token FROM project_dns_config WHERE project_id = 'proj-with-tok'`).Scan(&provider, &token); err != nil || provider != "cloudflare" || token != "enc-token-value" {
		t.Fatalf("migrated project_dns_config = provider:%q token:%q err:%v", provider, token, err)
	}
	var emptyCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM project_dns_config WHERE project_id = 'proj-no-tok'`).Scan(&emptyCount); err != nil || emptyCount != 0 {
		t.Fatalf("expected blank gateway token not migrated, count=%d err=%v", emptyCount, err)
	}
	if _, err := database.Exec(`SELECT dns_api_token FROM gateway_config LIMIT 1`); err == nil {
		t.Fatal("expected gateway_config.dns_api_token column to be dropped")
	}

	if err := MigrateTo(database, config.DatabaseDriverSQLite, 75); err != nil {
		t.Fatalf("migrate down to 75: %v", err)
	}
	var restoredA, restoredB string
	if err := database.QueryRow(`SELECT dns_api_token FROM gateway_config WHERE application_id = 'app-with-tok'`).Scan(&restoredA); err != nil || restoredA != "enc-token-value" {
		t.Fatalf("restored gateway token A = %q, err=%v", restoredA, err)
	}
	if err := database.QueryRow(`SELECT dns_api_token FROM gateway_config WHERE application_id = 'app-no-tok'`).Scan(&restoredB); err != nil || restoredB != "" {
		t.Fatalf("restored gateway token B = %q, err=%v", restoredB, err)
	}
	if _, err := database.Exec(`SELECT project_id FROM project_dns_config LIMIT 1`); err == nil {
		t.Fatal("expected project_dns_config table to be dropped on downgrade")
	}

	if err := MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("re-migrate up to 76: %v", err)
	}
}
