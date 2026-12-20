//go:build !unit

package pipelinerunsvc

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	credentialsvc "github.com/leoninew/pomelo-orbit/internal/application/credential/usecase"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinesvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline/usecase"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	repositorysvc "github.com/leoninew/pomelo-orbit/internal/application/repository/usecase"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/config"
	databasepkg "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	applicationrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/application"
	artifactregistryrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/artifact_registry"
	credentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/credential"
	pipelinerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/pipeline"
	pipelinerunrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/pipeline_run"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
	vcsrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/repository"
)

func TestSharedRepositoryRunsInEachProjectWithSharedCredential(t *testing.T) {
	const (
		userId     = "01KKX2YNPF6VJ9N7QYCWG61KVK"
		projectA   = "01KRRKK0K3T519ZQZES3M4QA9Z"
		projectB   = "shared-run-project"
		secretKey  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
		repoURL    = "https://git.example.test/shared.git"
		secretData = "shared-token"
	)
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := databasepkg.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES (?, ?, ?)`, projectB, "Shared run", "shared-run"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO project_member (project_id, user_id) VALUES (?, ?)`, projectB, userId); err != nil {
		t.Fatal(err)
	}

	projects := projectrepo.NewRepository(database)
	credentials := credentialrepo.NewRepository(database)
	repositories := vcsrepo.NewRepository(database)
	pipelines := pipelinerepo.NewRepository(database)
	runs := pipelinerunrepo.NewRepository(database)
	artifactRegistries := artifactregistryrepo.NewRepository(database)
	applications := applicationrepo.NewRepository(database)
	credentialService := credentialsvc.New(projects, credentials, secretKey)
	repositoryService := repositorysvc.New(projects, credentials, repositories, nil, nil)
	pipelineService := pipelinesvc.New(projects, pipelines, runs, applications, repositories, artifactRegistries, nil).
		WithTransactionRunner(tx.NewTransactionRunner(database))
	credential, err := credentialService.CreateCredential(ctx, userId, credentialdto.CredentialCreateInput{
		ProjectId: projectA, Name: "Shared run token", Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGitHubToken, Data: secretData,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := repositoryService.CreateRepository(ctx, userId, repositorydto.RepositoryCreateInput{
		ProjectId: projectA, Name: "Shared run source", Code: "shared-run-source",
		RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: repoURL,
		GitCredentialId: &credential.Id, DefaultBranch: "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	stageVersion := 1
	artifacts := "[]"
	if err := pipelines.CreatePipelineStageTemplate(ctx, model.PipelineStage{
		Id: "shared-run-stage", Kind: model.PipelineStageKindTemplate, Name: "Clone", Image: "alpine/git", Description: "Clone shared source",
		Script: "git clone {{ repository_url }}", Artifacts: &artifacts, Version: &stageVersion,
	}); err != nil {
		t.Fatal(err)
	}
	template := model.Pipeline{
		Id: "shared-run-template", Kind: model.PipelineKindTemplate, Name: "Shared clone",
		VariableDeclarations: "[]", Version: 1,
	}
	if err := pipelines.CreatePipeline(ctx, template); err != nil {
		t.Fatal(err)
	}
	if err := pipelines.UpdateTemplatePipelineWithReferences(ctx, projectA, template, []model.PipelineStageReference{{
		Id: "shared-run-reference", PipelineId: template.Id, SourceTemplateStageId: "shared-run-stage",
		SourceTemplateStageName: "Clone", SourceTemplateStageVersion: 1, Name: "Clone",
		SourceTemplateStageDescription: "Clone shared source",
		Image:                          "alpine/git", Script: "git clone {{ repository_url }}", Artifacts: "[]", DependsOn: "[]",
	}}); err != nil {
		t.Fatal(err)
	}

	runService := func(target environmentport.Target, dispatcher pipelinerunport.PipelineRunDispatcher) Service {
		return New(artifactRegistries, artifactRegistries, projects, repositories, pipelines, runs, applications,
			&runTargetEnvironmentStore{target: target}, directTriggerTargetResolver{target: target},
			tx.NewTransactionRunner(database), dispatcher, directTriggerWorkspace{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil,
		).WithRemoteRuntime(remoteResourcesStub{workspace: &remoteWorkspaceStub{}, runner: &remoteRunnerStub{}, logs: &remoteLogStub{}})
	}
	runIds := make(map[string]string)
	for _, projectId := range []string{projectA, projectB} {
		instance, err := pipelineService.InstantiatePipeline(ctx, userId, projectId, template.Id, pipelinedto.PipelineInstantiateInput{
			Name: "Shared clone " + projectId, RepositoryId: repo.Repository.Id,
		})
		if err != nil {
			t.Fatalf("instantiate in %s: %v", projectId, err)
		}
		target := readySSHTarget()
		target.Environment.Id = "env-" + projectId
		target.Environment.ProjectId = projectId
		target.Access.EnvironmentId = target.Environment.Id
		runner := &remoteRunnerStub{}
		executor := NewExecutionService(credentials, repositories, pipelines, runs, artifactRegistries,
			&runTargetEnvironmentStore{target: target}, directTriggerTargetResolver{target: target},
			nil, nil, directTriggerWorkspace{}, secretKey, slog.New(slog.NewTextHandler(io.Discard, nil)),
			30*time.Second, time.Second, nil, nil, nil,
		).WithRemoteRuntime(remoteResourcesStub{workspace: &remoteWorkspaceStub{}, runner: runner, logs: &remoteLogStub{}})
		service := runService(target, nil)
		created, err := service.TriggerPipeline(ctx, userId, projectId, instance.Pipeline.Id, "main")
		if err != nil {
			t.Fatalf("trigger in %s: %v", projectId, err)
		}
		if err := executor.ExecutePipelineRun(ctx, pipelinerundto.ExecutePipelineRunInput{ProjectId: projectId, PipelineRunId: created.Run.Id}); err != nil {
			t.Fatalf("execute in %s: %v", projectId, err)
		}
		stored, err := runs.PipelineRun(ctx, projectId, created.Run.Id)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Status != status.WorkStatusRanToCompletion || stored.ProjectId == nil || *stored.ProjectId != projectId ||
			stored.RepositoryId != repo.Repository.Id || stored.EnvironmentId == nil || *stored.EnvironmentId != target.Environment.Id {
			t.Fatalf("run in %s has wrong scope or status: %+v", projectId, stored)
		}
		if !strings.Contains(strings.Join(runner.environment, "\n"), secretData+"@git.example.test") {
			t.Fatalf("run in %s did not receive shared Git credential", projectId)
		}
		runIds[projectId] = created.Run.Id
	}
	if _, err := runs.PipelineRun(ctx, projectA, runIds[projectB]); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Project A loaded Project B run: %v", err)
	}
	if _, err := runs.PipelineRun(ctx, projectB, runIds[projectA]); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Project B loaded Project A run: %v", err)
	}
	t.Run("failed retry enqueue leaves repository available", func(t *testing.T) {
		target := readySSHTarget()
		target.Environment.Id, target.Environment.ProjectId = "env-"+projectA, projectA
		target.Access.EnvironmentId = target.Environment.Id
		queueErr := errors.New("queue write failed")
		service := runService(target, rejectingRunDispatcher{err: queueErr})
		if _, err := service.RetryPipelineRun(t.Context(), userId, projectA, runIds[projectA]); !errors.Is(err, queueErr) {
			t.Fatalf("retry error = %v, want %v", err, queueErr)
		}
		active, err := runs.RepositoryHasActivePipelineRun(t.Context(), projectA, repo.Repository.Id)
		if err != nil || active {
			t.Fatalf("repository has active run after enqueue failure = %t, err = %v", active, err)
		}
	})
	t.Run("cancel commits or rolls back run and stage together", func(t *testing.T) {
		ctx := t.Context()
		target := readySSHTarget()
		target.Environment.Id, target.Environment.ProjectId = "env-"+projectA, projectA
		target.Access.EnvironmentId = target.Environment.Id
		service := runService(target, nil)
		created, err := service.RetryPipelineRun(ctx, userId, projectA, runIds[projectA])
		if err != nil {
			t.Fatal(err)
		}
		runId := created.Run.Id
		stages, err := runs.ListPipelineStageRuns(ctx, projectA, runId)
		if err != nil || len(stages) != 1 {
			t.Fatalf("created %d stages, err = %v", len(stages), err)
		}
		stageId := stages[0].Id
		if started, err := runs.BeginPipelineRun(ctx, projectA, runId); err != nil || !started {
			t.Fatalf("start run = %t, err = %v", started, err)
		}
		if started, err := runs.BeginPipelineStageRun(ctx, projectA, stageId); err != nil || !started {
			t.Fatalf("start stage = %t, err = %v", started, err)
		}
		assertStored := func(wantStatus string, wantFinished bool) {
			t.Helper()
			run, err := runs.PipelineRun(ctx, projectA, runId)
			if err != nil {
				t.Fatal(err)
			}
			stage, err := runs.PipelineStageRun(ctx, projectA, stageId)
			if err != nil {
				t.Fatal(err)
			}
			if run.Status != wantStatus || stage.Status != wantStatus || (run.FinishedAt != nil) != wantFinished || (stage.FinishedAt != nil) != wantFinished {
				t.Fatalf("want both %s (finished=%t), got run %s at %v and stage %s at %v", wantStatus, wantFinished, run.Status, run.FinishedAt, stage.Status, stage.FinishedAt)
			}
		}
		if _, err := database.ExecContext(ctx, `CREATE TEMP TRIGGER reject_stage_cancel BEFORE UPDATE OF status ON pipeline_stage_run
			WHEN NEW.status = 'canceled' BEGIN SELECT RAISE(ABORT, 'stage cancellation rejected'); END`); err != nil {
			t.Fatal(err)
		}
		if _, err := service.CancelPipelineRun(ctx, userId, projectA, runId); err == nil || !strings.Contains(err.Error(), "stage cancellation rejected") {
			t.Fatalf("expected stage cancellation failure, got %v", err)
		}
		assertStored(status.WorkStatusRunning, false)
		if _, err := database.ExecContext(ctx, `DROP TRIGGER reject_stage_cancel`); err != nil {
			t.Fatal(err)
		}
		if _, err := service.CancelPipelineRun(ctx, userId, projectA, runId); err != nil {
			t.Fatal(err)
		}
		assertStored(status.WorkStatusCanceled, true)
	})
}

type rejectingRunDispatcher struct{ err error }

func (dispatcher rejectingRunDispatcher) DispatchPipelineRun(context.Context, pipelinerundto.PipelineRunDispatchInput) error {
	return dispatcher.err
}
