package userrepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func setupTestUserDb(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	return database
}

func TestSetUserRolesReplacesPermissionMapping(t *testing.T) {
	database := setupTestUserDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	userId := "user-test-1"
	user := model.User{
		Id:           userId,
		Username:     "testuser1",
		PasswordHash: "hash",
		Email:        "test1@example.com",
		Status:       "enabled",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	if _, err := database.ExecContext(ctx, `INSERT INTO role (id, code, name) VALUES ('role-u1', 'viewer', 'Viewer'), ('role-u2', 'editor', 'Editor')`); err != nil {
		t.Fatal(err)
	}

	if err := repo.SetUserRoles(ctx, userId, []string{"role-u1"}); err != nil {
		t.Fatalf("SetUserRoles failed: %v", err)
	}

	roles, err := repo.UserRoles(ctx, userId)
	if err != nil {
		t.Fatalf("UserRoles failed: %v", err)
	}
	if len(roles) != 1 || roles[0] != "viewer" {
		t.Fatalf("expected [viewer], got %v", roles)
	}

	if err := repo.SetUserRoles(ctx, userId, []string{"role-u2"}); err != nil {
		t.Fatalf("SetUserRoles failed: %v", err)
	}

	roles, err = repo.UserRoles(ctx, userId)
	if err != nil {
		t.Fatalf("UserRoles failed: %v", err)
	}
	if len(roles) != 1 || roles[0] != "editor" {
		t.Fatalf("expected [editor], got %v", roles)
	}
}

func TestSetUserRolesParticipatesInCallerRollbackAndOwnAtomicity(t *testing.T) {
	database := setupTestUserDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	userId := "user-test-2"
	user := model.User{
		Id:           userId,
		Username:     "testuser2",
		PasswordHash: "hash",
		Email:        "test2@example.com",
		Status:       "enabled",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	if _, err := database.ExecContext(ctx, `INSERT INTO role (id, code, name) VALUES ('role-init', 'initial_role', 'Initial Role')`); err != nil {
		t.Fatal(err)
	}

	if err := repo.SetUserRoles(ctx, userId, []string{"role-init"}); err != nil {
		t.Fatalf("initial SetUserRoles failed: %v", err)
	}

	// Verify standalone SetUserRoles rolls back atomically on invalid role FK.
	if err := repo.SetUserRoles(ctx, userId, []string{"missing-role"}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("SetUserRoles invalid role err = %v, want ErrMissingReference", err)
	}
	roles, err := repo.UserRoles(ctx, userId)
	if err != nil || len(roles) != 1 || roles[0] != "initial_role" {
		t.Fatalf("expected [initial_role] preserved after atomic rollback, got %v (err=%v)", roles, err)
	}

	// Verify SetUserRoles on nonexistent user fails (FK or Touch 0 rows) without inserting orphan roles.
	if err := repo.SetUserRoles(ctx, "missing-user", []string{"role-init"}); !errors.Is(err, repository.ErrMissingReference) && !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("SetUserRoles missing user err = %v, want ErrMissingReference or ErrNotFound", err)
	}
	if err := repo.SetUserRoles(ctx, "missing-user", []string{}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("SetUserRoles empty roles on missing user err = %v, want ErrNotFound", err)
	}

	// Verify participation in caller transaction rollback on duplicate roleId.
	sqlTx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	txCtx := tx.WithTx(ctx, sqlTx)

	err = repo.SetUserRoles(txCtx, userId, []string{"role-init", "role-init"})
	if !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate roleId err = %v, want ErrDuplicate", err)
	}
	_ = sqlTx.Rollback()

	roles, err = repo.UserRoles(ctx, userId)
	if err != nil || len(roles) != 1 || roles[0] != "initial_role" {
		t.Fatalf("expected [initial_role] preserved after caller rollback, got %v (err=%v)", roles, err)
	}
}

