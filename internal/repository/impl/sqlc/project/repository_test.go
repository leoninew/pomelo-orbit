package projectrepo

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	_ "modernc.org/sqlite"
)

func openProjectTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, user := range []struct{ id, username string }{
		{"user-1", "alice"},
		{"user-2", "bob"},
	} {
		if _, err := database.Exec(
			`INSERT INTO "user" (id, username, password_hash, status, email, auth_source, created_at, updated_at) VALUES (?, ?, 'hash', 'enabled', ?, 'local', ?, ?)`,
			user.id, user.username, user.username+"@example.test", now, now,
		); err != nil {
			t.Fatal(err)
		}
	}
	return database
}

func TestCreateProjectAtomicityDuplicateCodeAndUpdateNameOnly(t *testing.T) {
	database := openProjectTestDB(t)
	ctx := context.Background()
	store := NewRepository(database)
	now := time.Now().UTC()

	// 1. Atomic CreateProject rolls back project row when member insert fails.
	if _, err := database.Exec(`CREATE TEMP TRIGGER fail_member_insert BEFORE INSERT ON project_member
		WHEN NEW.project_id = 'proj-rollback' BEGIN SELECT RAISE(ABORT, 'member insert rejected'); END`); err != nil {
		t.Fatal(err)
	}
	err := store.CreateProject(ctx, model.Project{
		Id: "proj-rollback", Name: "Rollback", Code: "rollback", IsActive: true, CreatedAt: now, UpdatedAt: now,
	}, "user-1")
	if err == nil {
		t.Fatal("expected rollback error")
	}
	if _, lookupErr := store.Project(ctx, "proj-rollback"); !errors.Is(lookupErr, repository.ErrNotFound) {
		t.Fatalf("rolled-back project must not exist, got err=%v", lookupErr)
	}
	if _, err := database.Exec(`DROP TRIGGER fail_member_insert`); err != nil {
		t.Fatal(err)
	}

	// 2. Successful CreateProject persists project and creator membership.
	project := model.Project{Id: "proj-1", Name: "Alpha", Code: "alpha", IsActive: true, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateProject(ctx, project, "user-1"); err != nil {
		t.Fatal(err)
	}
	member, err := store.IsProjectMember(ctx, project.Id, "user-1")
	if err != nil || !member {
		t.Fatalf("creator membership = %v, err=%v", member, err)
	}

	// 3. Duplicate code translates to repository.ErrDuplicate.
	dupErr := store.CreateProject(ctx, model.Project{
		Id: "proj-dup", Name: "Alpha Two", Code: "alpha", IsActive: true, CreatedAt: now, UpdatedAt: now,
	}, "user-1")
	if !errors.Is(dupErr, repository.ErrDuplicate) {
		t.Fatalf("duplicate code err = %v, want ErrDuplicate", dupErr)
	}

	// 4. UpdateProject updates only name and updated_at (code & is_active remain unchanged).
	if err := store.UpdateProject(ctx, model.Project{Id: project.Id, Name: "Alpha Renamed", Code: "tampered", IsActive: false}); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Project(ctx, project.Id)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "Alpha Renamed" || loaded.Code != "alpha" || !loaded.IsActive {
		t.Fatalf("UpdateProject mutated unexpected fields: %+v", loaded)
	}
}

func TestProjectMembershipIdempotencyRemovalAndRemoveUserFromAllProjects(t *testing.T) {
	database := openProjectTestDB(t)
	ctx := context.Background()
	store := NewRepository(database)
	now := time.Now().UTC()

	for _, item := range []model.Project{
		{Id: "proj-1", Name: "One", Code: "one", IsActive: true, CreatedAt: now, UpdatedAt: now},
		{Id: "proj-2", Name: "Two", Code: "two", IsActive: true, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.CreateProject(ctx, item, "user-1"); err != nil {
			t.Fatal(err)
		}
	}

	// AddProjectMember is idempotent across repeated inserts.
	if err := store.AddProjectMember(ctx, "proj-1", "user-2"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProjectMember(ctx, "proj-1", "user-2"); err != nil {
		t.Fatalf("second AddProjectMember must be idempotent, got %v", err)
	}
	if err := store.AddProjectMember(ctx, "proj-2", "user-2"); err != nil {
		t.Fatal(err)
	}
	members, err := store.ProjectMembers(ctx, "proj-1")
	if err != nil || len(members) != 2 {
		t.Fatalf("members = %+v, err=%v", members, err)
	}

	if err := store.RemoveProjectMember(ctx, "proj-1", "user-2"); err != nil {
		t.Fatal(err)
	}
	members, err = store.ProjectMembers(ctx, "proj-1")
	if err != nil || len(members) != 1 || members[0].Id != "user-1" {
		t.Fatalf("members after remove = %+v, err=%v", members, err)
	}
	soleUser1, err := store.CountSoleMemberProjectsByUser(ctx, "user-1")
	if err != nil || soleUser1 != 1 {
		t.Fatalf("CountSoleMemberProjectsByUser(user-1) = %d, err=%v; want 1", soleUser1, err)
	}
	soleUser2, err := store.CountSoleMemberProjectsByUser(ctx, "user-2")
	if err != nil || soleUser2 != 0 {
		t.Fatalf("CountSoleMemberProjectsByUser(user-2) = %d, err=%v; want 0", soleUser2, err)
	}

	if err := store.RemoveUserFromAllProjects(ctx, "user-2"); err != nil {
		t.Fatal(err)
	}
	list, err := store.ListProjectsByMember(ctx, "user-2")
	if err != nil || len(list) != 0 {
		t.Fatalf("user-2 projects after RemoveUserFromAllProjects = %+v, err=%v", list, err)
	}
}

func TestDeleteProjectCascadesOwnedRowsAndChecksResources(t *testing.T) {
	database := openProjectTestDB(t)
	ctx := context.Background()
	store := NewRepository(database)
	now := time.Now().UTC()

	project := model.Project{Id: "proj-del", Name: "Delete Me", Code: "delete-me", IsActive: false, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateProject(ctx, project, "user-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
		INSERT INTO environment (id, project_id, code, platform, workspace_root, target_revision, created_at, updated_at)
		VALUES ('env-1', 'proj-del', 'delete-me', 'linux', '/srv/orbit', 1, ?, ?);
		INSERT INTO pipeline_run (id, project_id, repository_id, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref, status)
		VALUES ('run-1', 'proj-del', 'repo-1', 'snap-1', 'pipe-1', 'Pipe', 1, 'manual', 'main', 'ran_to_completion');
		INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status)
		VALUES ('stage-1', 'run-1', 's1', 'Build', 'ran_to_completion');
	`, now, now); err != nil {
		t.Fatal(err)
	}
	hasResources, err := store.HasApplicationsOrServices(ctx, project.Id)
	if err != nil || hasResources {
		t.Fatalf("HasApplicationsOrServices = %v, err=%v", hasResources, err)
	}
	if err := store.DeleteProject(ctx, project.Id); err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}
	if _, err := store.Project(ctx, project.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("deleted project still exists: err=%v", err)
	}
	for _, table := range []string{"environment", "pipeline_run", "pipeline_stage_run"} {
		var count int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s count = %d, want 0 after DeleteProject", table, count)
		}
	}
}

func TestDeleteProjectReturnsErrReferencedOnForeignKeyViolation(t *testing.T) {
	database := openProjectTestDB(t)
	ctx := context.Background()
	store := NewRepository(database)
	now := time.Now().UTC()

	project := model.Project{Id: "proj-ref", Name: "Referenced", Code: "referenced", IsActive: false, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateProject(ctx, project, "user-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO application (id, name, code, kind, project_id) VALUES ('app-ref', 'App', 'app', 'standard', 'proj-ref')`); err != nil {
		t.Fatal(err)
	}
	err := store.DeleteProject(ctx, project.Id)
	if !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("DeleteProject() error = %v, want ErrReferenced", err)
	}
}
