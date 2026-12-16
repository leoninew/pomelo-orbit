//go:build !unit

package environmentsvc

import (
	"context"
	"database/sql"
	"runtime"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	environmentcredentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment_credential"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
)

func TestSaveTargetDefinitionForUserPersistsKnownSSHTargetWithoutProbe(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, row := range []struct{ id, name, code, userId string }{
		{id: "project-1", name: "Project One", code: "project-one", userId: "user-1"},
		{id: "project-2", name: "Project Two", code: "project-two", userId: "user-2"},
	} {
		if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, row.id, row.name, row.code); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, row.id, row.userId); err != nil {
			t.Fatal(err)
		}
	}
	service := testConfigurationEnvironmentService(database)
	probedAt := time.Date(2026, time.September, 17, 6, 0, 0, 0, time.UTC)
	probeRevision := int64(3)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	configuration := environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 3,
		Accesses: []environmentdto.AccessDefinition{{
			Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 3,
			LastProbeRevision: &probeRevision, LastProbeStatus: &probeStatus, LastProbeAt: &probedAt,
			SSH: &environmentdto.SSHDefinition{
				Host: "10.0.0.10", Port: 22, Username: "deployer",
				CredentialRevision: 4, HostKeyFingerprint: "SHA256:AbCdEf0123456789+/=",
				HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable,
			},
			Credential: &environmentdto.SSHCredentialDefinition{PublicKey: "ssh-ed25519 AAAA source", PrivateKey: "PRIVATE KEY", Revision: 4},
		}},
	}
	saved, err := service.SaveTargetDefinitionForUser(ctx, "user-1", "project-1", configuration)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Accesses) != 1 || saved.Accesses[0].TargetType != model.EnvironmentTargetTypeSSH || saved.Accesses[0].SSH == nil || saved.Accesses[0].Credential == nil {
		t.Fatalf("saved configuration = %+v", saved)
	}
	gotAccess := saved.Accesses[0]
	if gotAccess.Credential.PrivateKey != "PRIVATE KEY" || gotAccess.SSH.Host != "10.0.0.10" || saved.TargetRevision != 3 {
		t.Fatalf("saved configuration = %+v", saved)
	}
	if gotAccess.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable || gotAccess.SSH.HostKeyFingerprint != configuration.Accesses[0].SSH.HostKeyFingerprint {
		t.Fatalf("host identity snapshot changed: %+v", gotAccess.SSH)
	}
	if gotAccess.LastProbeRevision == nil || *gotAccess.LastProbeRevision != probeRevision || gotAccess.LastProbeAt == nil || !gotAccess.LastProbeAt.Equal(probedAt) {
		t.Fatalf("saved probe state = %+v", gotAccess)
	}
	var encrypted string
	if err := database.QueryRowContext(ctx, `
		SELECT c.encrypted_private_key
		FROM environment_credential c
		JOIN environment_access a ON a.id = c.access_id
		JOIN environment e ON e.id = a.environment_id
		WHERE e.project_id = 'project-1'
	`).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if encrypted == "PRIVATE KEY" || encrypted == "" {
		t.Fatalf("credential storage is not encrypted: %q", encrypted)
	}
	var lastProbeStatus string
	if err := database.QueryRowContext(ctx, `
		SELECT a.last_probe_status
		FROM environment_access a
		JOIN environment e ON e.id = a.environment_id
		WHERE e.project_id = 'project-1'
	`).Scan(&lastProbeStatus); err != nil {
		t.Fatal(err)
	}
	if lastProbeStatus != model.EnvironmentProbeStatusSucceeded {
		t.Fatalf("last probe status = %q", lastProbeStatus)
	}

	_, err = service.SaveTargetDefinitionForUser(ctx, "user-2", "project-2", environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/other", TargetRevision: 1,
		Accesses: []environmentdto.AccessDefinition{{
			Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
			SSH:        &environmentdto.SSHDefinition{Host: "10.0.0.10", Port: 22, Username: "other", CredentialRevision: 1, HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
			Credential: &environmentdto.SSHCredentialDefinition{PublicKey: "ssh-ed25519 AAAA other", PrivateKey: "OTHER PRIVATE KEY", Revision: 1},
		}},
	})
	if err != nil {
		t.Fatalf("SaveTargetDefinitionForUser() rejected matching target configuration: %v", err)
	}
	if _, err := database.ExecContext(ctx, `UPDATE project SET is_active = FALSE WHERE id = 'project-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveTargetDefinitionForUser(ctx, "user-2", "project-2", environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/other", TargetRevision: 1,
		Accesses: []environmentdto.AccessDefinition{{
			Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
			SSH:        &environmentdto.SSHDefinition{Host: "10.0.0.10", Port: 22, Username: "other", CredentialRevision: 1, HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
			Credential: &environmentdto.SSHCredentialDefinition{PublicKey: "ssh-ed25519 AAAA other", PrivateKey: "OTHER PRIVATE KEY", Revision: 1},
		}},
	}); err != nil {
		t.Fatalf("SaveTargetDefinitionForUser() rejected a target released by a deprecated project: %v", err)
	}
}

func TestSaveTargetDefinitionForHandoverPersistsMultiAccessAndStripsLocalNodeBinding(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, row := range []struct{ id, name, code, userId string }{
		{id: "project-1", name: "Project One", code: "project-one", userId: "user-1"},
		{id: "project-2", name: "Project Two", code: "project-two", userId: "user-2"},
	} {
		if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, row.id, row.name, row.code); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, row.id, row.userId); err != nil {
			t.Fatal(err)
		}
	}
	service := testConfigurationEnvironmentService(database)
	configuration := environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
		Accesses: []environmentdto.AccessDefinition{
			{Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1},
			{
				Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
				SSH:        &environmentdto.SSHDefinition{Host: "10.0.0.10", Port: 22, Username: "deployer", CredentialRevision: 1, HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
				Credential: &environmentdto.SSHCredentialDefinition{PublicKey: "ssh-ed25519 AAAA source", PrivateKey: "PRIVATE KEY", Revision: 1},
			},
		},
	}
	if _, err := service.SaveTargetDefinitionForUser(ctx, "user-1", "project-1", configuration); err != nil {
		t.Fatal(err)
	}
	saved, err := service.SaveTargetDefinitionForHandover(ctx, "user-2", "project-2", configuration)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Accesses) != 2 || saved.WorkspaceRoot != "/srv/orbit" {
		t.Fatalf("saved handover configuration = %+v", saved)
	}
	// Handover must import local access with local_node_id = NULL and zero node_access bindings.
	var localNodeId sql.NullString
	if err := database.QueryRowContext(ctx, `
		SELECT a.local_node_id
		FROM environment_access a
		JOIN environment e ON e.id = a.environment_id
		WHERE e.project_id = 'project-2' AND a.target_type = 'local'
	`).Scan(&localNodeId); err != nil {
		t.Fatal(err)
	}
	if localNodeId.Valid {
		t.Fatalf("handover local access retained node binding: %q", localNodeId.String)
	}
	var nodeAccessCount int
	if err := database.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM environment_node_access na
		JOIN environment e ON e.id = na.environment_id
		WHERE e.project_id = 'project-2'
	`).Scan(&nodeAccessCount); err != nil {
		t.Fatal(err)
	}
	if nodeAccessCount != 0 {
		t.Fatalf("handover created %d node access bindings, want 0", nodeAccessCount)
	}
}