func TestUserRepositoryListSearchOverflowErrorsAndPermissionCounts(t *testing.T) {
	database := setupTestUserDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	baseline, err := repo.ListUsers(ctx, 1, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateUser(ctx, model.User{
		Id: "u-alice", Username: "AliceSmith", PasswordHash: "hash", Status: "enabled", Email: "alice@example.test", AuthSource: "password",
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateUser(ctx, model.User{
		Id: "u-bob", Username: "BobJones", PasswordHash: "hash", Status: "disabled", Email: "bob@example.test", AuthSource: "password",
	}); err != nil {
		t.Fatal(err)
	}

	// Duplicate username & email translate to ErrDuplicate.
	if err := repo.CreateUser(ctx, model.User{
		Id: "u-dup", Username: "AliceSmith", PasswordHash: "hash", Status: "enabled", Email: "unique@example.test", AuthSource: "password",
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate username err = %v, want ErrDuplicate", err)
	}

	// Case-insensitive search.
	found, err := repo.ListUsers(ctx, 1, 10, "ALICE")
	if err != nil || found.Total != 1 || len(found.Items) != 1 || found.Items[0].Id != "u-alice" {
		t.Fatalf("search ALICE = %+v, err=%v", found, err)
	}
	if found.Items[0].CreatedAt.IsZero() || found.Items[0].UpdatedAt.IsZero() {
		t.Fatalf("expected non-zero UTC timestamps on zero-time CreateUser: %+v", found.Items[0])
	}

	// Overflow & out-of-range page short-circuit.
	overflow, err := repo.ListUsers(ctx, math.MaxInt32, 20, "")
	if err != nil || overflow.Total != baseline.Total+2 || len(overflow.Items) != 0 {
		t.Fatalf("overflow page = %+v, err=%v", overflow, err)
	}

	// :execrows ErrNotFound checks.
	if err := repo.UpdateUser(ctx, model.User{Id: "missing", Username: "x", Email: "x@example.test", Status: "enabled"}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("UpdateUser missing err = %v, want ErrNotFound", err)
	}
	if err := repo.SetUserStatus(ctx, "missing", "disabled"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("SetUserStatus missing err = %v, want ErrNotFound", err)
	}
	if err := repo.MarkUserLoggedIn(ctx, "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("MarkUserLoggedIn missing err = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteUser(ctx, "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("DeleteUser missing err = %v, want ErrNotFound", err)
	}

	// Role queries & CountEnabledUsersWithPermission.
	var adminRoleId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM role WHERE code = 'admin'`).Scan(&adminRoleId); err != nil {
		t.Fatal(err)
	}
	baseRoleWriteCount, err := repo.CountEnabledUsersWithPermission(ctx, "role:write")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SetUserRoles(ctx, "u-alice", []string{adminRoleId}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetUserRoles(ctx, "u-bob", []string{adminRoleId}); err != nil {
		t.Fatal(err)
	}
	// Only enabled u-alice increases count; disabled u-bob does not.
	newRoleWriteCount, err := repo.CountEnabledUsersWithPermission(ctx, "role:write")
	if err != nil || newRoleWriteCount != baseRoleWriteCount+1 {
		t.Fatalf("CountEnabledUsersWithPermission = %d, want %d (err=%v)", newRoleWriteCount, baseRoleWriteCount+1, err)
	}

	hasUsers, err := repo.HasUsersWithRole(ctx, adminRoleId)
	if err != nil || !hasUsers {
		t.Fatalf("HasUsersWithRole = %v, %v", hasUsers, err)
	}
	details, err := repo.UserRoleDetails(ctx, "u-alice")
	if err != nil || len(details) != 1 || details[0].Code != "admin" {
		t.Fatalf("UserRoleDetails = %+v, %v", details, err)
	}
	byIds, err := repo.UserRolesByUserIds(ctx, []string{"u-alice", "u-bob"})
	if err != nil || len(byIds["u-alice"]) != 1 || len(byIds["u-bob"]) != 1 {
		t.Fatalf("UserRolesByUserIds = %+v, %v", byIds, err)
	}

	// New UserRoleReader facts for role admin-lockout & self-demotion guards.
	hasEnabled, err := repo.HasEnabledUsersWithRole(ctx, adminRoleId)
	if err != nil || !hasEnabled {
		t.Fatalf("HasEnabledUsersWithRole(admin) = %v, %v", hasEnabled, err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO role (id, code, name) VALUES ('r-backup-admin', 'backup_admin', 'Backup Admin')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO role_permission (role_id, permission_id) SELECT 'r-backup-admin', id FROM permission WHERE code = 'role:write'`); err != nil {
		t.Fatal(err)
	}
	// Disabled user only -> HasEnabledUsersWithRole is false.
	if err := repo.SetUserRoles(ctx, "u-bob", []string{"r-backup-admin"}); err != nil {
		t.Fatal(err)
	}
	if hasEnabled, err := repo.HasEnabledUsersWithRole(ctx, "r-backup-admin"); err != nil || hasEnabled {
		t.Fatalf("HasEnabledUsersWithRole(disabled-only role) = %v, %v, want false", hasEnabled, err)
	}

	// Excluding adminRoleId: no enabled user has role:write via another role yet.
	exclCount, err := repo.CountEnabledUsersWithPermissionExcludingRole(ctx, "role:write", adminRoleId)
	if err != nil || exclCount != 0 {
		t.Fatalf("CountEnabledUsersWithPermissionExcludingRole = %d, %v, want 0", exclCount, err)
	}
	if hasRole, err := repo.UserHasRole(ctx, "u-alice", adminRoleId); err != nil || !hasRole {
		t.Fatalf("UserHasRole(u-alice, admin) = %v, %v", hasRole, err)
	}
	if hasRole, err := repo.UserHasRole(ctx, "u-alice", "r-backup-admin"); err != nil || hasRole {
		t.Fatalf("UserHasRole(u-alice, backup) = %v, %v", hasRole, err)
	}
	if hasOther, err := repo.UserHasPermissionExcludingRole(ctx, "u-alice", "role:write", adminRoleId); err != nil || hasOther {
		t.Fatalf("UserHasPermissionExcludingRole before backup role = %v, %v, want false", hasOther, err)
	}

	// Assign u-alice the backup admin role as well.
	if err := repo.SetUserRoles(ctx, "u-alice", []string{adminRoleId, "r-backup-admin"}); err != nil {
		t.Fatal(err)
	}
	if exclCount, err := repo.CountEnabledUsersWithPermissionExcludingRole(ctx, "role:write", adminRoleId); err != nil || exclCount != 1 {
		t.Fatalf("CountEnabledUsersWithPermissionExcludingRole after backup = %d, %v, want 1", exclCount, err)
	}
	if hasOther, err := repo.UserHasPermissionExcludingRole(ctx, "u-alice", "role:write", adminRoleId); err != nil || !hasOther {
		t.Fatalf("UserHasPermissionExcludingRole after backup = %v, %v, want true", hasOther, err)
	}
}
