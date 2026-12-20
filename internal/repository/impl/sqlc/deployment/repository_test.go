package deploymentrepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	servicerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/service"
)

func TestRepositoryPersistsEffectivePlanHash(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate database: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatalf("seed Project: %v", err)
	}
	for _, statement := range []string{
		"INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'Example', 'example', 'standard', 'project-1')",
		"INSERT INTO version (id, application_id, label, status) VALUES ('version-1', 'app-1', 'v1', 'unpublished')",
		"INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('service-1', 'project-1', 'app-1', 'example-default', 'version-1', 'stopped')",
	} {
		if _, err := database.Exec(statement); err != nil {
			t.Fatalf("seed deployment relation: %v", err)
		}
	}

	hash := "f4d6ed0b5af0c349"
	environmentId := "environment-1"
	targetRevision := int64(3)
	credentialId := "credential-1"
	credentialRevision := int64(2)
	gatewayApplicationId := "gateway-app-1"
	repository := NewRepository(database)
	if err := repository.CreateDeployment(context.Background(), "project-1", model.Deployment{
		Id: "deployment-1", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Example",
		VersionId: stringPtr("version-1"), ServiceId: stringPtr("service-1"),
		EnvironmentId: &environmentId, EnvironmentTargetRevision: &targetRevision,
		SSHCredentialId: &credentialId, SSHCredentialRevision: &credentialRevision,
		GatewayApplicationId: &gatewayApplicationId,
		EffectivePlanHash:    &hash, OperationType: "deploy", TriggerType: "manual",
		CommandText: "docker compose up", Status: status.WorkStatusWaitingToRun,
	}); err != nil {
		t.Fatalf("create deployment: %v", err)
	}
	if err := servicerepo.NewRepository(database).SetServiceCurrentDeployment(context.Background(), "project-1", "service-1", "deployment-1"); err != nil {
		t.Fatal(err)
	}
	begun, err := repository.BeginDeployment(context.Background(), "project-1", "deployment-1")
	if err != nil || !begun {
		t.Fatalf("begin deployment: begun=%t err=%v", begun, err)
	}
	if _, err := repository.CompleteDeployment(context.Background(), "project-1", "deployment-1", status.WorkStatusRanToCompletion, ""); err != nil {
		t.Fatalf("complete deployment: %v", err)
	}

	stored, err := repository.Deployment(context.Background(), "project-1", "deployment-1")
	if err != nil {
		t.Fatalf("load deployment: %v", err)
	}
	if stored.EffectivePlanHash == nil || *stored.EffectivePlanHash != hash {
		t.Fatalf("stored effective plan hash = %#v, want %q", stored.EffectivePlanHash, hash)
	}
	if stored.EnvironmentId == nil || *stored.EnvironmentId != environmentId ||
		stored.EnvironmentTargetRevision == nil || *stored.EnvironmentTargetRevision != targetRevision ||
		stored.SSHCredentialId == nil || *stored.SSHCredentialId != credentialId ||
		stored.SSHCredentialRevision == nil || *stored.SSHCredentialRevision != credentialRevision ||
		stored.GatewayApplicationId == nil || *stored.GatewayApplicationId != gatewayApplicationId {
		t.Fatalf("stored deployment target snapshot = %#v", stored)
	}
	latest, err := repository.LatestSuccessfulDeploymentPlanHash(context.Background(), "project-1", "service-1")
	if err != nil {
		t.Fatalf("load latest successful plan hash: %v", err)
	}
	if latest == nil || *latest != hash {
		t.Fatalf("latest successful plan hash = %#v, want %q", latest, hash)
	}
}

func TestRepositoryDeletesDeployment(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate database: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project', 'project')`); err != nil {
		t.Fatalf("seed Project: %v", err)
	}
	if _, err := database.Exec(`
		INSERT INTO deployment (id, project_id, application_name, operation_type, trigger_type, status, is_rollback)
		VALUES ('deployment-1', 'project-1', 'Example', 'deploy', 'manual', 'ran_to_completion', 0)
	`); err != nil {
		t.Fatalf("seed deployment: %v", err)
	}

	repo := NewRepository(database)
	if err := repo.DeleteDeployment(context.Background(), "project-1", "deployment-1"); err != nil {
		t.Fatalf("DeleteDeployment returned error: %v", err)
	}
	if _, err := repo.Deployment(context.Background(), "project-1", "deployment-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Deployment error = %v, want ErrNotFound", err)
	}
}

func openDeploymentRepoTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatalf("migrate database: %v", err)
	}
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project One', 'project-1')`,
		`INSERT INTO project (id, name, code) VALUES ('project-2', 'Project Two', 'project-2')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-1', 'Alpha API', 'alpha', 'standard', 'project-1')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-2', 'Beta Web', 'beta', 'standard', 'project-1')`,
		`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-p2', 'Other App', 'other', 'standard', 'project-2')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-1', 'app-1', 'v1', 'unpublished')`,
		`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('svc-1', 'project-1', 'app-1', 'alpha-default', 'ver-1', 'stopped')`,
		`INSERT INTO service (id, project_id, application_id, code, version_id, status) VALUES ('svc-2', 'project-1', 'app-2', 'beta-default', 'ver-1', 'stopped')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
	return database
}

func TestRepositoryListDeploymentsFiltersTimeRangePaginationAndProjectIsolation(t *testing.T) {
	database := openDeploymentRepoTestDB(t)
	repo := NewRepository(database)
	ctx := context.Background()

	t1 := time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	seed := []model.Deployment{
		{Id: "dep-1", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API", OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, StartedAt: t1},
		{Id: "dep-2", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-2"), ApplicationName: "Beta Web", OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusFaulted, StartedAt: t2},
		{Id: "dep-3", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API", OperationType: "restart", TriggerType: "manual", Status: status.WorkStatusRunning, StartedAt: t3},
		{Id: "dep-p2", ProjectId: stringPtr("project-2"), ApplicationId: stringPtr("app-p2"), ApplicationName: "Alpha API", OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, StartedAt: t2},
	}
	for _, item := range seed {
		if err := repo.CreateDeployment(ctx, *item.ProjectId, item); err != nil {
			t.Fatalf("create %s: %v", item.Id, err)
		}
	}

	page, err := repo.ListDeployments(ctx, "project-1", "", "", "", nil, nil, 1, 10)
	if err != nil || page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("project-1 list = %+v err=%v", page, err)
	}
	byApp, err := repo.ListDeployments(ctx, "project-1", "app-1", "", "", nil, nil, 1, 10)
	if err != nil || byApp.Total != 2 {
		t.Fatalf("filter by app = %+v err=%v", byApp, err)
	}
	byStatus, err := repo.ListDeployments(ctx, "project-1", "", status.WorkStatusFaulted, "", nil, nil, 1, 10)
	if err != nil || byStatus.Total != 1 || byStatus.Items[0].Id != "dep-2" {
		t.Fatalf("filter by status = %+v err=%v", byStatus, err)
	}
	bySearch, err := repo.ListDeployments(ctx, "project-1", "", "", "  Beta  ", nil, nil, 1, 10)
	if err != nil || bySearch.Total != 1 || bySearch.Items[0].Id != "dep-2" {
		t.Fatalf("filter by search = %+v err=%v", bySearch, err)
	}

	fromUTC := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)).UTC() // 02:00Z
	toUTC := time.Date(2026, 12, 17, 16, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)).UTC()   // 08:00Z
	byRange, err := repo.ListDeployments(ctx, "project-1", "", "", "", &fromUTC, &toUTC, 1, 10)
	if err != nil || byRange.Total != 1 || byRange.Items[0].Id != "dep-2" {
		t.Fatalf("filter by date range = %+v err=%v", byRange, err)
	}

	hugePage, err := repo.ListDeployments(ctx, "project-1", "", "", "", nil, nil, math.MaxInt, 10)
	if err != nil || hugePage.Total != 3 || len(hugePage.Items) != 0 {
		t.Fatalf("huge page overflow protection = %+v err=%v", hugePage, err)
	}
}

func TestRepositoryCompleteWaitingDeploymentOnlyForFaulted(t *testing.T) {
	database := openDeploymentRepoTestDB(t)
	repo := NewRepository(database)
	svcRepo := servicerepo.NewRepository(database)
	ctx := context.Background()

	if err := repo.CreateDeployment(ctx, "project-1", model.Deployment{
		Id: "dep-wait", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API",
		VersionId: stringPtr("ver-1"), ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual",
		Status: status.WorkStatusWaitingToRun, StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcRepo.SetServiceCurrentDeployment(ctx, "project-1", "svc-1", "dep-wait"); err != nil {
		t.Fatal(err)
	}

	if changed, err := svcRepo.UpdateServiceDeploymentResult(ctx, "project-1", "svc-1", "dep-wait", status.ServiceStatusRunning, stringPtr("ver-1")); err != nil || changed {
		t.Fatalf("waiting deployment must not mark service running: changed=%t err=%v", changed, err)
	}
	if changed, err := repo.CompleteDeployment(ctx, "project-1", "dep-wait", status.WorkStatusRanToCompletion, ""); err != nil || changed {
		t.Fatalf("waiting deployment must not complete as ran_to_completion: changed=%t err=%v", changed, err)
	}
	if changed, err := svcRepo.UpdateServiceDeploymentResult(ctx, "project-1", "svc-1", "dep-wait", status.ServiceStatusFaulted, stringPtr("ver-1")); err != nil || !changed {
		t.Fatalf("waiting deployment must allow service faulted: changed=%t err=%v", changed, err)
	}
	if changed, err := repo.CompleteDeployment(ctx, "project-1", "dep-wait", status.WorkStatusFaulted, "load failed"); err != nil || !changed {
		t.Fatalf("waiting deployment must allow deployment faulted: changed=%t err=%v", changed, err)
	}
	stored, err := repo.Deployment(ctx, "project-1", "dep-wait")
	if err != nil || stored.Status != status.WorkStatusFaulted || stored.ErrorMessage == nil || *stored.ErrorMessage != "load failed" {
		t.Fatalf("stored deployment = %+v err=%v", stored, err)
	}
}

func TestRepositoryCancelClearHistorySupersededAndReferencedDelete(t *testing.T) {
	database := openDeploymentRepoTestDB(t)
	repo := NewRepository(database)
	svcRepo := servicerepo.NewRepository(database)
	ctx := context.Background()

	for _, item := range []model.Deployment{
		{Id: "dep-old-1", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API", ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusWaitingToRun, StartedAt: time.Now().UTC().Add(-2 * time.Minute)},
		{Id: "dep-old-2", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API", ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRunning, StartedAt: time.Now().UTC().Add(-time.Minute)},
		{Id: "dep-cur", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API", ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusWaitingToRun, StartedAt: time.Now().UTC()},
		{Id: "dep-other", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-2"), ApplicationName: "Beta Web", ServiceId: stringPtr("svc-2"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusWaitingToRun, StartedAt: time.Now().UTC()},
	} {
		if err := repo.CreateDeployment(ctx, "project-1", item); err != nil {
			t.Fatal(err)
		}
	}
	if err := svcRepo.SetServiceCurrentDeployment(ctx, "project-1", "svc-1", "dep-cur"); err != nil {
		t.Fatal(err)
	}
	canceledIds, err := repo.CancelSupersededDeployments(ctx, "project-1", "svc-1", "dep-cur")
	if err != nil || len(canceledIds) != 2 {
		t.Fatalf("superseded = %v err=%v", canceledIds, err)
	}
	canceled, err := repo.CancelDeployment(ctx, "project-1", "dep-other")
	if err != nil || !canceled {
		t.Fatalf("cancel active = %t err=%v", canceled, err)
	}
	canceledAgain, err := repo.CancelDeployment(ctx, "project-1", "dep-other")
	if err != nil || canceledAgain {
		t.Fatalf("cancel terminal = %t err=%v", canceledAgain, err)
	}

	if err := repo.CreateDeployment(ctx, "project-1", model.Deployment{
		Id: "dep-rb", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "Alpha API",
		OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, IsRollback: true,
		RollbackFromDeploymentId: stringPtr("dep-other"), StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteDeployment(ctx, "project-1", "dep-other"); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("delete referenced deployment error = %v, want ErrReferenced", err)
	}
	if _, err := database.ExecContext(ctx, `
		CREATE TRIGGER fail_deployment_delete BEFORE DELETE ON deployment
		BEGIN SELECT RAISE(ABORT, 'forced delete failure'); END;
	`); err != nil {
		t.Fatal(err)
	}
	if err := repo.ClearProjectDeploymentHistory(ctx, "project-1"); err == nil {
		t.Fatal("expected ClearProjectDeploymentHistory to fail when delete trigger aborts")
	}
	var rollbackRef sql.NullString
	if err := database.QueryRowContext(ctx, `SELECT rollback_from_deployment_id FROM deployment WHERE id = 'dep-rb'`).Scan(&rollbackRef); err != nil {
		t.Fatal(err)
	}
	if !rollbackRef.Valid || rollbackRef.String != "dep-other" {
		t.Fatalf("rollback_from_deployment_id was not rolled back: %+v", rollbackRef)
	}
	if _, err := database.ExecContext(ctx, `DROP TRIGGER fail_deployment_delete`); err != nil {
		t.Fatal(err)
	}
	if err := repo.ClearProjectDeploymentHistory(ctx, "project-1"); err != nil {
		t.Fatalf("clear project deployment history with rollback FK: %v", err)
	}
	remaining, err := repo.ListDeployments(ctx, "project-1", "", "", "", nil, nil, 1, 10)
	if err != nil || remaining.Total != 0 {
		t.Fatalf("remaining after clear = %+v err=%v", remaining, err)
	}
}

func TestRepositoryBatchActiveDeploymentsAndPlanHashes(t *testing.T) {
	database := openDeploymentRepoTestDB(t)
	repo := NewRepository(database)
	ctx := context.Background()

	emptyActive, err := repo.ActiveDeploymentServiceIds(ctx, "project-1", nil)
	if err != nil || len(emptyActive) != 0 {
		t.Fatalf("empty ActiveDeploymentServiceIds = %+v err=%v", emptyActive, err)
	}
	emptyHashes, err := repo.LatestSuccessfulDeploymentPlanHashes(ctx, "project-1", []string{""})
	if err != nil || len(emptyHashes) != 0 {
		t.Fatalf("empty LatestSuccessfulDeploymentPlanHashes = %+v err=%v", emptyHashes, err)
	}

	t1 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	hOld, hTieA, hTieB := "hash-old", "hash-tie-a", "hash-tie-b"
	for _, dep := range []model.Deployment{
		{Id: "dep-act", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "App1", ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRunning, StartedAt: t1},
		{Id: "dep-s1-old", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-1"), ApplicationName: "App1", ServiceId: stringPtr("svc-1"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, EffectivePlanHash: &hOld, StartedAt: t1, FinishedAt: &t1},
		{Id: "dep-s2-a", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-2"), ApplicationName: "App2", ServiceId: stringPtr("svc-2"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, EffectivePlanHash: &hTieA, StartedAt: t1, FinishedAt: &t2},
		{Id: "dep-s2-b", ProjectId: stringPtr("project-1"), ApplicationId: stringPtr("app-2"), ApplicationName: "App2", ServiceId: stringPtr("svc-2"), OperationType: "deploy", TriggerType: "manual", Status: status.WorkStatusRanToCompletion, EffectivePlanHash: &hTieB, StartedAt: t1, FinishedAt: &t2},
	} {
		if err := repo.CreateDeployment(ctx, "project-1", dep); err != nil {
			t.Fatal(err)
		}
		if dep.FinishedAt != nil {
			if _, err := database.ExecContext(ctx, `UPDATE deployment SET finished_at = ? WHERE id = ?`, *dep.FinishedAt, dep.Id); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := database.ExecContext(ctx, `UPDATE service SET current_deployment_id = 'dep-act' WHERE id = 'svc-1'`); err != nil {
		t.Fatal(err)
	}
	active, err := repo.ActiveDeploymentServiceIds(ctx, "project-1", []string{"svc-1", "svc-1", "svc-2"})
	if err != nil {
		t.Fatal(err)
	}
	if !active["svc-1"] || active["svc-2"] {
		t.Fatalf("unexpected active services: %+v", active)
	}
	hashes, err := repo.LatestSuccessfulDeploymentPlanHashes(ctx, "project-1", []string{"svc-1", "svc-2", "svc-2"})
	if err != nil {
		t.Fatal(err)
	}
	if hashes["svc-1"] != hOld || hashes["svc-2"] != hTieB {
		t.Fatalf("unexpected latest plan hashes (tie-break by id DESC): %+v", hashes)
	}
}

func stringPtr(value string) *string {
	return &value
}