func TestSaveTargetDefinitionForUserPersistsLocalEnvironmentWithoutCredential(t *testing.T) {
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
	if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES ('project-1', 'user-1')`); err != nil {
		t.Fatal(err)
	}
	service := testConfigurationEnvironmentService(database)
	platform := model.EnvironmentPlatformLinux
	workspaceRoot := "/srv/orbit"
	if runtime.GOOS == "windows" {
		platform = model.EnvironmentPlatformWindows
		workspaceRoot = `C:\orbit`
	}
	saved, err := service.SaveTargetDefinitionForUser(ctx, "user-1", "project-1", environmentdto.TargetDefinition{
		Platform: platform, WorkspaceRoot: workspaceRoot, TargetRevision: 1,
		Accesses: []environmentdto.AccessDefinition{{Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Accesses) != 1 || saved.Accesses[0].SSH != nil || saved.Accesses[0].Credential != nil || saved.WorkspaceRoot != workspaceRoot {
		t.Fatalf("saved local configuration = %+v", saved)
	}
	var credentialCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM environment_credential`).Scan(&credentialCount); err != nil {
		t.Fatal(err)
	}
	if credentialCount != 0 {
		t.Fatalf("local environment created %d credentials", credentialCount)
	}
}

func TestCreateAccessPersistsUninitializedSSHWithoutCredential(t *testing.T) {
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
	if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES ('project-1', 'user-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment (id, project_id, code, platform, workspace_root, target_revision) VALUES ('environment-1', 'project-1', 'project', 'linux', '/srv/orbit', 1)`); err != nil {
		t.Fatal(err)
	}
	service := testConfigurationEnvironmentService(database)
	updated, err := service.CreateAccessForUser(ctx, "user-1", "project-1", environmentdto.CreateAccessInput{
		Name:       "ssh-primary",
		TargetType: model.EnvironmentTargetTypeSSH,
		SSH: &environmentdto.SSHAccessInput{
			Host: "10.0.0.10", Port: 22, Username: "deploy",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Accesses) != 1 || updated.Accesses[0].SSH == nil || updated.Accesses[0].SSH.Host != "10.0.0.10" || updated.Accesses[0].SSH.HasCredential {
		t.Fatalf("created SSH view = %+v", updated)
	}
	var credentialCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM environment_credential`).Scan(&credentialCount); err != nil {
		t.Fatal(err)
	}
	if credentialCount != 0 {
		t.Fatalf("uninitialized SSH created %d credentials", credentialCount)
	}
}

func testConfigurationEnvironmentService(database *sql.DB) Service {
	platform := model.EnvironmentPlatformLinux
	if runtime.GOOS == "windows" {
		platform = model.EnvironmentPlatformWindows
	}
	return New(
		environmentrepo.NewRepository(database),
		projectrepo.NewRepository(database),
		environmentcredentialrepo.NewRepository(database),
		testCredentialSecret,
		nil,
		nil,
	).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: platform})
}
