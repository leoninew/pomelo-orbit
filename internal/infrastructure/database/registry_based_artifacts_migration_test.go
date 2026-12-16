package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestRegistryBasedArtifactsMigrationRoundTrip(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	const driver = config.DatabaseDriverSQLite

	if err := MigrateTo(database, driver, 65); err != nil {
		t.Fatal(err)
	}

	seedStatements := []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project One', 'project-one')`,
		`INSERT INTO repository_credential (id, name, type, encrypted_data) VALUES ('cred-reg', 'RegCred', 'registry', 'ciphertext')`,
		`INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES
			('reg-team', 'TeamRegistry', 'registry.example.test:5000', 'team', 'cred-reg'),
			('reg-hub', 'DockerHub', 'index.docker.io', '', 'cred-reg')`,
		`INSERT INTO pipeline_run (
			id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name,
			pipeline_version, trigger, repository_ref, variables_snapshot, status
		) VALUES ('run-1', 'proj-1', 'repo-1', 'RepoOne', 'snap-1', 'pipe-1', 'PipeOne', 1, 'manual', 'main', '[]', 'ran_to_completion')`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, value, value_format
		) VALUES ('art-cmd', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'command', 'commit', '0123456789abcdef0123456789abcdef01234567', 'git_object_id')`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, location
		) VALUES ('art-file', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'file', 'report', 'dist/report.txt')`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, image_ref, local_image_sha256, source_artifact_id
		) VALUES ('art-local', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'docker_image', 'local-app', 'local-app:dev', 'sha256:local111', 'art-cmd')`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, image_ref, local_image_sha256, source_artifact_id,
			artifact_registry_id, artifact_registry_name
		) VALUES (
			'art-pushed-live', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', 'docker_image', 'api-image', 'registry.example.test:5000/team/api:run-1', 'sha256:live222', 'art-cmd',
			'reg-team', 'TeamRegistry'
		)`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, image_ref, local_image_sha256, source_artifact_id,
			artifact_registry_id, artifact_registry_name
		) VALUES (
			'art-pushed-hub', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', 'docker_image', 'worker-image', 'docker.io/library/worker:run-1', 'sha256:hub333', 'art-cmd',
			'reg-hub', 'DockerHub'
		)`,
		`INSERT INTO artifact (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, image_ref, local_image_sha256, source_artifact_id,
			artifact_registry_id, artifact_registry_name
		) VALUES (
			'art-pushed-deleted-reg', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', 'docker_image', 'web-image', 'ghcr.io/org/team/web:run-1', 'sha256:del444', 'art-cmd',
			NULL, 'DeletedRegistry'
		)`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('app-1', 'proj-1', 'App', 'app', 'standard')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-1', 'app-1', 'v1', 'unpublished')`,
		`INSERT INTO version_component (
			id, version_id, name, image, artifact_id, artifact_name, artifact_image_ref, artifact_local_image_sha256, artifact_source_commit_sha, pull_policy
		) VALUES
			('vc-pushed', 'ver-1', 'api', 'registry.example.test:5000/team/api:run-1', 'art-pushed-live', 'api-image', 'registry.example.test:5000/team/api:run-1', 'sha256:live222', '0123456789abcdef0123456789abcdef01234567', 'missing'),
			('vc-local', 'ver-1', 'local', 'local-app:dev', 'art-local', 'local-app', 'local-app:dev', 'sha256:local111', '0123456789abcdef0123456789abcdef01234567', 'missing')`,
	}
	for _, stmt := range seedStatements {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed statement %q: %v", stmt, err)
		}
	}

	if err := MigrateTo(database, driver, 66); err != nil {
		t.Fatalf("migrate 65 -> 66: %v", err)
	}

	// Old artifact table must be dropped.
	var oldTableCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'artifact'`).Scan(&oldTableCount); err != nil {
		t.Fatal(err)
	}
	if oldTableCount != 0 {
		t.Fatalf("old artifact table still exists: count=%d", oldTableCount)
	}

	// Verify pushed artifacts migrated into registry_artifact with coordinates and commit SHA.
	type wantArtifact struct {
		registryId   sql.NullString
		registryName string
		host         string
		namespace    string
		imageName    string
		tag          string
		imageRef     string
		commitSha    string
	}
	wants := map[string]wantArtifact{
		"art-pushed-live": {
			registryId:   sql.NullString{String: "reg-team", Valid: true},
			registryName: "TeamRegistry",
			host:         "registry.example.test:5000",
			namespace:    "team",
			imageName:    "api",
			tag:          "run-1",
			imageRef:     "registry.example.test:5000/team/api:run-1",
			commitSha:    "0123456789abcdef0123456789abcdef01234567",
		},
		"art-pushed-hub": {
			registryId:   sql.NullString{String: "reg-hub", Valid: true},
			registryName: "DockerHub",
			host:         "index.docker.io",
			namespace:    "",
			imageName:    "worker",
			tag:          "run-1",
			imageRef:     "docker.io/library/worker:run-1",
			commitSha:    "0123456789abcdef0123456789abcdef01234567",
		},
		"art-pushed-deleted-reg": {
			registryId:   sql.NullString{},
			registryName: "DeletedRegistry",
			host:         "ghcr.io",
			namespace:    "org/team",
			imageName:    "web",
			tag:          "run-1",
			imageRef:     "ghcr.io/org/team/web:run-1",
			commitSha:    "0123456789abcdef0123456789abcdef01234567",
		},
	}
	var regArtifactCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM registry_artifact`).Scan(&regArtifactCount); err != nil {
		t.Fatal(err)
	}
	if regArtifactCount != len(wants) {
		t.Fatalf("registry_artifact count = %d, want %d", regArtifactCount, len(wants))
	}
	for id, want := range wants {
		var regId, commitSha, remoteDigest sql.NullString
		var regName, host, namespace, imageName, tag, imageRef string
		if err := database.QueryRow(`
			SELECT artifact_registry_id, artifact_registry_name, registry_host, registry_namespace,
			       image_name, tag, image_ref, remote_digest, source_commit_sha
			FROM registry_artifact WHERE id = ?
		`, id).Scan(&regId, &regName, &host, &namespace, &imageName, &tag, &imageRef, &remoteDigest, &commitSha); err != nil {
			t.Fatalf("load registry_artifact %s: %v", id, err)
		}
		if regId != want.registryId || regName != want.registryName || host != want.host || namespace != want.namespace ||
			imageName != want.imageName || tag != want.tag || imageRef != want.imageRef || remoteDigest.Valid ||
			!commitSha.Valid || commitSha.String != want.commitSha {
			t.Fatalf("migrated %s = (regId=%v regName=%q host=%q ns=%q img=%q tag=%q ref=%q digest=%v sha=%v), want %+v",
				id, regId, regName, host, namespace, imageName, tag, imageRef, remoteDigest, commitSha, want)
		}
	}

	// Verify command, file, and local docker_image migrated to pipeline_run_output with source_output_id preserved.
	var outputCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_run_output`).Scan(&outputCount); err != nil {
		t.Fatal(err)
	}
	if outputCount != 3 {
		t.Fatalf("pipeline_run_output count = %d, want 3", outputCount)
	}
	var localSourceOutputId sql.NullString
	if err := database.QueryRow(`SELECT source_output_id FROM pipeline_run_output WHERE id = 'art-local'`).Scan(&localSourceOutputId); err != nil {
		t.Fatal(err)
	}
	if !localSourceOutputId.Valid || localSourceOutputId.String != "art-cmd" {
		t.Fatalf("local image source_output_id = %v, want art-cmd", localSourceOutputId)
	}

	// Verify version_component.artifact_id cleanup.
	var pushedVcArtifactId, localVcArtifactId, localVcArtifactName sql.NullString
	if err := database.QueryRow(`SELECT artifact_id FROM version_component WHERE id = 'vc-pushed'`).Scan(&pushedVcArtifactId); err != nil {
		t.Fatal(err)
	}
	if !pushedVcArtifactId.Valid || pushedVcArtifactId.String != "art-pushed-live" {
		t.Fatalf("vc-pushed artifact_id = %v, want art-pushed-live", pushedVcArtifactId)
	}
	if err := database.QueryRow(`SELECT artifact_id, artifact_name FROM version_component WHERE id = 'vc-local'`).Scan(&localVcArtifactId, &localVcArtifactName); err != nil {
		t.Fatal(err)
	}
	if localVcArtifactId.Valid || !localVcArtifactName.Valid || localVcArtifactName.String != "local-app" {
		t.Fatalf("vc-local after migration: artifact_id=%v artifact_name=%v", localVcArtifactId, localVcArtifactName)
	}

	// Foreign key integrity check.
	rows, err := database.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		_ = rows.Close()
		t.Fatal("foreign_key_check failed after 65 -> 66")
	}
	_ = rows.Close()

	// Roll back 66 -> 65 and verify lossless restoration.
	if err := MigrateTo(database, driver, 65); err != nil {
		t.Fatalf("rollback 66 -> 65: %v", err)
	}
	var restoredCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM artifact`).Scan(&restoredCount); err != nil {
		t.Fatal(err)
	}
	if restoredCount != 6 {
		t.Fatalf("restored artifact count = %d, want 6", restoredCount)
	}
	for _, check := range []struct {
		id         string
		wantSource string
	}{
		{id: "art-local", wantSource: "art-cmd"},
		{id: "art-pushed-live", wantSource: "art-cmd"},
		{id: "art-pushed-deleted-reg", wantSource: "art-cmd"},
	} {
		var sourceId sql.NullString
		if err := database.QueryRow(`SELECT source_artifact_id FROM artifact WHERE id = ?`, check.id).Scan(&sourceId); err != nil {
			t.Fatalf("load restored %s: %v", check.id, err)
		}
		if !sourceId.Valid || sourceId.String != check.wantSource {
			t.Fatalf("restored %s source_artifact_id = %v, want %q", check.id, sourceId, check.wantSource)
		}
	}
	var newTables int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('registry_artifact', 'pipeline_run_output')`).Scan(&newTables); err != nil {
		t.Fatal(err)
	}
	if newTables != 0 {
		t.Fatalf("new tables still exist after rollback: %d", newTables)
	}
}
