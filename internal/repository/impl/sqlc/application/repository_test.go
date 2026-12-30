package applicationrepo

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestListApplicationsBindsTypedFilters(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, project := range []struct {
		id   string
		code string
	}{
		{id: "project-1", code: "project-one"},
		{id: "project-2", code: "project-two"},
	} {
		if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, project.id, project.code, project.code); err != nil {
			t.Fatal(err)
		}
	}

	projectOne := "project-1"
	projectTwo := "project-2"
	repo := NewRepository(database)
	for _, app := range []model.Application{
		{Id: "application-1", ProjectId: &projectOne, Name: "Application One", Code: "application-one", Kind: "standard"},
		{Id: "application-2", ProjectId: &projectTwo, Name: "Application Two", Code: "application-two", Kind: "gateway"},
	} {
		if err := repo.CreateApplication(ctx, app); err != nil {
			t.Fatal(err)
		}
	}

	filtered, err := repo.ListApplications(ctx, projectOne, 1, 1, "One", "standard")
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Id != "application-1" {
		t.Fatalf("unexpected filtered page: %+v", filtered)
	}

	otherProject, err := repo.ListApplications(ctx, projectTwo, 1, 100, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if otherProject.Total != 1 || len(otherProject.Items) != 1 || otherProject.Items[0].Id != "application-2" {
		t.Fatalf("unexpected second project page: %+v", otherProject)
	}
}

func TestDeleteApplicationRejectsServiceReference(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'App', 'app', 'standard', 'project-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('service-1', 'project-1', 'app-1', 'version-1', 'app-default', 'stopped')`); err != nil {
		t.Fatal(err)
	}

	if err := NewRepository(database).DeleteApplication(ctx, "project-1", "app-1"); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("DeleteApplication() error = %v, want repository.ErrReferenced", err)
	}
	for _, check := range []struct {
		table  string
		column string
		value  string
	}{
		{table: "application", column: "id", value: "app-1"},
		{table: "service", column: "id", value: "service-1"},
		{table: "version", column: "id", value: "version-1"},
	} {
		var count int
		if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+check.table+" WHERE "+check.column+" = ?", check.value).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("expected %s reference to remain, got %d rows", check.table, count)
		}
	}
}

