//go:build !unit

package usersvc

import (
	"context"
	"database/sql"
	"testing"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	projectsvc "github.com/leoninew/pomelo-orbit/internal/application/project/usecase"
	userdto "github.com/leoninew/pomelo-orbit/internal/application/user/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
	rolerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/role"
	userrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/user"
)

func TestUserServiceCreateUpdateStatusAndDelete(t *testing.T) {
	service, database := newUserIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	email := "Operator@example.test"

	created, err := service.Create(ctx, userdto.CreateInput{Username: " operator ", Password: "secret1", Email: email})
	if err != nil {
		t.Fatal(err)
	}
	if created.Id == "" || created.Username != "operator" || created.Status != "enabled" || created.Email != "operator@example.test" {
		t.Fatalf("unexpected created user: %+v", created)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("secret1")); err != nil {
		t.Fatal(err)
	}
	operatorActor := userdto.Actor{UserId: "administrator", Permissions: []string{"user:write"}}
	updated, err := service.UpdateByActor(ctx, operatorActor, created.Id, userdto.UpdateInput{Username: stringPtr("operator2"), Email: stringPtr("operator2@example.test"), Password: stringPtr("newpass1"), Status: stringPtr("disabled")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.User.Username != "operator2" || updated.User.Email != "operator2@example.test" || updated.User.Status != "disabled" {
		t.Fatalf("unexpected updated user: %+v", updated.User)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(updated.User.PasswordHash), []byte("newpass1")); err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatusByActor(ctx, operatorActor, updated.User.Id, "enabled"); err != nil {
		t.Fatal(err)
	}
	var projectId, roleId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM project WHERE code = 'default'`).Scan(&projectId); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM role WHERE code = 'admin'`).Scan(&roleId); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, []any{projectId, updated.User.Id}},
		{`INSERT INTO user_role (user_id, role_id) VALUES (?, ?)`, []any{updated.User.Id, roleId}},
		{`INSERT INTO login_history (id, user_id, username, success) VALUES (?, ?, ?, ?)`, []any{"login-history-1", updated.User.Id, updated.User.Username, true}},
	} {
		if _, err := database.ExecContext(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	// Non-role:write actor cannot edit/disable/delete admin-roled user.
	if _, err := service.UpdateByActor(ctx, operatorActor, updated.User.Id, userdto.UpdateInput{Email: stringPtr("hijack@example.test")}); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("user:write-only update admin email err = %v, want forbidden", err)
	}
	if err := service.SetStatusByActor(ctx, operatorActor, updated.User.Id, "disabled"); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("user:write-only disable admin err = %v, want forbidden", err)
	}
	if err := service.DeleteByActor(ctx, operatorActor, updated.User.Id); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("user:write-only delete admin err = %v, want forbidden", err)
	}

	// Admin actor with role:write can delete another admin when seeded default admin still exists.
	adminActor := userdto.Actor{UserId: "administrator", Permissions: []string{"user:write", "role:write"}}
	if err := service.DeleteByActor(ctx, adminActor, updated.User.Id); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{`SELECT COUNT(*) FROM user WHERE id = ?`, 0},
		{`SELECT COUNT(*) FROM user_role WHERE user_id = ?`, 0},
		{`SELECT COUNT(*) FROM project_member WHERE user_id = ?`, 0},
		{`SELECT COUNT(*) FROM login_history WHERE user_id = ?`, 1},
	} {
		var count int
		if err := database.QueryRowContext(ctx, check.query, updated.User.Id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != check.want {
			t.Fatalf("%s count=%d, want %d", check.query, count, check.want)
		}
	}
}

func TestUserServiceSecurityLockoutAndSoleProjectMemberIntegration(t *testing.T) {
	service, database := newUserIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()

	var seededAdminId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM user WHERE username = 'admin'`).Scan(&seededAdminId); err != nil {
		t.Fatal(err)
	}
	adminActor := userdto.Actor{UserId: seededAdminId, Permissions: []string{"user:write", "role:write"}}
	otherAdminActor := userdto.Actor{UserId: "other-admin", Permissions: []string{"user:write", "role:write"}}

	// Cannot self-demote.
	if _, err := service.SetRoles(ctx, adminActor, seededAdminId, []string{}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("self-demote err = %v, want conflict", err)
	}
	// Cannot disable or delete the last enabled admin.
	if err := service.SetStatusByActor(ctx, otherAdminActor, seededAdminId, "disabled"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("disable last admin err = %v, want conflict", err)
	}
	if err := service.DeleteByActor(ctx, otherAdminActor, seededAdminId); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("delete last admin err = %v, want conflict", err)
	}

	// Cannot delete user who is the sole member of a project, and user_role must remain untouched.
	soloUser, err := service.Create(ctx, userdto.CreateInput{Username: "solomember", Password: "secret1", Email: "solo@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('proj-solo', 'Solo Project', 'proj-solo')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES ('proj-solo', ?)`, soloUser.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO role (id, code, name) VALUES ('role-solo', 'solo_role', 'Solo Role')`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetRoles(ctx, adminActor, soloUser.Id, []string{"role-solo"}); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteByActor(ctx, adminActor, soloUser.Id); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("delete sole project member err = %v, want conflict", err)
	}
	var roleCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_role WHERE user_id = ?`, soloUser.Id).Scan(&roleCount); err != nil || roleCount != 1 {
		t.Fatalf("user_role must remain intact after failed delete: count=%d err=%v", roleCount, err)
	}
}

func TestUserServiceRejectsDuplicateUsernameAndEmail(t *testing.T) {
	service, database := newUserIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	email := "operator@example.test"
	if _, err := service.Create(ctx, userdto.CreateInput{Username: "operator", Password: "secret1", Email: email}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, userdto.CreateInput{Username: "operator", Password: "secret1", Email: "other@example.test"}); err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("expected duplicate username conflict, got %v", err)
	}
	if _, err := service.Create(ctx, userdto.CreateInput{Username: "operator2", Password: "secret1", Email: email}); err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("expected duplicate email conflict, got %v", err)
	}
}

func newUserIntegrationService(t *testing.T) (Service, *sql.DB) {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	userStore := userrepo.NewRepository(database)
	projectService := projectsvc.New(
		projectrepo.NewRepository(database),
		userStore,
	)
	return New(userStore, rolerepo.NewRepository(database), projectService).WithTransactionRunner(tx.NewTransactionRunner(database)), database
}

func stringPtr(value string) *string {
	return &value
}
