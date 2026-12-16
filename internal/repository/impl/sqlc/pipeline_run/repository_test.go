package pipelinerunrepo

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	_ "modernc.org/sqlite"
)

func TestListQueriesBindNamedPaginationParameters(t *testing.T) {
	database := openRepositoryTestDatabase(t)

	ctx := context.Background()
	createdAt := time.Now().UTC()
	if _, err := database.ExecContext(ctx, `
		INSERT INTO pipeline_run (
			id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name,
			pipeline_version, trigger, repository_ref, variables_snapshot, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "run-1", "project-1", "repository-1", "Repository", "snapshot-1", "pipeline-1", "Pipeline", 1, "manual", "main", "{}", "waiting_to_run", createdAt); err != nil {
		t.Fatal(err)
	}
	repository := NewRepository(database)
	projectId := "project-1"
	commitVal, commitFmt := "0123456789abcdef0123456789abcdef01234567", "git_object_id"
	if err := repository.CreatePipelineRunOutput(ctx, model.PipelineRunOutput{
		Id: "output-cmd", ProjectId: &projectId, PipelineRunId: "run-1", RepositoryId: "repository-1", RepositoryName: "Repository",
		PipelineId: "pipeline-1", PipelineName: "Pipeline", PipelineStageId: "stage-1", StageName: "Build", Collector: "command", Name: "commit",
		Value: &commitVal, ValueFormat: &commitFmt, CreatedAt: createdAt,
	}); err != nil {
		t.Fatal(err)
	}
	reportLocation := "/artifacts/report.txt"
	if err := repository.CreatePipelineRunOutput(ctx, model.PipelineRunOutput{
		Id: "output-file", ProjectId: &projectId, PipelineRunId: "run-1", RepositoryId: "repository-1", RepositoryName: "Repository",
		PipelineId: "pipeline-1", PipelineName: "Pipeline", PipelineStageId: "stage-1", StageName: "Build", Collector: "file", Name: "report",
		Location: &reportLocation, CreatedAt: createdAt.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	runs, err := repository.ListPipelineRuns(ctx, "project-1", "", "", nil, nil, 1, 20)
	if err != nil {
		t.Fatalf("list pipeline runs: %v", err)
	}
	if len(runs.Items) != 1 || runs.Items[0].Id != "run-1" {
		t.Fatalf("pipeline runs=%+v", runs.Items)
	}
	from := createdAt.Add(-time.Minute)
	to := createdAt.Add(time.Minute)
	filteredRuns, err := repository.ListPipelineRuns(ctx, "project-1", "repository-1", "pipeline-1", &from, &to, 1, 1)
	if err != nil {
		t.Fatalf("list filtered pipeline runs: %v", err)
	}
	if filteredRuns.Total != 1 || len(filteredRuns.Items) != 1 || filteredRuns.Items[0].Id != "run-1" {
		t.Fatalf("filtered pipeline runs=%+v", filteredRuns)
	}

	runOutputs, err := repository.ListPipelineRunOutputsByRun(ctx, projectId, "run-1")
	if err != nil {
		t.Fatalf("list outputs by run: %v", err)
	}
	if len(runOutputs) != 2 || runOutputs[0].Id != "output-cmd" || runOutputs[1].Id != "output-file" {
		t.Fatalf("run outputs=%+v", runOutputs)
	}
	if runOutputs[0].Value == nil || *runOutputs[0].Value != commitVal || runOutputs[0].ValueFormat == nil || *runOutputs[0].ValueFormat != commitFmt {
		t.Fatalf("command run output=%+v", runOutputs[0])
	}
	if runOutputs[1].Collector != "file" || runOutputs[1].Location == nil || *runOutputs[1].Location != reportLocation {
		t.Fatalf("file run output=%+v", runOutputs[1])
	}
	cmdOutput, err := repository.CommandOutputByRunStageAndName(ctx, projectId, "run-1", "stage-1", "commit")
	if err != nil || cmdOutput.Id != "output-cmd" || cmdOutput.Value == nil || *cmdOutput.Value != commitVal {
		t.Fatalf("command output=%+v err=%v", cmdOutput, err)
	}
}

func TestBeginPipelineStageRunRequiresRunningParentRun(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`
		INSERT INTO pipeline_run (id, project_id, status, repository_id, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref) VALUES ('run-1', 'project-1', 'canceled', 'repository-1', 'snapshot-1', 'pipeline-1', 'Build', 1, 'manual', 'main');
		INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status)
		VALUES ('stage-run-1', 'run-1', 'stage-1', 'build', 'waiting_to_run');
	`); err != nil {
		t.Fatal(err)
	}

	repository := NewRepository(database)
	begun, err := repository.BeginPipelineStageRun(context.Background(), "project-1", "stage-run-1")
	if err != nil {
		t.Fatalf("begin stage run: %v", err)
	}
	if begun {
		t.Fatal("canceled pipeline run must not begin a waiting stage")
	}

	if _, err := database.Exec(`UPDATE pipeline_run SET status = 'running' WHERE id = 'run-1'`); err != nil {
		t.Fatal(err)
	}
	begun, err = repository.BeginPipelineStageRun(context.Background(), "project-1", "stage-run-1")
	if err != nil {
		t.Fatalf("begin stage run for running parent: %v", err)
	}
	if !begun {
		t.Fatal("running pipeline run must begin a waiting stage")
	}

	var stageStatus string
	if err := database.QueryRow(`SELECT status FROM pipeline_stage_run WHERE id = 'stage-run-1'`).Scan(&stageStatus); err != nil {
		t.Fatal(err)
	}
	if stageStatus != status.WorkStatusRunning {
		t.Fatalf("stage status = %q, want %q", stageStatus, status.WorkStatusRunning)
	}
}

func TestDeletePipelineRunDeletesOutputsAndPreservesRegistryArtifacts(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`
		INSERT INTO pipeline_run (id, project_id, status, repository_id, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref) VALUES ('run-1', 'project-1', 'ran_to_completion', 'repository-1', 'snapshot-1', 'pipeline-1', 'Build', 1, 'manual', 'main');
		INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status) VALUES ('stage-run-1', 'run-1', 'stage-1', 'Build', 'ran_to_completion');
		INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label) VALUES ('run-1', 'application-1', 'Application', 'version-1', 'v1');
		INSERT INTO pipeline_run_output (id, project_id, pipeline_run_id, pipeline_stage_id, stage_name, name, collector) VALUES ('output-1', 'project-1', 'run-1', 'stage-1', 'Build', 'report', 'file');
		INSERT INTO registry_artifact (
			id, project_id, artifact_registry_name, registry_host, registry_namespace, image_name, tag, image_ref,
			local_image_sha256, name, pipeline_run_id, pipeline_stage_id, stage_name
		) VALUES (
			'artifact-1', 'project-1', 'Builds', 'registry.example.test', 'team', 'api', 'run-1', 'registry.example.test/team/api:run-1',
			'sha256:abc', 'api', 'run-1', 'stage-1', 'Build'
		);
	`); err != nil {
		t.Fatal(err)
	}

	repoStore := NewRepository(database)
	if err := repoStore.DeletePipelineRun(context.Background(), "project-2", "run-1"); err != nil {
		t.Fatalf("DeletePipelineRun for another project returned error: %v", err)
	}
	var runCount int
	if err := database.QueryRow("SELECT COUNT(*) FROM pipeline_run").Scan(&runCount); err != nil {
		t.Fatal(err)
	}
	if runCount != 1 {
		t.Fatalf("cross-project delete removed %d runs", 1-runCount)
	}
	if err := repoStore.DeletePipelineRun(context.Background(), "project-1", "run-1"); err != nil {
		t.Fatalf("DeletePipelineRun returned error: %v", err)
	}
	for _, table := range []string{"pipeline_run", "pipeline_stage_run", "pipeline_run_version_binding", "pipeline_run_output"} {
		var count int
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("%s count = %d, want 0", table, count)
		}
	}
	var artifactCount int
	if err := database.QueryRow("SELECT COUNT(*) FROM registry_artifact WHERE id = 'artifact-1'").Scan(&artifactCount); err != nil {
		t.Fatal(err)
	}
	if artifactCount != 1 {
		t.Fatalf("registry_artifact count = %d, want 1 (must survive pipeline run deletion)", artifactCount)
	}
}

func TestPipelineRunDerivedQueriesRequireMatchingProject(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`
		INSERT INTO pipeline_run (id, project_id, status, repository_id, snapshot_id, pipeline_id, pipeline_name, pipeline_version, trigger, repository_ref) VALUES ('run-1', 'project-1', 'running', 'repository-1', 'snapshot-1', 'pipeline-1', 'Build', 1, 'manual', 'main');
		INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status)
		VALUES ('stage-run-1', 'run-1', 'stage-1', 'Build', 'waiting_to_run');
		INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label)
		VALUES ('run-1', 'application-1', 'Application', 'version-1', 'v1');
		INSERT INTO pipeline_run_output (id, project_id, pipeline_run_id, pipeline_stage_id, stage_name, name, collector, value, value_format)
		VALUES ('output-1', 'project-1', 'run-1', 'stage-1', 'Build', 'commit', 'command', '0123456789012345678901234567890123456789', 'git_object_id');
	`); err != nil {
		t.Fatal(err)
	}

	repoStore := NewRepository(database)
	stageRuns, err := repoStore.ListPipelineStageRuns(context.Background(), "project-1", "run-1")
	if err != nil {
		t.Fatalf("ListPipelineStageRuns: %v", err)
	}
	if len(stageRuns) != 1 || stageRuns[0].Id != "stage-run-1" {
		t.Fatalf("stage runs=%+v", stageRuns)
	}
	stageRuns, err = repoStore.ListPipelineStageRuns(context.Background(), "project-2", "run-1")
	if err != nil {
		t.Fatalf("ListPipelineStageRuns for another project: %v", err)
	}
	if len(stageRuns) != 0 {
		t.Fatalf("cross-project stage runs=%+v", stageRuns)
	}
	if _, err := repoStore.PipelineRunVersionBinding(context.Background(), "project-2", "run-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project version binding error=%v, want not found", err)
	}
	if _, err := repoStore.CommandOutputByRunStageAndName(context.Background(), "project-2", "run-1", "stage-1", "commit"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project command output error=%v, want not found", err)
	}
}

func TestPipelineRunTargetSnapshotRoundTrip(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	projectId, environmentId, targetType, accessId, credentialId := "project-1", "environment-1", model.EnvironmentTargetTypeSSH, "access-1", "credential-1"
	targetRevision, accessRevision, credentialRevision := int64(3), int64(4), int64(5)
	run := model.PipelineRun{Id: "run-1", ProjectId: &projectId, RepositoryId: "repo-1", RepositoryName: "repo",
		SnapshotId: "snapshot-1", PipelineId: "pipeline-1", PipelineName: "pipeline", PipelineVersion: 1,
		Trigger: "manual", RepositoryRef: "main", VariablesSnapshot: `[]`, Status: status.WorkStatusWaitingToRun,
		EnvironmentId: &environmentId, EnvironmentTargetType: &targetType, EnvironmentTargetRevision: &targetRevision,
		EnvironmentAccessId: &accessId, EnvironmentAccessRevision: &accessRevision,
		SSHCredentialId: &credentialId, SSHCredentialRevision: &credentialRevision}
	run.ArchiveTargets = []model.RunArchiveTarget{{StageId: "build", ArtifactName: "app", RegistryId: "registry", RegistryName: "Builds", Host: "registry.example.test", ImageName: "api", Tag: "run-1", CredentialId: "private"}}
	store := NewRepository(database)
	if err := store.CreatePipelineRun(context.Background(), run, nil, nil); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.PipelineRun(context.Background(), projectId, run.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(loaded.ArchiveTargets, run.ArchiveTargets) || loaded.EnvironmentId == nil || *loaded.EnvironmentId != environmentId ||
		loaded.EnvironmentTargetType == nil || *loaded.EnvironmentTargetType != targetType ||
		loaded.EnvironmentTargetRevision == nil || *loaded.EnvironmentTargetRevision != targetRevision ||
		loaded.EnvironmentAccessId == nil || *loaded.EnvironmentAccessId != accessId ||
		loaded.EnvironmentAccessRevision == nil || *loaded.EnvironmentAccessRevision != accessRevision ||
		loaded.SSHCredentialId == nil || *loaded.SSHCredentialId != credentialId ||
		loaded.SSHCredentialRevision == nil || *loaded.SSHCredentialRevision != credentialRevision {
		t.Fatalf("persisted run target = %+v", loaded)
	}
	listed, err := store.ListPipelineRuns(context.Background(), projectId, "", "", nil, nil, 1, 10)
	if err != nil || len(listed.Items) != 1 || !slices.Equal(listed.Items[0].ArchiveTargets, run.ArchiveTargets) || listed.Items[0].SSHCredentialRevision == nil ||
		*listed.Items[0].SSHCredentialRevision != credentialRevision {
		t.Fatalf("listed run target = %+v, err = %v", listed, err)
	}
}
func openRepositoryTestDatabase(t *testing.T) *sql.DB {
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
	if _, err := database.Exec(`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project one', 'project-one')`); err != nil {
		t.Fatal(err)
	}
	return database
}
