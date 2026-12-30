package rolerepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func setupTestRoleDb(t *testing.T) *sql.DB {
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
	if _, err := database.ExecContext(t.Context(), `PRAGMA foreign_keys = ON`); err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	return database
}

func TestCreateRoleParticipatesInCallerRollback(t *testing.T) {
	database := setupTestRoleDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	if _, err := database.ExecContext(ctx, `INSERT INTO permission (id, code, name) VALUES ('perm-1', 'perm:read', 'Read')`); err != nil {
		t.Fatal(err)
	}

	role := model.Role{
		Id:        "role-1",
		Code:      "tester",
		Name:      "Tester",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	sqlTx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	txCtx := tx.WithTx(ctx, sqlTx)

	err = repo.CreateRole(txCtx, role, []string{"perm:read", "perm:non_existent"})
	if !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("expected ErrMissingReference for unknown permission code, got %v", err)
	}
	_ = sqlTx.Rollback()

	var count int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM role WHERE id = 'role-1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected role record to be rolled back, but found count = %d", count)
	}
}

func TestCreateRolePersistsPermissionMapping(t *testing.T) {
	database := setupTestRoleDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	if _, err := database.ExecContext(ctx, `INSERT INTO permission (id, code, name) VALUES ('perm-1', 'perm:read', 'Read')`); err != nil {
		t.Fatal(err)
	}

	role := model.Role{
		Id:   "role-2",
		Code: "developer",
		Name: "Developer",
	}

	if err := repo.CreateRole(ctx, role, []string{"perm:read"}); err != nil {
		t.Fatalf("CreateRole failed: %v", err)
	}

	created, err := repo.RoleById(ctx, "role-2")
	if err != nil {
		t.Fatalf("RoleById failed: %v", err)
	}
	if created.Code != "developer" || created.CreatedAt.IsZero() || created.CreatedAt.Location() != time.UTC {
		t.Fatalf("unexpected created role: %+v", created)
	}

	permCodes, err := repo.RolePermissionCodesByRoleIds(ctx, []string{"role-2"})
	if err != nil {
		t.Fatalf("RolePermissionCodesByRoleIds failed: %v", err)
	}
	if len(permCodes["role-2"]) != 1 || permCodes["role-2"][0] != "perm:read" {
		t.Fatalf("expected perm:read, got %v", permCodes["role-2"])
	}
}

