package routerepo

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

const testRouteRepoSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestListRoutesBindsSearchAndPaginationForSQLite(t *testing.T) {
	t.Parallel()

	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	const projectId = "01KROUTEREPOSITORYTEST0001"
	if _, err := database.ExecContext(ctx, "INSERT INTO project (id, name, code) VALUES (?, ?, ?)", projectId, "Route Test", "route-test"); err != nil {
		t.Fatal(err)
	}

	repository := NewRepository(database, testRouteRepoSecretKey)
	for _, route := range []model.Route{
		{Id: "route-1", ProjectId: stringPtr(projectId), Name: "match alpha", Protocol: "http", Domain: "alpha.example.test", PathPrefix: "/", TargetUrl: "http://alpha.example.test", Enabled: true, CertType: "manual", AcmeChallenge: "http"},
		{Id: "route-2", ProjectId: stringPtr(projectId), Name: "match beta", Protocol: "http", Domain: "beta.example.test", PathPrefix: "/", TargetUrl: "http://beta.example.test", Enabled: false, CertType: "manual", AcmeChallenge: "http"},
		{Id: "route-3", ProjectId: stringPtr(projectId), Name: "other", Protocol: "http", Domain: "other.example.test", PathPrefix: "/", TargetUrl: "http://other.example.test", Enabled: true, CertType: "manual", AcmeChallenge: "http"},
	} {
		if err := repository.CreateRoute(ctx, route); err != nil {
			t.Fatal(err)
		}
	}

	all, err := repository.ListRoutes(ctx, projectId, 1, 2, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 3 || len(all.Items) != 2 || all.Items[0].Id != "route-3" || all.Items[1].Id != "route-2" {
		t.Fatalf("unfiltered routes = %+v, want first page of three routes", all)
	}

	enabledTrue, enabledFalse := true, false
	enabledOnly, err := repository.ListRoutes(ctx, projectId, 1, 10, "", &enabledTrue)
	if err != nil {
		t.Fatal(err)
	}
	if enabledOnly.Total != 2 || len(enabledOnly.Items) != 2 || enabledOnly.Items[0].Id != "route-3" || enabledOnly.Items[1].Id != "route-1" {
		t.Fatalf("enabled routes = %+v, want route-3 and route-1", enabledOnly)
	}

	disabledOnly, err := repository.ListRoutes(ctx, projectId, 1, 10, "", &enabledFalse)
	if err != nil {
		t.Fatal(err)
	}
	if disabledOnly.Total != 1 || len(disabledOnly.Items) != 1 || disabledOnly.Items[0].Id != "route-2" {
		t.Fatalf("disabled routes = %+v, want route-2", disabledOnly)
	}

	enabledMatch, err := repository.ListRoutes(ctx, projectId, 1, 10, "match", &enabledTrue)
	if err != nil {
		t.Fatal(err)
	}
	if enabledMatch.Total != 1 || len(enabledMatch.Items) != 1 || enabledMatch.Items[0].Id != "route-1" {
		t.Fatalf("enabled matching routes = %+v, want route-1", enabledMatch)
	}

	matched, err := repository.ListRoutes(ctx, projectId, 1, 10, "match", nil)
	if err != nil {
		t.Fatal(err)
	}
	if matched.Total != 2 || len(matched.Items) != 2 {
		t.Fatalf("matched routes = %+v, want two matching routes", matched)
	}

	secondPage, err := repository.ListRoutes(ctx, projectId, 2, 1, "match", nil)
	if err != nil {
		t.Fatal(err)
	}
	if secondPage.Total != 2 || len(secondPage.Items) != 1 || secondPage.Items[0].Id != "route-1" {
		t.Fatalf("second page = %+v, want route-1", secondPage)
	}

	if err := repository.CreateRoute(ctx, model.Route{
		Id: "route-strip", ProjectId: stringPtr(projectId), Name: "strip", Protocol: "http",
		Domain: "strip.example.test", PathPrefix: "/v1", StripPrefix: true,
		TargetUrl: "http://strip.example.test", Enabled: true, CertType: "manual", AcmeChallenge: "http",
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := repository.Route(ctx, projectId, "route-strip")
	if err != nil || !loaded.StripPrefix {
		t.Fatalf("loaded strip_prefix route = %+v err=%v", loaded, err)
	}
	loaded.StripPrefix = false
	if err := repository.UpdateRoute(ctx, projectId, loaded); err != nil {
		t.Fatal(err)
	}
	updated, err := repository.RouteView(ctx, projectId, "route-strip")
	if err != nil || updated.StripPrefix {
		t.Fatalf("updated strip_prefix route = %+v err=%v", updated, err)
	}
}

func stringPtr(value string) *string {
	return &value
}

func TestRouteViewsKeepCustomAndDeletedTargets(t *testing.T) {
	t.Parallel()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'API', 'api', 'standard', 'project-1')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-1', 'project-1', 'app-1', 'version-1', 'api-main', 'stopped')`,
		`INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-2', 'project-1', 'app-1', 'version-1', 'api-worker', 'stopped')`,
	} {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	store := NewRepository(database, testRouteRepoSecretKey)
	for _, route := range []model.Route{
		{Id: "route-1", ServiceId: stringPtr("service-1"), TargetUrl: "api-main/api/http8080"},
		{Id: "route-2", ServiceId: stringPtr("service-2"), TargetUrl: "api-worker/api/http8080"},
		{Id: "route-3", TargetUrl: "http://example.test:8080"},
	} {
		route.ProjectId, route.Name, route.Protocol = stringPtr("project-1"), route.Id, "http"
		route.Domain, route.PathPrefix, route.CertType, route.AcmeChallenge = route.Id+".test", "/", "manual", "http"
		if err := store.CreateRoute(ctx, route); err != nil {
			t.Fatal(err)
		}
	}
	checkViews := func(deleted bool) {
		t.Helper()
		page, err := store.ListRoutes(ctx, "project-1", 1, 10, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 3 || len(page.Items) != 3 {
			t.Fatalf("routes = %+v, want all three targets", page)
		}
		for _, item := range page.Items {
			view, err := store.RouteView(ctx, "project-1", item.Id)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []model.RouteView{item, view} {
				switch target.Id {
				case "route-1":
					if target.ServiceId == nil || *target.ServiceId != "service-1" || target.TargetUrl != "api-main/api/http8080" {
						t.Fatalf("managed target identity = %+v", target)
					}
					if deleted {
						if target.ServiceCode != nil {
							t.Fatalf("deleted service code = %q", *target.ServiceCode)
						}
					} else if target.ServiceCode == nil || *target.ServiceCode != "api-main" {
						t.Fatalf("main service target = %+v", target)
					}
				case "route-2":
					if target.ServiceCode == nil || *target.ServiceCode != "api-worker" {
						t.Fatalf("worker service target = %+v", target)
					}
				case "route-3":
					if target.ServiceId != nil || target.ServiceCode != nil || target.TargetUrl != "http://example.test:8080" {
						t.Fatalf("custom target = %+v", target)
					}
				}
			}
		}
	}
	checkViews(false)
	if _, err := database.ExecContext(ctx, `DELETE FROM service WHERE id = 'service-1'`); err != nil {
		t.Fatal(err)
	}
	checkViews(true)
	if _, err := store.RouteView(ctx, "other-project", "route-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("foreign project route view error = %v, want not found", err)
	}
}

func TestUpdateRouteSyncBaselineAndIfUnchanged(t *testing.T) {
	t.Parallel()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project', 'proj')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database, testRouteRepoSecretKey)
	if err := store.CreateRoute(ctx, model.Route{
		Id: "route-1", ProjectId: stringPtr("proj-1"), Name: "api", Protocol: "http",
		Domain: "old.example.test", PathPrefix: "/", TargetUrl: "http://app:8080",
		Enabled: true, CertType: "manual", AcmeChallenge: "http",
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Route(ctx, "proj-1", "route-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != 1 {
		t.Fatalf("initial Revision = %d, want 1", loaded.Revision)
	}

	syncedAt := time.Now().UTC().Truncate(time.Second)
	ok, err := store.UpdateRouteSyncBaseline(ctx, "proj-1", "route-1", loaded.Revision, "hash-1", syncedAt)
	if err != nil || !ok {
		t.Fatalf("UpdateRouteSyncBaseline ok=%v err=%v", ok, err)
	}
	afterBaseline, err := store.Route(ctx, "proj-1", "route-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterBaseline.SyncedConfigHash != "hash-1" || afterBaseline.SyncedAt == nil || afterBaseline.Revision != 1 || !afterBaseline.UpdatedAt.Equal(loaded.UpdatedAt) {
		t.Fatalf("afterBaseline = %+v", afterBaseline)
	}

	// Stale expectedRevision must not overwrite baseline.
	ok, err = store.UpdateRouteSyncBaseline(ctx, "proj-1", "route-1", loaded.Revision+1, "hash-stale", syncedAt)
	if err != nil || ok {
		t.Fatalf("stale UpdateRouteSyncBaseline ok=%v err=%v", ok, err)
	}

	// UpdateRouteIfUnchanged rejects domain mismatch and stale revision, accepts match and increments revision to 2.
	candidate := afterBaseline
	candidate.Domain = "new.example.test"
	ok, err = store.UpdateRouteIfUnchanged(ctx, "proj-1", candidate, "wrong.example.test", afterBaseline.Revision)
	if err != nil || ok {
		t.Fatalf("mismatched domain UpdateRouteIfUnchanged ok=%v err=%v", ok, err)
	}
	ok, err = store.UpdateRouteIfUnchanged(ctx, "proj-1", candidate, "old.example.test", afterBaseline.Revision+1)
	if err != nil || ok {
		t.Fatalf("stale revision UpdateRouteIfUnchanged ok=%v err=%v", ok, err)
	}
	ok, err = store.UpdateRouteIfUnchanged(ctx, "proj-1", candidate, "old.example.test", afterBaseline.Revision)
	if err != nil || !ok {
		t.Fatalf("matching UpdateRouteIfUnchanged ok=%v err=%v", ok, err)
	}
	afterCAS, err := store.Route(ctx, "proj-1", "route-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterCAS.Revision != 2 || afterCAS.Domain != "new.example.test" {
		t.Fatalf("afterCAS = %+v, want revision=2 domain=new.example.test", afterCAS)
	}

	// UpdateRoute increments revision to 3.
	afterCAS.PathPrefix = "/v2"
	if err := store.UpdateRoute(ctx, "proj-1", afterCAS); err != nil {
		t.Fatalf("UpdateRoute error = %v", err)
	}
	afterUpdate, err := store.Route(ctx, "proj-1", "route-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterUpdate.Revision != 3 || afterUpdate.PathPrefix != "/v2" {
		t.Fatalf("afterUpdate = %+v, want revision=3 path_prefix=/v2", afterUpdate)
	}
}

func TestRouteRepositoryEncryptsCertKeyAndRejectsPlaintext(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databaseinfra.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('proj-enc', 'Project', 'proj-enc')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database, testRouteRepoSecretKey)
	const secretKeyPEM = "-----BEGIN PRIVATE KEY-----\nroute-private-key\n-----END PRIVATE KEY-----"
	certKey := secretKeyPEM
	if err := store.CreateRoute(ctx, model.Route{
		Id: "route-enc", ProjectId: stringPtr("proj-enc"), Name: "secure", Protocol: "http",
		Domain: "secure.example.test", PathPrefix: "/", TargetUrl: "http://app:8080",
		Enabled: true, HTTPSEnabled: true, CertKey: &certKey, CertType: "custom", AcmeChallenge: "http",
	}); err != nil {
		t.Fatalf("CreateRoute failed: %v", err)
	}
	var raw string
	if err := database.QueryRowContext(ctx, `SELECT cert_key FROM route WHERE id = 'route-enc'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == secretKeyPEM || !security.IsFernetToken(raw) {
		t.Fatalf("stored cert_key was not Fernet encrypted: %q", raw)
	}
	loaded, err := store.Route(ctx, "proj-enc", "route-enc")
	if err != nil {
		t.Fatalf("Route failed: %v", err)
	}
	if loaded.CertKey == nil || *loaded.CertKey != secretKeyPEM {
		t.Fatalf("loaded CertKey = %v, want %q", loaded.CertKey, secretKeyPEM)
	}
	encoded, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "route-private-key") || strings.Contains(string(encoded), "CertKey") {
		t.Fatalf("Route JSON leaked CertKey: %s", encoded)
	}
	if _, err := database.ExecContext(ctx, `UPDATE route SET cert_key = 'plaintext-key' WHERE id = 'route-enc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Route(ctx, "proj-enc", "route-enc"); err == nil {
		t.Fatal("expected strict decrypt error for plaintext cert_key")
	}
}
