//go:build !unit

package environmentsvc

import (
	"context"
	"database/sql"
	"runtime"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	environmentcredentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment_credential"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
)

func TestInitializedLocalEnvironmentCanBeReadWithoutSSHConfiguration(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}

	projectStore := projectrepo.NewRepository(database)
	platform := model.EnvironmentPlatformLinux
	workspaceRoot := "/tmp/orbit-workspace"
	if runtime.GOOS == "windows" {
		platform = model.EnvironmentPlatformWindows
		workspaceRoot = `C:\orbit-workspace`
	}
	service := New(environmentrepo.NewRepository(database), projectStore, environmentcredentialrepo.NewRepository(database), testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: "node-a", Platform: platform})

	created, err := service.SaveInitialization(context.Background(), "01KKX2YNPF6VJ9N7QYCWG61KVK", "01KRRKK0K3T519ZQZES3M4QA9Z", environmentdto.InitializationInput{
		TargetType:    model.EnvironmentTargetTypeLocal,
		Platform:      platform,
		WorkspaceRoot: workspaceRoot,
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := service.EnvironmentForUser(context.Background(), "01KKX2YNPF6VJ9N7QYCWG61KVK", "01KRRKK0K3T519ZQZES3M4QA9Z")
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Accesses) != 1 || item.Accesses[0].TargetType != model.EnvironmentTargetTypeLocal || item.Accesses[0].SSH != nil || created.Id != item.Id {
		t.Fatalf("initialized environment = %+v, want local access without SSH configuration", item)
	}
	if item.ActiveAccessId == nil || *item.ActiveAccessId != item.Accesses[0].Id || item.Accesses[0].LocalNodeId == nil || *item.Accesses[0].LocalNodeId != "node-a" {
		t.Fatalf("initialized local access binding = %+v", item)
	}
}

