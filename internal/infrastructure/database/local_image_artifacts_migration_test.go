package db

import (
	"database/sql"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestLocalImageArtifactsMigrationRoundTrip(t *testing.T) {
	database := openMemoryDb(t)
	database.SetMaxOpenConns(1)
	const driver = config.DatabaseDriverSQLite

	if err := MigrateTo(database, driver, 67); err != nil {
		t.Fatalf("migrate to 67: %v", err)
	}

	const commitSha = "0123456789abcdef0123456789abcdef01234567"
	seedStatements := []string{
		`PRAGMA foreign_keys = ON`,
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project One', 'project-one')`,
		`INSERT INTO repository_credential (id, name, type, encrypted_data) VALUES ('cred-reg', 'RegCred', 'registry', 'ciphertext')`,
		`INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES ('reg-team', 'TeamRegistry', 'registry.example.test:5000', 'team', 'cred-reg')`,
		`INSERT INTO pipeline_run (
			id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name,
			pipeline_version, trigger, repository_ref, variables_snapshot, status
		) VALUES ('run-1', 'proj-1', 'repo-1', 'RepoOne', 'snap-1', 'pipe-1', 'PipeOne', 1, 'manual', 'main', '[]', 'ran_to_completion')`,
		`INSERT INTO registry_artifact (
			id, project_id, artifact_registry_id, artifact_registry_name, registry_host, registry_namespace,
			image_name, tag, image_ref, remote_digest, local_image_sha256, name,
			pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, source_commit_sha
		) VALUES (
			'art-reg-1', 'proj-1', 'reg-team', 'TeamRegistry', 'registry.example.test:5000', 'team',
			'api', 'v1', 'registry.example.test:5000/team/api:v1', 'sha256:remote111', 'sha256:reglocal1', 'api-image',
			'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', '` + commitSha + `'
		)`,
		`INSERT INTO pipeline_run_output (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, value, value_format
		) VALUES (
			'out-cmd-1', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', 'command', 'commit', '` + commitSha + `', 'git_object_id'
		)`,
		`INSERT INTO pipeline_run_output (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, location
		) VALUES (
			'out-file-1', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne',
			'stage-1', 'Build', 'file', 'report', 'dist/report.txt'
		)`,
		`INSERT INTO pipeline_run_output (
			id, project_id, pipeline_run_id, repository_id, repository_name, pipeline_id, pipeline_name,
			pipeline_stage_id, stage_name, collector, name, image_ref, local_image_sha256, source_output_id
		) VALUES
			('out-img-simple', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'docker_image', 'app-image', 'app:dev', 'sha256:local1', 'out-cmd-1'),
			('out-img-ns', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'docker_image', 'ns-image', 'local/app:v1', 'sha256:local2', 'out-cmd-1'),
			('out-img-port-tag', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-1', 'Build', 'docker_image', 'port-tag-image', 'localhost:5000/team/app:v1', 'sha256:local3', 'out-cmd-1'),
			('out-img-port-notag', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-2', 'Build', 'docker_image', 'port-notag-image', 'localhost:5000/app', 'sha256:local4', NULL),
			('out-img-bare', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-2', 'Build', 'docker_image', 'bare-image', 'app', 'sha256:local5', NULL),
			('out-img-digest', 'proj-1', 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-2', 'Build', 'docker_image', 'digest-image', 'app@sha256:deadbeef', 'sha256:local6', 'out-cmd-1'),
			('out-img-empty-ref', NULL, 'run-1', 'repo-1', 'RepoOne', 'pipe-1', 'PipeOne', 'stage-2', 'Build', 'docker_image', 'fallback-name', '', 'sha256:local7', NULL)`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('app-1', 'proj-1', 'App', 'app', 'standard')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-src', 'app-1', 'v1', 'published')`,
		`INSERT INTO version (id, application_id, label, status, created_from_version_id) VALUES ('ver-gen', 'app-1', 'v2', 'unpublished', 'ver-src')`,
		`INSERT INTO pipeline_run_version_binding (
			pipeline_run_id, application_id, application_name, source_version_id, source_version_label, generated_version_id, generated_version_label
		) VALUES ('run-1', 'app-1', 'App', 'ver-src', 'v1', 'ver-gen', 'v2')`,
		`INSERT INTO version_component (
			id, version_id, name, image, artifact_id, artifact_name, artifact_image_ref, artifact_local_image_sha256, artifact_source_commit_sha, pull_policy
		) VALUES
			('vc-reg', 'ver-gen', 'api', 'registry.example.test:5000/team/api:v1', 'art-reg-1', 'api-image', 'registry.example.test:5000/team/api:v1', 'sha256:reglocal1', '` + commitSha + `', 'missing'),
			('vc-local', 'ver-gen', 'local-app', 'app:dev', NULL, 'app-image', 'app:dev', 'sha256:local1', '` + commitSha + `', 'missing'),
			('vc-unmatched', 'ver-gen', 'other', 'other:v1', NULL, 'other', 'other:v1', 'sha256:missing', NULL, 'missing')`,
	}
	for _, stmt := range seedStatements {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed statement %q: %v", stmt, err)
		}
	}

	assertUpState := func(phase string) {
		t.Helper()

		var totalArtifacts int
		if err := database.QueryRow(`SELECT COUNT(*) FROM registry_artifact`).Scan(&totalArtifacts); err != nil {
			t.Fatalf("%s: count registry_artifact: %v", phase, err)
		}
		if totalArtifacts != 8 {
			t.Fatalf("%s: registry_artifact count = %d, want 8", phase, totalArtifacts)
		}

		// Existing registry artifact keeps storage_type = 'registry'.
		var regStorageType, regName, regHost, regNs string
		var regId, regDigest sql.NullString
		if err := database.QueryRow(`
			SELECT storage_type, artifact_registry_id, artifact_registry_name, registry_host, registry_namespace, remote_digest
			FROM registry_artifact WHERE id = 'art-reg-1'
		`).Scan(&regStorageType, &regId, &regName, &regHost, &regNs, &regDigest); err != nil {
			t.Fatalf("%s: load art-reg-1: %v", phase, err)
		}
		if regStorageType != "registry" || !regId.Valid || regId.String != "reg-team" ||
			regName != "TeamRegistry" || regHost != "registry.example.test:5000" || regNs != "team" ||
			!regDigest.Valid || regDigest.String != "sha256:remote111" {
			t.Fatalf("%s: art-reg-1 mutated: type=%q regId=%v regName=%q host=%q ns=%q digest=%v",
				phase, regStorageType, regId, regName, regHost, regNs, regDigest)
		}

		type wantLocal struct {
			projectId string
			imageName string
			tag       string
			imageRef  string
			commitSha sql.NullString
		}
		wants := map[string]wantLocal{
			"out-img-simple":     {projectId: "proj-1", imageName: "app", tag: "dev", imageRef: "app:dev", commitSha: sql.NullString{String: commitSha, Valid: true}},
			"out-img-ns":         {projectId: "proj-1", imageName: "local/app", tag: "v1", imageRef: "local/app:v1", commitSha: sql.NullString{String: commitSha, Valid: true}},
			"out-img-port-tag":   {projectId: "proj-1", imageName: "localhost:5000/team/app", tag: "v1", imageRef: "localhost:5000/team/app:v1", commitSha: sql.NullString{String: commitSha, Valid: true}},
			"out-img-port-notag": {projectId: "proj-1", imageName: "localhost:5000/app", tag: "", imageRef: "localhost:5000/app"},
			"out-img-bare":       {projectId: "proj-1", imageName: "app", tag: "", imageRef: "app"},
			"out-img-digest":     {projectId: "proj-1", imageName: "app", tag: "", imageRef: "app@sha256:deadbeef", commitSha: sql.NullString{String: commitSha, Valid: true}},
			"out-img-empty-ref":  {projectId: "proj-1", imageName: "fallback-name", tag: "", imageRef: ""},
		}
		for id, want := range wants {
			var projectId, storageType, artifactRegName, host, ns, imageName, tag, imageRef string
			var artifactRegId, remoteDigest, gotCommitSha sql.NullString
			if err := database.QueryRow(`
				SELECT project_id, storage_type, artifact_registry_id, artifact_registry_name,
				       registry_host, registry_namespace, image_name, tag, image_ref, remote_digest, source_commit_sha
				FROM registry_artifact WHERE id = ?
			`, id).Scan(&projectId, &storageType, &artifactRegId, &artifactRegName, &host, &ns, &imageName, &tag, &imageRef, &remoteDigest, &gotCommitSha); err != nil {
				t.Fatalf("%s: load migrated local artifact %s: %v", phase, id, err)
			}
			if projectId != want.projectId || storageType != "local" || artifactRegId.Valid ||
				artifactRegName != "" || host != "" || ns != "" || remoteDigest.Valid ||
				imageName != want.imageName || tag != want.tag || imageRef != want.imageRef || gotCommitSha != want.commitSha {
				t.Fatalf("%s: local artifact %s = (proj=%q type=%q regId=%v regName=%q host=%q ns=%q img=%q tag=%q ref=%q digest=%v sha=%v), want %+v",
					phase, id, projectId, storageType, artifactRegId, artifactRegName, host, ns, imageName, tag, imageRef, remoteDigest, gotCommitSha, want)
			}
		}

		// pipeline_run_output retains only command and file rows.
		var outputCount, dockerImageOutputs int
		if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_run_output`).Scan(&outputCount); err != nil {
			t.Fatalf("%s: count pipeline_run_output: %v", phase, err)
		}
		if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_run_output WHERE collector = 'docker_image'`).Scan(&dockerImageOutputs); err != nil {
			t.Fatalf("%s: count docker_image outputs: %v", phase, err)
		}
		if outputCount != 2 || dockerImageOutputs != 0 {
			t.Fatalf("%s: pipeline_run_output total=%d docker_image=%d, want 2 and 0", phase, outputCount, dockerImageOutputs)
		}

		// version_component.artifact_id backfill check.
		for id, wantArtifactId := range map[string]sql.NullString{
			"vc-reg":       {String: "art-reg-1", Valid: true},
			"vc-local":     {String: "out-img-simple", Valid: true},
			"vc-unmatched": {},
		} {
			var got sql.NullString
			if err := database.QueryRow(`SELECT artifact_id FROM version_component WHERE id = ?`, id).Scan(&got); err != nil {
				t.Fatalf("%s: load version_component %s: %v", phase, id, err)
			}
			if got != wantArtifactId {
				t.Fatalf("%s: version_component %s artifact_id = %v, want %v", phase, id, got, wantArtifactId)
			}
		}

		assertNoForeignKeyViolations(t, database, phase)
	}

	// 67 -> 68
	if err := MigrateTo(database, driver, 68); err != nil {
		t.Fatalf("migrate 67 -> 68: %v", err)
	}
	assertUpState("after 67 -> 68")

	// CHECK constraint must reject invalid storage_type values.
	if _, err := database.Exec(`
		INSERT INTO registry_artifact (
			id, project_id, storage_type, artifact_registry_name, registry_host, registry_namespace,
			image_name, tag, image_ref, local_image_sha256, name, pipeline_run_id, pipeline_stage_id, stage_name
		) VALUES (
			'art-bad', 'proj-1', 'invalid', '', '', '',
			'app', 'v1', 'app:v1', 'sha256:bad', 'bad', 'run-1', 'stage-1', 'Build'
		)
	`); err == nil {
		t.Fatal("expected CHECK constraint to reject invalid storage_type")
	}

	// 68 -> 67 rollback
	if err := MigrateTo(database, driver, 67); err != nil {
		t.Fatalf("rollback 68 -> 67: %v", err)
	}
	var storageTypeCols int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('registry_artifact') WHERE name = 'storage_type'`).Scan(&storageTypeCols); err != nil {
		t.Fatalf("check storage_type column after rollback: %v", err)
	}
	if storageTypeCols != 0 {
		t.Fatalf("storage_type column still exists after rollback: %d", storageTypeCols)
	}
	var storageIdxCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_registry_artifact_project_storage'`).Scan(&storageIdxCount); err != nil {
		t.Fatalf("check storage index after rollback: %v", err)
	}
	if storageIdxCount != 0 {
		t.Fatalf("idx_registry_artifact_project_storage still exists after rollback: %d", storageIdxCount)
	}
	var regOnlyCount, restoredOutputs int
	if err := database.QueryRow(`SELECT COUNT(*) FROM registry_artifact`).Scan(&regOnlyCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM pipeline_run_output`).Scan(&restoredOutputs); err != nil {
		t.Fatal(err)
	}
	if regOnlyCount != 1 || restoredOutputs != 9 {
		t.Fatalf("after rollback 68 -> 67: registry_artifact=%d pipeline_run_output=%d, want 1 and 9", regOnlyCount, restoredOutputs)
	}
	for _, id := range []string{"out-img-simple", "out-img-ns", "out-img-port-tag", "out-img-digest"} {
		var sourceOutputId sql.NullString
		if err := database.QueryRow(`SELECT source_output_id FROM pipeline_run_output WHERE id = ?`, id).Scan(&sourceOutputId); err != nil {
			t.Fatalf("load restored %s: %v", id, err)
		}
		if !sourceOutputId.Valid || sourceOutputId.String != "out-cmd-1" {
			t.Fatalf("restored %s source_output_id = %v, want out-cmd-1", id, sourceOutputId)
		}
	}
	var vcRegAfterDown, vcLocalAfterDown sql.NullString
	if err := database.QueryRow(`SELECT artifact_id FROM version_component WHERE id = 'vc-reg'`).Scan(&vcRegAfterDown); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT artifact_id FROM version_component WHERE id = 'vc-local'`).Scan(&vcLocalAfterDown); err != nil {
		t.Fatal(err)
	}
	if !vcRegAfterDown.Valid || vcRegAfterDown.String != "art-reg-1" || vcLocalAfterDown.Valid {
		t.Fatalf("version_component after rollback: vc-reg=%v vc-local=%v", vcRegAfterDown, vcLocalAfterDown)
	}
	assertNoForeignKeyViolations(t, database, "after 68 -> 67")

	// 67 -> 68 re-apply
	if err := MigrateTo(database, driver, 68); err != nil {
		t.Fatalf("re-migrate 67 -> 68: %v", err)
	}
	assertUpState("after re-migrate 67 -> 68")
}

func assertNoForeignKeyViolations(t *testing.T, database *sql.DB, phase string) {
	t.Helper()
	rows, err := database.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("%s: foreign_key_check: %v", phase, err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Fatalf("%s: foreign_key_check reported violations", phase)
	}
}