func TestUpdateRoleParticipatesInCallerRollback(t *testing.T) {
	database := setupTestRoleDb(t)
	defer func() { _ = database.Close() }()

	ctx := context.Background()
	repo := NewRepository(database)

	if _, err := database.ExecContext(ctx, `INSERT INTO permission (id, code, name) VALUES ('perm-1', 'perm:read', 'Read')`); err != nil {
		t.Fatal(err)
	}

	role := model.Role{
		Id:        "role-3",
		Code:      "manager",
		Name:      "Manager",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := repo.CreateRole(ctx, role, []string{"perm:read"}); err != nil {
		t.Fatalf("CreateRole failed: %v", err)
	}

	role.Name = "Senior Manager"
	sqlTx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	txCtx := tx.WithTx(ctx, sqlTx)

	err = repo.UpdateRole(txCtx, role, []string{"perm:invalid"})
	if !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("expected ErrMissingReference for unknown permission code, got %v", err)
	}
	_ = sqlTx.Rollback()

	unchanged, err := repo.RoleById(ctx, "role-3")
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Name != "Manager" {
		t.Fatalf("expected role name to remain Manager after rollback, got %s", unchanged.Name)
	}

	permCodes, err := repo.RolePermissionCodesByRoleIds(ctx, []string{"role-3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(permCodes["role-3"]) != 1 || permCodes["role-3"][0] != "perm:read" {
		t.Fatalf("expected perm:read preserved, got %v", permCodes["role-3"])
	}
}

func TestRoleRepositoryStandaloneTxErrorsDeleteAndPagination(t *testing.T) {
	database := setupTestRoleDb(t)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	repo := NewRepository(database)

	if _, err := database.ExecContext(ctx, `INSERT INTO permission (id, code, name) VALUES ('p-1', 'p:one', 'One'), ('p-2', 'p:two', 'Two')`); err != nil {
		t.Fatal(err)
	}

	// Standalone CreateRole rolls back when permission is missing.
	if err := repo.CreateRole(ctx, model.Role{Id: "r-rollback", Code: "rb", Name: "Rollback"}, []string{"p:one", "p:missing"}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("standalone CreateRole missing perm err = %v, want ErrMissingReference", err)
	}
	if _, err := repo.RoleById(ctx, "r-rollback"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("rolled back role should not exist, got %v", err)
	}

	// Create valid role and verify duplicate PK / code / name errors.
	r1 := model.Role{Id: "r-1", Code: "alpha_role", Name: "Alpha Role"}
	if err := repo.CreateRole(ctx, r1, []string{"p:one", "p:two"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateRole(ctx, model.Role{Id: "r-1", Code: "unique_code", Name: "Unique Name"}, nil); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate PK err = %v, want ErrDuplicate", err)
	}
	if err := repo.CreateRole(ctx, model.Role{Id: "r-dup-code", Code: "alpha_role", Name: "Other Name"}, nil); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate code err = %v, want ErrDuplicate", err)
	}
	if err := repo.CreateRole(ctx, model.Role{Id: "r-dup-name", Code: "other_code", Name: "Alpha Role"}, nil); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate name err = %v, want ErrDuplicate", err)
	}

	// Standalone UpdateRole rolls back on missing permission, returns ErrNotFound for missing role.
	r1Bad := r1
	r1Bad.Name = "Should Rollback"
	if err := repo.UpdateRole(ctx, r1Bad, []string{"p:missing"}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("standalone UpdateRole missing perm err = %v, want ErrMissingReference", err)
	}
	if loaded, err := repo.RoleById(ctx, "r-1"); err != nil || loaded.Name != "Alpha Role" {
		t.Fatalf("expected Alpha Role preserved after rollback, got %+v, err=%v", loaded, err)
	}
	if perms, err := repo.RolePermissionCodesByRoleIds(ctx, []string{"r-1"}); err != nil || len(perms["r-1"]) != 2 {
		t.Fatalf("expected 2 permissions preserved after rollback, got %+v, err=%v", perms, err)
	}
	if err := repo.UpdateRole(ctx, model.Role{Id: "r-missing", Code: "x", Name: "X"}, nil); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("UpdateRole missing err = %v, want ErrNotFound", err)
	}

	// DeleteRole missing -> ErrNotFound.
	if err := repo.DeleteRole(ctx, "r-missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("DeleteRole missing err = %v, want ErrNotFound", err)
	}

	// DeleteRole referenced -> ErrReferenced with context AND role_permission preserved!
	if _, err := database.ExecContext(ctx, `INSERT INTO user (id, username, password_hash, status, oauth_provider, oauth_provider_id, email, auth_source) VALUES ('u-ref', 'uref', 'hash', 'enabled', '', '', 'uref@example.test', 'password')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO user_role (user_id, role_id) VALUES ('u-ref', 'r-1')`); err != nil {
		t.Fatal(err)
	}
	err := repo.DeleteRole(ctx, "r-1")
	if !errors.Is(err, repository.ErrReferenced) || !strings.Contains(err.Error(), "delete role r-1") {
		t.Fatalf("DeleteRole referenced err = %v, want contextual ErrReferenced", err)
	}
	if perms, err := repo.RolePermissionCodesByRoleIds(ctx, []string{"r-1"}); err != nil || len(perms["r-1"]) != 2 {
		t.Fatalf("expected role_permission preserved when DeleteRole fails with ErrReferenced, got %+v, err=%v", perms, err)
	}

	// Unassign and delete cleans up both role and role_permission.
	if _, err := database.ExecContext(ctx, `DELETE FROM user_role WHERE user_id = 'u-ref' AND role_id = 'r-1'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteRole(ctx, "r-1"); err != nil {
		t.Fatal(err)
	}
	var rpCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM role_permission WHERE role_id = 'r-1'`).Scan(&rpCount); err != nil {
		t.Fatal(err)
	}
	if rpCount != 0 {
		t.Fatalf("expected 0 orphan role_permission rows, got %d", rpCount)
	}

	// ListRoles search and overflow/out-of-range pagination short-circuit.
	if err := repo.CreateRole(ctx, model.Role{Id: "r-search", Code: "qa_lead", Name: "QA Lead"}, []string{"p:one"}); err != nil {
		t.Fatal(err)
	}
	found, err := repo.ListRoles(ctx, 1, 10, "QA_LEAD")
	if err != nil || found.Total != 1 || len(found.Items) != 1 || found.Items[0].Id != "r-search" {
		t.Fatalf("case-insensitive ListRoles = %+v, err=%v", found, err)
	}
	overflow, err := repo.ListRoles(ctx, math.MaxInt32, 20, "")
	if err != nil || overflow.Total == 0 || len(overflow.Items) != 0 {
		t.Fatalf("overflow ListRoles = %+v, err=%v", overflow, err)
	}
	empty, err := repo.ListRoles(ctx, 1, 10, "does-not-match-anything")
	if err != nil || empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("empty ListRoles = %+v, err=%v", empty, err)
	}
}

func TestRolesByIds(t *testing.T) {
	database := setupTestRoleDb(t)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	repo := NewRepository(database)

	if err := repo.CreateRole(ctx, model.Role{Id: "r-alpha", Code: "alpha", Name: "Alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateRole(ctx, model.Role{Id: "r-beta", Code: "beta", Name: "Beta"}, nil); err != nil {
		t.Fatal(err)
	}

	// Empty and blank-only inputs short-circuit without SQL errors.
	empty, err := repo.RolesByIds(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("RolesByIds(nil) = %+v, err=%v", empty, err)
	}
	blank, err := repo.RolesByIds(ctx, []string{"", ""})
	if err != nil || len(blank) != 0 {
		t.Fatalf("RolesByIds(blank) = %+v, err=%v", blank, err)
	}

	// Multi-value with duplicates and missing IDs returns only existing roles keyed by ID.
	found, err := repo.RolesByIds(ctx, []string{"r-alpha", "r-alpha", "r-missing", "r-beta", ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found["r-alpha"].Code != "alpha" || found["r-beta"].Code != "beta" {
		t.Fatalf("RolesByIds = %+v, want r-alpha and r-beta", found)
	}
	if _, ok := found["r-missing"]; ok {
		t.Fatalf("unexpected r-missing in RolesByIds result: %+v", found)
	}
}