func TestDeleteVersionClearsForkReferenceAndPreservesPipelineRunHistory(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'App', 'app', 'standard', 'project-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status, created_from_version_id) VALUES ('version-2', 'app-1', 'v2', 'unpublished', 'version-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('version-3', 'app-1', 'v3', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO deployment (id, application_name, operation_type, trigger_type, status, is_rollback, version_id) VALUES ('deployment-1', 'App', 'deploy', 'manual', 'ran_to_completion', 0, 'version-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO pipeline_run (id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref, variables_snapshot, status) VALUES ('run-1', 'project-1', 'repo-1', 'Repo', 'snap-1', 'pipe-1', 'Pipe', 1, 'manual', 'main', '[]', 'ran_to_completion')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label, generated_version_id, generated_version_label) VALUES ('run-1', 'app-1', 'App', 'version-1', 'v1', 'version-3', 'v3')`); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(database)
	if err := repo.DeleteVersion(ctx, "project-1", "version-1"); err != nil {
		t.Fatal(err)
	}

	var createdFrom sql.NullString
	if err := database.QueryRowContext(ctx, `SELECT created_from_version_id FROM version WHERE id = 'version-2'`).Scan(&createdFrom); err != nil {
		t.Fatal(err)
	}
	if createdFrom.Valid {
		t.Fatalf("expected cleared fork reference, got %q", createdFrom.String)
	}
	var deploymentVersionId string
	if err := database.QueryRowContext(ctx, `SELECT version_id FROM deployment WHERE id = 'deployment-1'`).Scan(&deploymentVersionId); err != nil {
		t.Fatal(err)
	}
	if deploymentVersionId != "version-1" {
		t.Fatalf("expected preserved deployment version reference, got %q", deploymentVersionId)
	}
	var sourceVersionId, generatedVersionId string
	if err := database.QueryRowContext(ctx, `SELECT source_version_id, generated_version_id FROM pipeline_run_version_binding WHERE pipeline_run_id = 'run-1'`).Scan(&sourceVersionId, &generatedVersionId); err != nil {
		t.Fatal(err)
	}
	if sourceVersionId != "version-1" || generatedVersionId != "version-3" {
		t.Fatalf("expected preserved pipeline run history, got source=%q generated=%q", sourceVersionId, generatedVersionId)
	}

	if err := repo.DeleteVersion(ctx, "project-1", "version-3"); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT generated_version_id FROM pipeline_run_version_binding WHERE pipeline_run_id = 'run-1'`).Scan(&generatedVersionId); err != nil {
		t.Fatal(err)
	}
	if generatedVersionId != "version-3" {
		t.Fatalf("expected preserved generated version history, got %q", generatedVersionId)
	}
}

func TestDeleteApplicationAllowsForkLineage(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'App', 'app', 'standard', 'project-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status, created_from_version_id) VALUES ('version-2', 'app-1', 'v2', 'unpublished', 'version-1')`); err != nil {
		t.Fatal(err)
	}

	if err := NewRepository(database).DeleteApplication(ctx, "project-1", "app-1"); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM application WHERE id = 'app-1'`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("expected application to be deleted, got %d remaining rows", remaining)
	}
}

func TestVersionComponentLoadsLocalImageArtifactSnapshotWithoutArtifactId(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, stmt := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'App', 'app', 'standard', 'project-1')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(database)
	component := model.VersionComponent{
		Id:         "component-local",
		VersionId:  "version-1",
		Name:       "api",
		Image:      "local-api:dev",
		PullPolicy: "missing",
		Artifact: &model.VersionComponentArtifact{
			ArtifactName:     "api-image",
			ImageRef:         "local-api:dev",
			LocalImageSha256: "sha256:local111",
			SourceCommitSha:  "0123456789abcdef0123456789abcdef01234567",
		},
	}
	if err := repo.CreateVersionComponent(ctx, "project-1", component); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.VersionComponent(ctx, "project-1", "component-local")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ArtifactId != nil || loaded.Artifact == nil || loaded.Artifact.ArtifactId != "" ||
		loaded.Artifact.ArtifactName != "api-image" || loaded.Artifact.ImageRef != "local-api:dev" ||
		loaded.Artifact.LocalImageSha256 != "sha256:local111" || loaded.Artifact.SourceCommitSha != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("loaded local component artifact = id:%v snapshot:%+v", loaded.ArtifactId, loaded.Artifact)
	}
}

func TestApplicationAndVersionUniqueViolationsReturnErrDuplicate(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}

	projectId := "project-1"
	repo := NewRepository(database)
	if err := repo.CreateApplication(ctx, model.Application{Id: "app-1", ProjectId: &projectId, Name: "App One", Code: "app-one", Kind: "standard"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateApplication(ctx, model.Application{Id: "app-2", ProjectId: &projectId, Name: "App Two", Code: "app-two", Kind: "standard"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateApplication(ctx, model.Application{Id: "app-dup-name", ProjectId: &projectId, Name: "App One", Code: "app-three", Kind: "standard"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate application name error = %v, want repository.ErrDuplicate", err)
	}
	if err := repo.CreateApplication(ctx, model.Application{Id: "app-dup-code", ProjectId: &projectId, Name: "App Three", Code: "app-one", Kind: "standard"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate application code error = %v, want repository.ErrDuplicate", err)
	}
	if err := repo.UpdateApplication(ctx, projectId, model.Application{Id: "app-2", ProjectId: &projectId, Name: "App One", Code: "app-two", Kind: "standard"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("update duplicate application name error = %v, want repository.ErrDuplicate", err)
	}

	if err := repo.CreateVersion(ctx, projectId, model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: "unpublished"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateVersion(ctx, projectId, model.Version{Id: "ver-2", ApplicationId: "app-1", Label: "v2", Status: "unpublished"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateVersion(ctx, projectId, model.Version{Id: "ver-dup", ApplicationId: "app-1", Label: "v1", Status: "unpublished"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate version label create error = %v, want repository.ErrDuplicate", err)
	}
	if err := repo.UpdateVersion(ctx, projectId, model.Version{Id: "ver-2", ApplicationId: "app-1", Label: "v1", Status: "unpublished"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate version label update error = %v, want repository.ErrDuplicate", err)
	}
}

func TestUpdateVersionComponentBasicSingleSQLAndSelectiveSummaryRefresh(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, stmt := range []string{
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'App', 'app', 'standard', 'project-1')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewRepository(database)
	if err := repo.CreateVersionComponent(ctx, "project-1", model.VersionComponent{
		Id: "comp-web", VersionId: "version-1", Name: "web", Image: "nginx:1.25", PullPolicy: "missing",
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateVersionComponent(ctx, "project-1", model.VersionComponent{
		Id: "comp-proxy", VersionId: "version-1", Name: "proxy", Image: "envoy:1.30", PullPolicy: "missing",
		Dependencies: []model.VersionComponentDependency{{Name: "web", Condition: "service_started"}},
	}); err != nil {
		t.Fatal(err)
	}

	restartPolicy := "always"
	if err := repo.UpdateVersionComponentBasic(ctx, "project-1", model.VersionComponent{
		Id:            "comp-web",
		VersionId:     "version-1",
		Name:          "frontend",
		Image:         "nginx:1.26",
		Entrypoint:    []string{"/docker-entrypoint.sh"},
		Command:       []string{"nginx", "-g", "daemon off;"},
		PullPolicy:    "always",
		RestartPolicy: &restartPolicy,
	}, "web"); err != nil {
		t.Fatalf("UpdateVersionComponentBasic() error = %v", err)
	}

	updated, err := repo.VersionComponent(ctx, "project-1", "comp-web")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "frontend" || updated.Image != "nginx:1.26" || updated.PullPolicy != "always" ||
		updated.RestartPolicy == nil || *updated.RestartPolicy != "always" ||
		!slices.Equal(updated.Entrypoint, []string{"/docker-entrypoint.sh"}) ||
		!slices.Equal(updated.Command, []string{"nginx", "-g", "daemon off;"}) {
		t.Fatalf("updated basic component = %+v", updated)
	}

	proxy, err := repo.VersionComponent(ctx, "project-1", "comp-proxy")
	if err != nil {
		t.Fatal(err)
	}
	if len(proxy.Dependencies) != 1 || proxy.Dependencies[0].Name != "frontend" {
		t.Fatalf("renamed dependency = %+v, want frontend", proxy.Dependencies)
	}

	version, err := repo.Version(ctx, "project-1", "version-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(version.ComponentSummary, "frontend") {
		t.Fatalf("component summary after basic update = %q, want frontend", version.ComponentSummary)
	}

	// Non-Name/Image updates (Identity / Env) must not rewrite version.component_summary.
	if _, err := database.ExecContext(ctx, `UPDATE version SET component_summary = 'SENTINEL' WHERE id = 'version-1'`); err != nil {
		t.Fatal(err)
	}
	user := "1000:1000"
	if err := repo.UpdateVersionComponentIdentity(ctx, "project-1", model.VersionComponent{
		Id: "comp-web", VersionId: "version-1", User: &user, GroupAdd: []string{"100"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateVersionComponentEnv(ctx, "project-1", model.VersionComponent{
		Id: "comp-web", VersionId: "version-1", Env: []model.VersionComponentEnv{{Key: "APP_ENV", Value: "prod"}},
	}); err != nil {
		t.Fatal(err)
	}
	versionAfter, err := repo.Version(ctx, "project-1", "version-1")
	if err != nil {
		t.Fatal(err)
	}
	if versionAfter.ComponentSummary != "SENTINEL" {
		t.Fatalf("non-basic updates rewrote component_summary to %q, want SENTINEL", versionAfter.ComponentSummary)
	}

	// Verify UpdateVersionComponentBasic rolls back component and dependency updates if summary refresh fails.
	if _, err := database.ExecContext(ctx, `
		CREATE TRIGGER fail_version_summary_update BEFORE UPDATE ON version
		WHEN NEW.id = 'version-1'
		BEGIN SELECT RAISE(ABORT, 'forced version update failure'); END;
	`); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateVersionComponentBasic(ctx, "project-1", model.VersionComponent{
		Id: "comp-web", VersionId: "version-1", Name: "should-rollback", Image: "nginx:1.27", PullPolicy: "always",
	}, "frontend"); err == nil {
		t.Fatal("expected UpdateVersionComponentBasic to fail when version summary trigger aborts")
	}
	afterRollback, err := repo.VersionComponent(ctx, "project-1", "comp-web")
	if err != nil {
		t.Fatal(err)
	}
	if afterRollback.Name != "frontend" || afterRollback.Image != "nginx:1.26" {
		t.Fatalf("component was not rolled back: %+v", afterRollback)
	}
}

func TestVersionComponentsByVersionsBatchHydrationAndEmptyShortCircuit(t *testing.T) {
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
		`INSERT INTO project (id, name, code) VALUES ('proj-a', 'A', 'proj-a')`,
		`INSERT INTO project (id, name, code) VALUES ('proj-b', 'B', 'proj-b')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-a', 'AppA', 'app-a', 'standard', 'proj-a')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-b', 'AppB', 'app-b', 'standard', 'proj-b')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-1', 'app-a', 'v1', 'published')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-2', 'app-a', 'v2', 'published')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-b', 'app-b', 'v1', 'published')`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(database)
	empty, err := repo.VersionComponentsByVersions(ctx, "proj-a", []string{"", ""})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty VersionComponentsByVersions = %+v err=%v", empty, err)
	}
	retries := 3
	cpus := "2"
	listen := 8080
	for _, comp := range []struct {
		projectId string
		item      model.VersionComponent
	}{
		{"proj-a", model.VersionComponent{
			Id: "c1", VersionId: "ver-1", Name: "api", Image: "api:1", PullPolicy: "missing",
			Env:       []model.VersionComponentEnv{{Key: "K1", Value: "V1"}},
			Endpoints: []model.VersionComponentEndpoint{{Protocol: "http", ContainerPort: 80, Mode: "gateway", ListenPort: &listen}},
			Mounts:    []model.VersionComponentMount{{SourceType: "directory", Source: "./a", Target: "/a"}},
			Healthcheck: &model.VersionComponentHealthcheck{
				TestMode: "CMD-SHELL", Test: "true", Retries: &retries,
			},
			Resources:    &model.VersionComponentResources{LimitCPUs: &cpus},
			Dependencies: []model.VersionComponentDependency{{Name: "db", Condition: "service_started"}},
			Tmpfs:        []model.VersionComponentTmpfs{{Target: "/tmp", SizeBytes: 1024, Mode: "1777"}},
			Ulimits:      []model.VersionComponentUlimit{{Name: "nofile", Soft: 1024, Hard: 2048}},
			Devices:      []model.VersionComponentDeviceRequest{{Driver: "nvidia", Count: "1", Capabilities: []string{"gpu"}}},
		}},
		{"proj-a", model.VersionComponent{Id: "c2", VersionId: "ver-2", Name: "web", Image: "web:2", PullPolicy: "missing"}},
		{"proj-b", model.VersionComponent{Id: "cb", VersionId: "ver-b", Name: "secret", Image: "secret:1", PullPolicy: "missing"}},
	} {
		if err := repo.CreateVersionComponent(ctx, comp.projectId, comp.item); err != nil {
			t.Fatal(err)
		}
	}
	grouped, err := repo.VersionComponentsByVersions(ctx, "proj-a", []string{"ver-1", "ver-1", "ver-2", "ver-b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(grouped) != 2 || len(grouped["ver-1"]) != 1 || len(grouped["ver-2"]) != 1 {
		t.Fatalf("unexpected grouped components: %+v", grouped)
	}
	c1 := grouped["ver-1"][0]
	if len(c1.Env) != 1 || len(c1.Endpoints) != 1 || len(c1.Mounts) != 1 || c1.Healthcheck == nil || c1.Resources == nil ||
		len(c1.Dependencies) != 1 || len(c1.Tmpfs) != 1 || len(c1.Ulimits) != 1 || len(c1.Devices) != 1 {
		t.Fatalf("component c1 not fully hydrated: %+v", c1)
	}
}