func TestMultiAccessNodeIsolationLocalClaimAndDeleteGuards(t *testing.T) {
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
	const (
		userId    = "01KKX2YNPF6VJ9N7QYCWG61KVK"
		projectId = "01KRRKK0K3T519ZQZES3M4QA9Z"
	)
	envRepo := environmentrepo.NewRepository(database)
	credRepo := environmentcredentialrepo.NewRepository(database)
	projRepo := projectrepo.NewRepository(database)

	nodeA := New(envRepo, projRepo, credRepo, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: "node-a", Platform: model.EnvironmentPlatformLinux})
	nodeB := New(envRepo, projRepo, credRepo, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: "node-b", Platform: model.EnvironmentPlatformLinux})

	// 1. Node A initializes environment with local access; Node B has no active access yet.
	viewA, err := nodeA.SaveInitialization(ctx, userId, projectId, environmentdto.InitializationInput{
		TargetType:    model.EnvironmentTargetTypeLocal,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/orbit",
	})
	if err != nil {
		t.Fatal(err)
	}
	localAccessId := viewA.Accesses[0].Id

	// Reject a second local access on the same environment.
	if _, err := nodeA.CreateAccessForUser(ctx, userId, projectId, environmentdto.CreateAccessInput{
		Name: "local-2", TargetType: model.EnvironmentTargetTypeLocal,
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("second local access error = %v, want conflict", err)
	}

	// 2. Node B adds an SSH access and activates it without disturbing Node A's active local access.
	activate := true
	viewB, err := nodeB.CreateAccessForUser(ctx, userId, projectId, environmentdto.CreateAccessInput{
		Name:       "ssh-lan",
		TargetType: model.EnvironmentTargetTypeSSH,
		SSH:        &environmentdto.SSHAccessInput{Host: "192.168.1.10", Port: 22, Username: "orbit"},
		Activate:   &activate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(viewB.Accesses) != 2 || viewB.ActiveAccessId == nil || *viewB.ActiveAccessId == localAccessId {
		t.Fatalf("node B view after SSH create = %+v", viewB)
	}
	sshAccessId := *viewB.ActiveAccessId

	// Reject duplicate access name.
	if _, err := nodeB.CreateAccessForUser(ctx, userId, projectId, environmentdto.CreateAccessInput{
		Name: "ssh-lan", TargetType: model.EnvironmentTargetTypeSSH,
		SSH: &environmentdto.SSHAccessInput{Host: "192.168.1.11", Port: 22, Username: "orbit"},
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("duplicate access name error = %v, want conflict", err)
	}

	// Prepare SSH key on sshAccessId.
	prepared, err := nodeB.PrepareSSHAccessForUser(ctx, userId, projectId, sshAccessId)
	if err != nil || prepared.PublicKey == "" {
		t.Fatalf("PrepareSSHAccessForUser = %+v, err = %v", prepared, err)
	}

	// Node A still has local active; switching Node A to SSH and back to local preserves SSH credential!
	if _, err := nodeA.ActivateAccessForUser(ctx, userId, projectId, sshAccessId); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeA.ActivateAccessForUser(ctx, userId, projectId, localAccessId); err != nil {
		t.Fatal(err)
	}
	if _, err := credRepo.EnvironmentCredentialByAccess(ctx, sshAccessId); err != nil {
		t.Fatalf("switching away from SSH deleted SSH credential: %v", err)
	}

	// Node B cannot activate Node A's local access.
	if _, err := nodeB.ActivateAccessForUser(ctx, userId, projectId, localAccessId); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("node B activated node A's local access: %v", err)
	}

	// 3. Simulate legacy migrated local access with local_node_id = NULL -> Node B can claim it.
	if _, err := database.ExecContext(ctx, `UPDATE environment_access SET local_node_id = NULL WHERE id = ?`, localAccessId); err != nil {
		t.Fatal(err)
	}
	claimed, err := nodeB.ActivateAccessForUser(ctx, userId, projectId, localAccessId)
	if err != nil {
		t.Fatalf("node B claim unbound local access failed: %v", err)
	}
	if claimed.ActiveAccessId == nil || *claimed.ActiveAccessId != localAccessId {
		t.Fatalf("claimed view = %+v", claimed)
	}
	for _, access := range claimed.Accesses {
		if access.Id == localAccessId && (access.LocalNodeId == nil || *access.LocalNodeId != "node-b") {
			t.Fatalf("local_node_id not claimed by node-b: %+v", access)
		}
	}

	// 4. Active deployment referencing sshAccessId blocks deleting sshAccessId.
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, project_id, name, code, kind) VALUES ('app-guard', ?, 'App', 'app-guard', 'standard')`, projectId); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO version (id, application_id, label, status) VALUES ('ver-guard', 'app-guard', 'v1', 'unpublished')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO service (id, project_id, application_id, version_id, code, status) VALUES ('svc-guard', ?, 'app-guard', 'ver-guard', 'svc-guard', 'stopped')`, projectId); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO deployment (id, project_id, application_id, application_name, service_id, operation_type, trigger_type, status, is_rollback, environment_id, environment_access_id, environment_access_revision) VALUES ('dep-guard', ?, 'app-guard', 'App', 'svc-guard', 'deploy', 'manual', 'running', 0, ?, ?, 1)`, projectId, viewA.Id, sshAccessId); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.DeleteAccessForUser(ctx, userId, projectId, sshAccessId); !apperror.IsKind(err, apperror.KindConflict) || !strings.Contains(err.Error(), "deployments or pipeline runs are active") {
		t.Fatalf("delete access with active work = %v", err)
	}
	if _, err := database.ExecContext(ctx, `UPDATE deployment SET status = 'ran_to_completion' WHERE id = 'dep-guard'`); err != nil {
		t.Fatal(err)
	}
	if _, err := nodeB.DeleteAccessForUser(ctx, userId, projectId, sshAccessId); err != nil {
		t.Fatalf("delete idle ssh access failed: %v", err)
	}
}
