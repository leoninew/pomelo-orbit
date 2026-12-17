package artifactregistryrepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	credentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/credential"
	pipelinerunrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/pipeline_run"
)

func TestArtifactRegistryPersistence(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO repository_credential (id, name, type, subtype, encrypted_data) VALUES
		('registry-credential', 'Registry credential', 'registry', '', 'ciphertext'),
		('git-credential', 'Git credential', 'git', 'git_ssh', 'ciphertext')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database)
	for id, want := range map[string]bool{"registry-credential": true, "git-credential": false, "missing": false} {
		if exists, err := store.ArtifactRegistryCredentialExists(ctx, id); err != nil || exists != want {
			t.Fatalf("credential %s: exists=%t, want %t, err=%v", id, exists, want, err)
		}
	}
	first := model.ArtifactRegistry{Id: "registry-1", Name: "First", Host: "registry.example.test:5000", Namespace: "team", CredentialId: "registry-credential"}
	second := model.ArtifactRegistry{Id: "registry-2", Name: "Second", Host: "registry.example.test", CredentialId: "registry-credential"}
	for _, item := range []model.ArtifactRegistry{first, second} {
		if err := store.CreateArtifactRegistry(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	if page, err := store.ListArtifactRegistries(ctx, 2, 1, ""); err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Id != first.Id {
		t.Fatalf("unexpected second page: %+v, %v", page, err)
	}
	if page, err := store.ListArtifactRegistries(ctx, 1, 20, "TEAM"); err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].CredentialName != "Registry credential" {
		t.Fatalf("unexpected filtered page: %+v, %v", page, err)
	}
	first.Name = second.Name
	if err := store.UpdateArtifactRegistry(ctx, first); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("expected name conflict: %v", err)
	}
	first.Name = "Renamed"
	first.Namespace = ""
	if err := store.UpdateArtifactRegistry(ctx, first); err != nil {
		t.Fatal(err)
	}
	if loaded, err := store.ArtifactRegistry(ctx, first.Id); err != nil || loaded.Name != first.Name || loaded.Namespace != "" || loaded.CredentialName != "Registry credential" {
		t.Fatalf("unexpected updated registry: %+v, %v", loaded, err)
	}
	credentials := credentialrepo.NewRepository(database)
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('scoped', 'Scoped', 'scoped');
		INSERT INTO repository_credential (id, name, type, encrypted_data, project_id) VALUES ('scoped-token', 'Scoped token', 'registry', 'ciphertext', 'scoped')`); err != nil {
		t.Fatal(err)
	}
	if token, err := credentials.RegistryCredential(ctx, first.CredentialId); err != nil || token.Id != first.CredentialId || token.EncryptedData != "ciphertext" {
		t.Fatalf("registry token: %+v, %v", token, err)
	}
	for _, id := range []string{"git-credential", "scoped-token"} {
		if _, err := credentials.RegistryCredential(ctx, id); !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("registry token %s: %v", id, err)
		}
	}
	if err := credentials.DeleteCredential(ctx, first.CredentialId); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("expected credential in use to be protected: %v", err)
	}
	for _, id := range []string{first.Id, second.Id} {
		if err := store.DeleteArtifactRegistry(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteArtifactRegistry(ctx, first.Id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected deleting missing registry to fail: %v", err)
	}
	if err := credentials.DeleteCredential(ctx, first.CredentialId); err != nil {
		t.Fatalf("delete unreferenced credential: %v", err)
	}
	if err := store.CreateArtifactRegistry(ctx, first); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("expected missing credential to be rejected by foreign key: %v", err)
	}
}

func TestRegistryArtifactPersistenceFiltersAndLifecycle(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project One', 'proj-1'), ('proj-2', 'Project Two', 'proj-2')`,
		`INSERT INTO repository_credential (id, name, type, encrypted_data) VALUES ('cred-1', 'RegCred', 'registry', 'ciphertext')`,
		`INSERT INTO artifact_registry (id, name, host, namespace, credential_id) VALUES
			('reg-1', 'AlphaRegistry', 'registry.example.test:5000', 'team', 'cred-1'),
			('reg-2', 'BetaRegistry', 'ghcr.io', 'org', 'cred-1')`,
		`INSERT INTO pipeline_run (
			id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name,
			pipeline_version, trigger, repository_ref, variables_snapshot, status
		) VALUES
			('run-1', 'proj-1', 'repo-1', 'RepoOne', 'snap-1', 'pipe-1', 'PipeOne', 1, 'manual', 'main', '[]', 'ran_to_completion'),
			('run-2', 'proj-2', 'repo-2', 'RepoTwo', 'snap-2', 'pipe-2', 'PipeTwo', 1, 'manual', 'main', '[]', 'ran_to_completion')`,
		`INSERT INTO application (id, project_id, name, code, kind) VALUES ('app-1', 'proj-1', 'OrbitApp', 'orbit-app', 'standard')`,
		`INSERT INTO version (id, application_id, label, status) VALUES ('ver-1', 'app-1', 'v1.0', 'published')`,
		`INSERT INTO version (id, application_id, label, status, created_from_version_id) VALUES ('ver-2', 'app-1', 'v1.1', 'unpublished', 'ver-1')`,
		`INSERT INTO version (id, application_id, label, status, created_from_version_id) VALUES ('ver-3', 'app-1', 'v1.2', 'unpublished', 'ver-2')`,
		`INSERT INTO version_component (id, version_id, name, image, artifact_id, pull_policy) VALUES
			('vc-01', 'ver-2', 'api', 'registry.example.test:5000/team/api:run-1', 'art-1', 'missing'),
			('vc-02', 'ver-3', 'api', 'registry.example.test:5000/team/api:run-1', 'art-1', 'missing'),
			('vc-03', 'ver-2', 'worker', 'local-worker:dev', 'art-local-1', 'missing')`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}

	store := NewRepository(database)
	runStore := pipelinerunrepo.NewRepository(database)

	now := time.Now().UTC().Truncate(time.Second)
	reg1, reg2 := "reg-1", "reg-2"
	digest1 := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	commit1 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	artifacts := []model.RegistryArtifact{
		{
			Id: "art-1", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: &reg1, ArtifactRegistryName: "AlphaRegistry",
			RegistryHost: "registry.example.test:5000", RegistryNamespace: "team", ImageName: "api", Tag: "run-1",
			ImageRef: "registry.example.test:5000/team/api:run-1", RemoteDigest: &digest1, LocalImageSha256: "sha256:local1",
			Name: "api-image", PipelineRunId: "run-1", RepositoryId: "repo-1", RepositoryName: "RepoOne",
			PipelineId: "pipe-1", PipelineName: "PipeOne", PipelineStageId: "stage-1", StageName: "BuildAPI",
			SourceCommitSha: &commit1, CreatedAt: now,
		},
		{
			Id: "art-2", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: &reg2, ArtifactRegistryName: "BetaRegistry",
			RegistryHost: "ghcr.io", RegistryNamespace: "org", ImageName: "web", Tag: "run-1",
			ImageRef: "ghcr.io/org/web:run-1", LocalImageSha256: "sha256:local2",
			Name: "web-image", PipelineRunId: "run-1", RepositoryId: "repo-1", RepositoryName: "RepoOne",
			PipelineId: "pipe-1", PipelineName: "PipeOne", PipelineStageId: "stage-2", StageName: "BuildWeb",
			CreatedAt: now.Add(time.Second),
		},
		{
			Id: "art-local-1", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal,
			ImageName: "local-worker", Tag: "dev", ImageRef: "local-worker:dev", LocalImageSha256: "sha256:localworker",
			Name: "worker-image", PipelineRunId: "run-1", RepositoryId: "repo-1", RepositoryName: "RepoOne",
			PipelineId: "pipe-1", PipelineName: "PipeOne", PipelineStageId: "stage-3", StageName: "BuildWorker",
			SourceCommitSha: &commit1, CreatedAt: now.Add(2 * time.Second),
		},
		{
			Id: "art-3", ProjectId: "proj-2", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: &reg1, ArtifactRegistryName: "AlphaRegistry",
			RegistryHost: "registry.example.test:5000", RegistryNamespace: "team", ImageName: "api", Tag: "run-2",
			ImageRef: "registry.example.test:5000/team/api:run-2", LocalImageSha256: "sha256:local3",
			Name: "api-image", PipelineRunId: "run-2", RepositoryId: "repo-2", RepositoryName: "RepoTwo",
			PipelineId: "pipe-2", PipelineName: "PipeTwo", PipelineStageId: "stage-1", StageName: "BuildAPI",
			CreatedAt: now.Add(3 * time.Second),
		},
	}
	for _, item := range artifacts {
		if err := store.CreateRegistryArtifact(ctx, item); err != nil {
			t.Fatalf("create registry artifact %s: %v", item.Id, err)
		}
	}

	// CreateRegistryArtifact passes StorageType directly without implicit default fallback.
	if err := store.CreateRegistryArtifact(ctx, model.RegistryArtifact{
		Id: "art-empty-storage-type", ProjectId: "proj-1", ImageName: "bad", Tag: "v1", ImageRef: "bad:v1",
		LocalImageSha256: "sha256:bad", Name: "bad", PipelineRunId: "run-1", PipelineStageId: "stage-1", StageName: "Build",
	}); err == nil {
		t.Fatal("expected empty storage_type to be rejected by database CHECK constraint")
	}

	// Empty filter (project isolated, includes registry + local) + no duplicate rows from forked version_component.
	all, err := store.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{ProjectId: "proj-1"}, 1, 10)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if all.Total != 3 || len(all.Items) != 3 || all.Items[0].Id != "art-local-1" || all.Items[1].Id != "art-2" || all.Items[2].Id != "art-1" {
		t.Fatalf("all proj-1 artifacts = %+v", all)
	}

	// StorageType filter: registry vs local.
	registryOnly, err := store.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry}, 1, 10)
	if err != nil || registryOnly.Total != 2 || len(registryOnly.Items) != 2 || registryOnly.Items[0].Id != "art-2" || registryOnly.Items[1].Id != "art-1" {
		t.Fatalf("registry only = %+v, err=%v", registryOnly, err)
	}
	localOnly, err := store.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal}, 1, 10)
	if err != nil || localOnly.Total != 1 || len(localOnly.Items) != 1 || localOnly.Items[0].Id != "art-local-1" || localOnly.Items[0].StorageType != model.ArtifactStorageTypeLocal {
		t.Fatalf("local only = %+v, err=%v", localOnly, err)
	}

	// Full filter set + case-insensitive search across registry name, image_ref, stage_name, tag.
	for _, tc := range []struct {
		name   string
		filter repository.RegistryArtifactFilter
		wantId string
	}{
		{name: "by registry", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", ArtifactRegistryId: "reg-1"}, wantId: "art-1"},
		{name: "by storage_type local and image_name", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal, ImageName: "local-worker"}, wantId: "art-local-1"},
		{name: "by image_name", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", ImageName: "web"}, wantId: "art-2"},
		{name: "by full filters", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: "reg-1", RepositoryId: "repo-1", PipelineId: "pipe-1", ImageName: "api", Search: "ALPHAREGISTRY"}, wantId: "art-1"},
		{name: "search by stage", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", Search: "buildweb"}, wantId: "art-2"},
		{name: "search by image_ref", filter: repository.RegistryArtifactFilter{ProjectId: "proj-1", Search: "ghcr.io/org/web"}, wantId: "art-2"},
	} {
		page, err := store.ListRegistryArtifacts(ctx, tc.filter, 1, 10)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != tc.wantId {
			t.Fatalf("%s: got %+v, want id %s", tc.name, page, tc.wantId)
		}
	}

	// List by run & detail lineage check (both registry and local) before deleting run.
	byRun, err := store.ListRegistryArtifactsByRun(ctx, "proj-1", "run-1")
	if err != nil || len(byRun) != 3 || byRun[0].Id != "art-1" || byRun[1].Id != "art-2" || byRun[2].Id != "art-local-1" {
		t.Fatalf("byRun = %+v, err=%v", byRun, err)
	}
	detail, err := store.RegistryArtifact(ctx, "proj-1", "art-1")
	if err != nil {
		t.Fatal(err)
	}
	if detail.StorageType != model.ArtifactStorageTypeRegistry || !detail.PipelineRunExists || detail.RemoteDigest == nil || *detail.RemoteDigest != digest1 ||
		detail.SourceCommitSha == nil || *detail.SourceCommitSha != commit1 ||
		detail.ApplicationId == nil || *detail.ApplicationId != "app-1" ||
		detail.SourceVersionId == nil || *detail.SourceVersionId != "ver-1" ||
		detail.GeneratedVersionId == nil || *detail.GeneratedVersionId != "ver-2" ||
		detail.VersionComponentId == nil || *detail.VersionComponentId != "vc-01" {
		t.Fatalf("detail before run delete = %+v", detail)
	}
	localDetail, err := store.RegistryArtifact(ctx, "proj-1", "art-local-1")
	if err != nil {
		t.Fatal(err)
	}
	if localDetail.StorageType != model.ArtifactStorageTypeLocal || !localDetail.PipelineRunExists ||
		localDetail.ArtifactRegistryId != nil || localDetail.ArtifactRegistryName != "" || localDetail.RemoteDigest != nil ||
		localDetail.SourceCommitSha == nil || *localDetail.SourceCommitSha != commit1 ||
		localDetail.ApplicationId == nil || *localDetail.ApplicationId != "app-1" ||
		localDetail.SourceVersionId == nil || *localDetail.SourceVersionId != "ver-1" ||
		localDetail.GeneratedVersionId == nil || *localDetail.GeneratedVersionId != "ver-2" ||
		localDetail.VersionComponentId == nil || *localDetail.VersionComponentId != "vc-03" {
		t.Fatalf("local detail before run delete = %+v", localDetail)
	}

	// Cross-project lookup must fail with ErrNotFound.
	if _, err := store.RegistryArtifact(ctx, "proj-2", "art-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project artifact err = %v, want ErrNotFound", err)
	}

	// Delete pipeline run: both registry and local artifacts survive with pipeline_run_exists=false and intact commit/version lineage.
	if err := runStore.DeletePipelineRun(ctx, "proj-1", "run-1"); err != nil {
		t.Fatal(err)
	}
	afterRunDelete, err := store.RegistryArtifact(ctx, "proj-1", "art-1")
	if err != nil {
		t.Fatalf("load after run delete: %v", err)
	}
	if afterRunDelete.PipelineRunExists {
		t.Fatal("expected pipeline_run_exists=false after deleting pipeline run")
	}
	if afterRunDelete.SourceCommitSha == nil || *afterRunDelete.SourceCommitSha != commit1 ||
		afterRunDelete.GeneratedVersionId == nil || *afterRunDelete.GeneratedVersionId != "ver-2" ||
		afterRunDelete.SourceVersionId == nil || *afterRunDelete.SourceVersionId != "ver-1" ||
		afterRunDelete.ApplicationName == nil || *afterRunDelete.ApplicationName != "OrbitApp" {
		t.Fatalf("lineage lost after run delete: %+v", afterRunDelete)
	}
	localAfterRunDelete, err := store.RegistryArtifact(ctx, "proj-1", "art-local-1")
	if err != nil {
		t.Fatalf("load local artifact after run delete: %v", err)
	}
	if localAfterRunDelete.PipelineRunExists || localAfterRunDelete.StorageType != model.ArtifactStorageTypeLocal ||
		localAfterRunDelete.SourceCommitSha == nil || *localAfterRunDelete.SourceCommitSha != commit1 ||
		localAfterRunDelete.GeneratedVersionId == nil || *localAfterRunDelete.GeneratedVersionId != "ver-2" ||
		localAfterRunDelete.VersionComponentId == nil || *localAfterRunDelete.VersionComponentId != "vc-03" {
		t.Fatalf("local artifact lineage lost after run delete: %+v", localAfterRunDelete)
	}

	// Delete ArtifactRegistry: registry_artifact survives with artifact_registry_id=nil and preserved registry snapshot.
	if err := store.DeleteArtifactRegistry(ctx, "reg-1"); err != nil {
		t.Fatalf("delete artifact registry with historical artifacts: %v", err)
	}
	afterRegDelete, err := store.RegistryArtifact(ctx, "proj-1", "art-1")
	if err != nil {
		t.Fatalf("load after registry delete: %v", err)
	}
	if afterRegDelete.StorageType != model.ArtifactStorageTypeRegistry ||
		afterRegDelete.ArtifactRegistryId != nil || afterRegDelete.ArtifactRegistryName != "AlphaRegistry" ||
		afterRegDelete.RegistryHost != "registry.example.test:5000" || afterRegDelete.RegistryNamespace != "team" {
		t.Fatalf("snapshot lost after registry delete: %+v", afterRegDelete)
	}
	visibleInTopList, err := store.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{ProjectId: "proj-1"}, 1, 10)
	if err != nil || visibleInTopList.Total != 3 {
		t.Fatalf("top list after registry delete = %+v, err=%v", visibleInTopList, err)
	}
}

