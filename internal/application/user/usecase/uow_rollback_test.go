//go:build !unit

package usersvc

import (
	"context"
	"testing"

	userdto "github.com/leoninew/pomelo-orbit/internal/application/user/dto"
)

func TestDeleteByActorRollsBackMembershipsAndRolesWhenDeleteUserFails(t *testing.T) {
	service, database := newUserIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()

	created, err := service.Create(ctx, userdto.CreateInput{Username: "rollback-user", Password: "secret1", Email: "rollback@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	var projectId, roleId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM project WHERE code = 'default'`).Scan(&projectId); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM role WHERE code = 'admin'`).Scan(&roleId); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, []any{projectId, created.Id}},
		{`INSERT INTO user_role (user_id, role_id) VALUES (?, ?)`, []any{created.Id, roleId}},
	} {
		if _, err := database.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.ExecContext(ctx, `CREATE TRIGGER fail_delete_user BEFORE DELETE ON user BEGIN SELECT RAISE(ABORT, 'injected delete failure'); END`); err != nil {
		t.Fatal(err)
	}
	adminActor := userdto.Actor{UserId: "administrator", Permissions: []string{"user:write", "role:write"}}
	if err := service.DeleteByActor(ctx, adminActor, created.Id); err == nil {
		t.Fatal("expected injected user delete failure")
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{`SELECT COUNT(*) FROM user WHERE id = ?`, 1},
		{`SELECT COUNT(*) FROM user_role WHERE user_id = ?`, 1},
		{`SELECT COUNT(*) FROM project_member WHERE user_id = ?`, 1},
	} {
		var count int
		if err := database.QueryRowContext(ctx, check.query, created.Id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != check.want {
			t.Fatalf("%s count=%d, want %d (rollback failed)", check.query, count, check.want)
		}
	}
}
