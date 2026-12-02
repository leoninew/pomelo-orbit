package db

import (
	"database/sql"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestCredentialTypeSplitUpgradeAndRollbackPreserveCredentials(t *testing.T) {
	database := openMemoryDb(t)
	const driver = config.DatabaseDriverSQLite
	const projectId = "historical-project"
	if err := MigrateTo(database, driver, 57); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, projectId, "Historical", "historical"); err != nil {
		t.Fatal(err)
	}
	fixtures := []struct {
		id, name, oldType, newType, newSubtype string
		projectId                              sql.NullString
	}{
		{id: "upgrade-github", name: "GitHub", oldType: "github_token", newType: "git", newSubtype: "github_token"},
		{id: "upgrade-gitee", name: "Gitee", oldType: "gitee_token", newType: "git", newSubtype: "gitee_token"},
		{id: "upgrade-gitea", name: "Gitea", oldType: "gitea_token", newType: "git", newSubtype: "gitea_token"},
		{id: "upgrade-ssh", name: "Git SSH", oldType: "git_ssh", newType: "git", newSubtype: "git_ssh"},
		{id: "upgrade-registry", name: "Registry", oldType: "registry_token", newType: "registry", newSubtype: ""},
		{id: "project-credential", name: "Project credential", oldType: "github_token", newType: "github_token", projectId: sql.NullString{String: projectId, Valid: true}},
		{id: "deployment-key", name: "Deployment key", oldType: "deployment_ssh_private_key", newType: "deployment_ssh_private_key"},
	}
	createdAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	for _, fixture := range fixtures {
		if _, err := database.Exec(`INSERT INTO repository_credential (id,name,type,encrypted_data,revision,created_at,updated_at,project_id)
			VALUES (?,?,?,?,3,?,?,?)`, fixture.id, fixture.name, fixture.oldType, "ciphertext-"+fixture.id, createdAt, updatedAt, fixture.projectId); err != nil {
			t.Fatalf("insert %s: %v", fixture.id, err)
		}
	}
	if _, err := database.Exec(`INSERT INTO repository (id,name,code,repository_url,git_credential_id)
		VALUES ('upgrade-repository','Upgrade','upgrade','https://example.test/git','upgrade-github')`); err != nil {
		t.Fatal(err)
	}
	verifyCredentials := func(migrated bool) {
		t.Helper()
		for _, fixture := range fixtures {
			wantType, wantSubtype := fixture.oldType, ""
			if migrated {
				wantType, wantSubtype = fixture.newType, fixture.newSubtype
			}
			var credentialType, subtype, name, encryptedData string
			var projectId sql.NullString
			var revision int64
			var created, updated time.Time
			query := `SELECT type, subtype, name, encrypted_data, revision, created_at, updated_at, project_id FROM repository_credential WHERE id = ?`
			if !migrated {
				query = `SELECT type, '', name, encrypted_data, revision, created_at, updated_at, project_id FROM repository_credential WHERE id = ?`
			}
			if err := database.QueryRow(query, fixture.id).Scan(&credentialType, &subtype, &name, &encryptedData, &revision, &created, &updated, &projectId); err != nil {
				t.Fatalf("read %s: %v", fixture.id, err)
			}
			if credentialType != wantType || subtype != wantSubtype || name != fixture.name || encryptedData != "ciphertext-"+fixture.id || revision != 3 ||
				!created.Equal(createdAt) || !updated.Equal(updatedAt) || projectId != fixture.projectId {
				t.Errorf("credential %s: migrated=%t type=%q subtype=%q name=%q revision=%d project=%+v created=%v updated=%v", fixture.id, migrated, credentialType, subtype, name, revision, projectId, created, updated)
			}
		}
		var bindingCount int
		if err := database.QueryRow(`SELECT COUNT(*) FROM repository r JOIN repository_credential c ON r.git_credential_id=c.id
			WHERE r.id='upgrade-repository' AND c.id='upgrade-github'`).Scan(&bindingCount); err != nil || bindingCount != 1 {
			t.Fatalf("Git credential binding migrated=%t: count=%d err=%v", migrated, bindingCount, err)
		}
	}
	if err := MigrateTo(database, driver, 58); err != nil {
		t.Fatal(err)
	}
	verifyCredentials(true)
	if err := MigrateTo(database, driver, 57); err != nil {
		t.Fatal(err)
	}
	verifyCredentials(false)
}