func TestArtifactRegistryOverflowErrorsBindingsAndUTC(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO project (id, name, code) VALUES ('proj-1', 'Project One', 'proj-1')`,
		`INSERT INTO repository_credential (id, name, type, encrypted_data) VALUES ('cred-1', 'RegCred', 'registry', 'ciphertext')`,
		`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('pipe-1', 'proj-1', 'application', 'Build')`,
		`INSERT INTO pipeline_stage (id, project_id, kind, pipeline_id, name, image, script) VALUES ('stage-1', 'proj-1', 'application', 'pipe-1', 'Push', 'alpine', 'echo ok')`,
	} {
		if _, err := database.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}

	store := NewRepository(database)
	cst := time.FixedZone("CST", 8*3600)
	localTime := time.Date(2026, 12, 17, 12, 0, 0, 0, cst)
	reg := model.ArtifactRegistry{
		Id: "reg-1", Name: "MixedCase", Host: "Registry.Example.Test:5000", Namespace: "TeamAlpha/App", CredentialId: "cred-1",
		CreatedAt: localTime, UpdatedAt: localTime,
	}
	if err := store.CreateArtifactRegistry(ctx, reg); err != nil {
		t.Fatal(err)
	}

	// Duplicate primary key id translates to ErrDuplicate.
	if err := store.CreateArtifactRegistry(ctx, model.ArtifactRegistry{
		Id: "reg-1", Name: "OtherName", Host: "ghcr.io", CredentialId: "cred-1",
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate PK err = %v, want ErrDuplicate", err)
	}

	// Case-insensitive namespace search.
	for _, q := range []string{"teamalpha/app", "TEAMALPHA", "TeamAlpha"} {
		page, err := store.ListArtifactRegistries(ctx, 1, 20, q)
		if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "reg-1" {
			t.Fatalf("namespace search %q = %+v, err=%v", q, page, err)
		}
		if page.Items[0].CreatedAt.Location() != time.UTC || !page.Items[0].CreatedAt.Equal(localTime.UTC()) {
			t.Fatalf("expected UTC timestamp, got %v", page.Items[0].CreatedAt)
		}
	}

	// Pagination overflow & out-of-range short-circuit.
	overflow, err := store.ListArtifactRegistries(ctx, math.MaxInt32, 20, "")
	if err != nil || overflow.Total != 1 || len(overflow.Items) != 0 {
		t.Fatalf("registry overflow page = %+v, err=%v", overflow, err)
	}
	artifactOverflow, err := store.ListRegistryArtifacts(ctx, repository.RegistryArtifactFilter{ProjectId: "proj-1"}, math.MaxInt32, 20)
	if err != nil || artifactOverflow.Total != 0 || len(artifactOverflow.Items) != 0 {
		t.Fatalf("artifact overflow page = %+v, err=%v", artifactOverflow, err)
	}

	// UpdateArtifactRegistry ErrNotFound & ErrMissingReference.
	if err := store.UpdateArtifactRegistry(ctx, model.ArtifactRegistry{
		Id: "missing", Name: "Missing", Host: "ghcr.io", CredentialId: "cred-1",
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("update missing err = %v, want ErrNotFound", err)
	}
	if err := store.UpdateArtifactRegistry(ctx, model.ArtifactRegistry{
		Id: "reg-1", Name: "MixedCase", Host: "ghcr.io", CredentialId: "missing-cred",
	}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("update missing cred err = %v, want ErrMissingReference", err)
	}

	// Pipeline binding -> ArtifactRegistriesByPipeline & DeleteArtifactRegistry ErrReferenced.
	if _, err := database.ExecContext(ctx, `INSERT INTO pipeline_stage_registry (stage_id, registry_id) VALUES ('stage-1', 'reg-1')`); err != nil {
		t.Fatal(err)
	}
	byPipe, err := store.ArtifactRegistriesByPipeline(ctx, "pipe-1")
	if err != nil || len(byPipe) != 1 || byPipe["reg-1"].Name != "MixedCase" {
		t.Fatalf("ArtifactRegistriesByPipeline = %+v, err=%v", byPipe, err)
	}
	if err := store.DeleteArtifactRegistry(ctx, "reg-1"); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("delete referenced registry err = %v, want ErrReferenced", err)
	}

	// optionalStringPtr trims whitespace.
	padded := "  sha256:trimmed  "
	blank := "   "
	if got := optionalStringPtr(&padded); !got.Valid || got.String != "sha256:trimmed" {
		t.Fatalf("optionalStringPtr(padded) = %+v", got)
	}
	if got := optionalStringPtr(&blank); got.Valid {
		t.Fatalf("optionalStringPtr(blank) = %+v, want invalid", got)
	}
}
