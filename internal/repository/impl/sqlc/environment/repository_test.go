package environmentrepo

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	_ "modernc.org/sqlite"
)

func TestRecordAccessHostKeyBindsTargetAndLeavesProbeAndGatewayUntouched(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project', 'Project', 'project')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO application (id, name, code, kind, project_id) VALUES ('gateway', 'Traefik', 'traefik', 'standard', 'project')`); err != nil {
		t.Fatal(err)
	}
	revision, statusValue, diagnostic, gateway := int64(3), model.EnvironmentProbeStatusFailed, "Docker unavailable", "gateway"
	probedAt := time.Now().UTC().Truncate(time.Second)
	environment := model.Environment{
		Id: "environment", ProjectId: "project", Code: "project",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
		TargetRevision: 2, GatewayApplicationId: &gateway,
	}
	access := model.EnvironmentAccess{
		Id: "access-ssh", EnvironmentId: environment.Id, Name: "Primary SSH",
		TargetType: model.EnvironmentTargetTypeSSH, Revision: revision,
		LastProbeRevision: &revision, LastProbeStatus: &statusValue,
		LastProbeAt: &probedAt, LastProbeDiagnostic: &diagnostic,
		SSH: &model.EnvironmentSSHTarget{
			Host: "host", Port: 22, Username: "orbit",
			CredentialId: "credential", CredentialRevision: 2,
			HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated,
		},
	}
	repo := NewRepository(database)
	if err := repo.CreateEnvironment(ctx, environment); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateEnvironmentAccess(ctx, access); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO environment_credential (id, access_id, public_key, encrypted_private_key, revision) VALUES ('credential', 'access-ssh', 'public', 'encrypted', 2)`); err != nil {
		t.Fatal(err)
	}
	before, err := repo.EnvironmentAccess(ctx, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"first", "same", "different", "access revision", "credential id", "credential revision"} {
		t.Run(scenario, func(t *testing.T) {
			candidate, fingerprint := access, "SHA256:first"
			ssh := *access.SSH
			candidate.SSH = &ssh
			switch scenario {
			case "different":
				fingerprint = "SHA256:other"
			case "access revision":
				candidate.Revision--
			case "credential id":
				candidate.SSH.CredentialId = "other"
			case "credential revision":
				candidate.SSH.CredentialRevision++
			}
			recorded, err := repo.RecordAccessHostKey(ctx, candidate, fingerprint)
			if err != nil || recorded != (scenario == "first" || scenario == "same") {
				t.Fatalf("recorded=%v err=%v", recorded, err)
			}
		})
	}
	after, err := repo.EnvironmentAccess(ctx, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if after.SSH.HostKeyFingerprint != "SHA256:first" {
		t.Fatalf("recorded fingerprint = %q", after.SSH.HostKeyFingerprint)
	}
	after.SSH.HostKeyFingerprint, after.UpdatedAt = before.SSH.HostKeyFingerprint, before.UpdatedAt
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("pin changed unrelated access fields: before=%+v after=%+v", before, after)
	}
	after.SSH.HostIdentityPolicy = model.EnvironmentHostIdentityPolicyStable
	after.SSH.HostKeyFingerprint = ""
	after.Revision++
	if err := repo.UpdateEnvironmentAccess(ctx, after); err != nil {
		t.Fatal(err)
	}
	if recorded, err := repo.RecordAccessHostKey(ctx, before, "SHA256:stale"); err != nil || recorded {
		t.Fatalf("old policy observation recorded=%v err=%v", recorded, err)
	}
	if recorded, err := repo.RecordAccessHostKey(ctx, after, "SHA256:stable"); err != nil || !recorded {
		t.Fatalf("stable policy observation recorded=%v err=%v", recorded, err)
	}
	stored, err := repo.EnvironmentAccess(ctx, after.Id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable || stored.SSH.HostKeyFingerprint != "SHA256:stable" || stored.Revision != after.Revision {
		t.Fatalf("stored stable policy: %+v", stored)
	}
}

func TestEnvironmentNodeAccessAndSingleLocalConstraint(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project One', 'proj-1')`); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	env := model.Environment{
		Id: "env-1", ProjectId: "proj-1", Code: "proj-1",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
	}
	if err := repo.CreateEnvironment(ctx, env); err != nil {
		t.Fatal(err)
	}
	nodeA := "node-a"
	localAccess := model.EnvironmentAccess{
		Id: "acc-local", EnvironmentId: env.Id, Name: "Local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeA, Revision: 1,
	}
	if err := repo.CreateEnvironmentAccess(ctx, localAccess); err != nil {
		t.Fatal(err)
	}
	secondLocal := model.EnvironmentAccess{
		Id: "acc-local-2", EnvironmentId: env.Id, Name: "Local 2",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeA, Revision: 1,
	}
	if err := repo.CreateEnvironmentAccess(ctx, secondLocal); err == nil {
		t.Fatal("expected single-local constraint violation")
	}
	ssh1 := model.EnvironmentAccess{
		Id: "acc-ssh-1", EnvironmentId: env.Id, Name: "SSH LAN",
		TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "10.0.0.10", Port: 22, Username: "deploy", HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
	}
	ssh2 := model.EnvironmentAccess{
		Id: "acc-ssh-2", EnvironmentId: env.Id, Name: "SSH WAN",
		TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "198.51.100.10", Port: 2222, Username: "deploy", HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
	}
	if err := repo.CreateEnvironmentAccess(ctx, ssh1); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateEnvironmentAccess(ctx, ssh2); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{EnvironmentId: env.Id, NodeId: "node-a", AccessId: localAccess.Id}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{EnvironmentId: env.Id, NodeId: "node-b", AccessId: ssh1.Id}); err != nil {
		t.Fatal(err)
	}
	// Upsert node-b to ssh2 without affecting node-a, and verify idempotent re-set with same timestamp.
	fixedAt := time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)
	if err := repo.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{EnvironmentId: env.Id, NodeId: "node-b", AccessId: ssh2.Id, UpdatedAt: fixedAt}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{EnvironmentId: env.Id, NodeId: "node-b", AccessId: ssh2.Id, UpdatedAt: fixedAt}); err != nil {
		t.Fatalf("idempotent SetEnvironmentNodeAccess failed: %v", err)
	}
	bindA, err := repo.EnvironmentNodeAccess(ctx, env.Id, "node-a")
	if err != nil || bindA.AccessId != localAccess.Id {
		t.Fatalf("node-a binding = %+v, err=%v", bindA, err)
	}
	bindB, err := repo.EnvironmentNodeAccess(ctx, env.Id, "node-b")
	if err != nil || bindB.AccessId != ssh2.Id {
		t.Fatalf("node-b binding = %+v, err=%v", bindB, err)
	}
	list, err := repo.ListEnvironmentAccesses(ctx, env.Id)
	if err != nil || len(list) != 3 || list[0].Id != localAccess.Id {
		t.Fatalf("listed accesses = %+v, err=%v", list, err)
	}
	// Verify SetEnvironmentNodeAccess rolls back cleanly and preserves existing bindings on insert failure.
	if err := repo.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{EnvironmentId: env.Id, NodeId: "node-c", AccessId: "missing-access"}); err == nil {
		t.Fatal("expected SetEnvironmentNodeAccess to fail for missing access FK")
	}
	if _, err := repo.EnvironmentNodeAccess(ctx, env.Id, "node-c"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("node-c binding after failed insert = %v, want ErrNotFound", err)
	}
}

