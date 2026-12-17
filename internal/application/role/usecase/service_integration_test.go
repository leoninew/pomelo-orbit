//go:build !unit

package rolesvc

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	roledto "github.com/leoninew/pomelo-orbit/internal/application/role/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	rolerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/role"
	userrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/user"
)

func TestRoleServiceCreateUpdateAndDelete(t *testing.T) {
	service, database := newRoleIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	description := "Audit users"

	created, err := service.Create(ctx, roledto.SaveInput{Code: "auditor", Name: "Auditor", Description: &description, PermissionCodes: []string{" user:read ", "role:read"}})
	if err != nil {
		t.Fatal(err)
	}
	if created.Role.Id == "" || created.Role.Code != "auditor" || created.Role.Name != "Auditor" || created.Role.Description == nil || *created.Role.Description != description {
		t.Fatalf("unexpected created role: %+v", created)
	}
	if len(created.PermissionCodes) != 2 || created.PermissionCodes[0] != "role:read" || created.PermissionCodes[1] != "user:read" {
		t.Fatalf("expected normalized sorted created permissions, got %+v", created.PermissionCodes)
	}
	updated, err := service.UpdateByActor(ctx, roledto.Actor{}, created.Role.Id, roledto.SaveInput{Code: "auditor", Name: "Auditor Updated", PermissionCodes: []string{"role:read", "user:read"}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role.Name != "Auditor Updated" || updated.Role.Description != nil {
		t.Fatalf("unexpected updated role: %+v", updated.Role)
	}
	permissions, err := rolerepo.NewRepository(database).RolePermissionCodesByRoleIds(ctx, []string{updated.Role.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(permissions[updated.Role.Id]) != 2 || permissions[updated.Role.Id][0] != "role:read" || permissions[updated.Role.Id][1] != "user:read" {
		t.Fatalf("unexpected role permissions: %+v", permissions)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO user (id, username, password_hash, status, oauth_provider, oauth_provider_id, email, auth_source, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`, "assigned-user", "assigned", "hash", "enabled", "", "", "assigned@example.test", "password"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO user_role (user_id, role_id) VALUES (?, ?)`, "assigned-user", updated.Role.Id); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, updated.Role.Id); err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected assigned Role deletion validation error, got %v", err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM role WHERE id = ?`, updated.Role.Id); err == nil {
		t.Fatal("expected database to reject deleting an assigned Role")
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM user_role WHERE user_id = ? AND role_id = ?`, "assigned-user", updated.Role.Id); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, updated.Role.Id); err != nil {
		t.Fatal(err)
	}
}

func TestRoleServiceIntegrationPreventsSelfDemotionAndLastAdminLockout(t *testing.T) {
	service, database := newRoleIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := t.Context()

	var adminRoleId, adminUserId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM role WHERE code = 'admin'`).Scan(&adminRoleId); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT user_id FROM user_role WHERE role_id = ? LIMIT 1`, adminRoleId).Scan(&adminUserId); err != nil {
		t.Fatal(err)
	}

	// Self-demotion: seeded admin tries to drop role:write from their only admin role -> 400.
	_, err := service.UpdateByActor(ctx, roledto.Actor{UserId: adminUserId, Permissions: []string{"role:write", "user:write"}}, adminRoleId, roledto.SaveInput{
		Code:            "admin",
		Name:            "Administrator",
		PermissionCodes: []string{"role:read", "user:write"},
	})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("self-demotion err = %v, want KindValidation", err)
	}

	// Last enabled admin lockout: another actor (not holding adminRoleId) tries to drop role:write -> 409.
	_, err = service.UpdateByActor(ctx, roledto.Actor{UserId: "external-actor", Permissions: []string{"role:write"}}, adminRoleId, roledto.SaveInput{
		Code:            "admin",
		Name:            "Administrator",
		PermissionCodes: []string{"role:read", "user:write"},
	})
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("last enabled admin lockout err = %v, want KindConflict", err)
	}
}

func newRoleIntegrationService(t *testing.T) (Service, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	return New(rolerepo.NewRepository(database), userrepo.NewRepository(database)), database
}