func TestDeleteEnvironmentAccessReturnsErrReferencedOnCredentialFK(t *testing.T) {
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('proj-ref', 'Project Ref', 'proj-ref')`); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	fixedAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	env := model.Environment{
		Id: "env-ref", ProjectId: "proj-ref", Code: "proj-ref",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
		TargetRevision: 1, CreatedAt: fixedAt, UpdatedAt: fixedAt,
	}
	if err := repo.CreateEnvironment(ctx, env); err != nil {
		t.Fatal(err)
	}
	sshAccess := model.EnvironmentAccess{
		Id: "acc-ref", EnvironmentId: env.Id, Name: "ssh-ref",
		TargetType: model.EnvironmentTargetTypeSSH,
		SSH:        &model.EnvironmentSSHTarget{Host: "10.0.0.9", Port: 22, Username: "orbit", HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated},
		Revision:   1, CreatedAt: fixedAt, UpdatedAt: fixedAt,
	}
	if err := repo.CreateEnvironmentAccess(ctx, sshAccess); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO environment_credential (id, access_id, public_key, encrypted_private_key, revision) VALUES ('cred-ref', 'acc-ref', 'ssh-ed25519 AAAA', 'cipher', 1)`); err != nil {
		t.Fatal(err)
	}
	err = repo.DeleteEnvironmentAccess(ctx, env.Id, sshAccess.Id)
	if !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("DeleteEnvironmentAccess() error = %v, want ErrReferenced", err)
	}
}
