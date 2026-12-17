package pipelinerunsvc

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestExecutionNoDuplicateFailRunAndIdempotentCancel(t *testing.T) {
	target := readyLocalTarget()
	store := &executionFailureStore{
		run:         model.PipelineRun{Id: "run-1", RepositoryId: "repo-1", RepositoryRef: "main", Status: status.WorkStatusRunning},
		completeErr: errors.New("db write failed"),
	}
	// Missing target snapshot triggers explicit fail(...) in ExecutePipelineRun;
	// if completeErr != nil, defer must NOT call failRun a second time.
	service := ExecutionService{
		repositories:     store,
		pipelines:        store,
		pipelineRuns:     store,
		targetResolver:   directTriggerTargetResolver{target: target},
		workspace:        executionWorkspace{},
		executionTimeout: time.Minute,
	}
	err := service.ExecutePipelineRun(context.Background(), pipelinerundto.ExecutePipelineRunInput{
		ProjectId: "project-1", PipelineRunId: "run-1", Attempt: 1,
	})
	if err == nil || store.completeCalls != 1 {
		t.Fatalf("completeCalls = %d, err = %v; want exactly 1 failRun call", store.completeCalls, err)
	}

	// pipelineExecutionContext cancel must be safe to call multiple times without panic.
	_, cancel := service.pipelineExecutionContext(context.Background(), "project-1", "run-1")
	cancel()
	cancel()
}

func TestExecutionTimeoutUsesBoundedReadForFinalStatus(t *testing.T) {
	target := readyLocalTarget()
	variables, err := pipelinevariable.MarshalRuntimeVariableSnapshot(
		pipelinevariable.RuntimeVariables{Global: map[string]any{"repository_ref": "main"}},
		[]model.VariableDeclaration{{Name: "repository_ref", Value: "main", Source: "runtime", Editable: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	store := &executionFailureStore{
		run: model.PipelineRun{Id: "run-1", RepositoryId: "repo-1", RepositoryRef: "main", VariablesSnapshot: variables, Status: status.WorkStatusRunning},
	}
	applyRunTargetSnapshot(&store.run, target)
	workspace := notifyingWorkspace{onCreate: func() { cancel() }}
	service := ExecutionService{
		repositories:     store,
		pipelines:        store,
		pipelineRuns:     store,
		targetResolver:   directTriggerTargetResolver{target: target},
		workspace:        workspace,
		executionTimeout: time.Minute,
	}
	if err := service.ExecutePipelineRun(ctx, pipelinerundto.ExecutePipelineRunInput{
		ProjectId: "project-1", PipelineRunId: "run-1", Attempt: 1,
	}); err != nil {
		t.Fatalf("ExecutePipelineRun err = %v", err)
	}
	if store.readCanceled || !store.readBounded {
		t.Fatalf("final PipelineRun read must use live bounded context: canceled=%v bounded=%v", store.readCanceled, store.readBounded)
	}
}

type stageCompleteSkipStore struct {
	remoteExecutionStore
	updated           bool
	completedStage    model.PipelineStageRun
	artifactCreatedAt time.Time
}

func (s *stageCompleteSkipStore) CompletePipelineStageRun(_ context.Context, _ string, stage model.PipelineStageRun) (bool, error) {
	s.completedStage = stage
	return s.updated, nil
}
func (s *stageCompleteSkipStore) CreatePipelineRunOutput(_ context.Context, output model.PipelineRunOutput) error {
	s.artifactCreatedAt = time.Now().UTC()
	return s.remoteExecutionStore.CreatePipelineRunOutput(context.Background(), output)
}

type failingOutputRunner struct {
	output   string
	exitCode int
}

func (r failingOutputRunner) Run(_ context.Context, opts pipelinerunport.RunOptions) (int, error) {
	_, _ = io.WriteString(opts.LogWriter, r.output)
	return r.exitCode, nil
}
func (failingOutputRunner) RunCommand(context.Context, pipelinerunport.RunOptions, string) (string, error) {
	time.Sleep(5 * time.Millisecond)
	return "ok", nil
}

func TestExecutorCompleteStageSkipNilLoggerTailCapAndFinishedAtOrder(t *testing.T) {
	// 1. CompletePipelineStageRun returning updated=false makes stage fail and skips version fork.
	skipStore := &stageCompleteSkipStore{updated: false}
	forker := &buildVersionForkerStub{}
	executor := Executor{
		pipelineRuns:      skipStore,
		registryArtifacts: skipStore,
		versionForker:     forker,
		workspace:         &remoteWorkspaceStub{},
		logStore:          &remoteLogStub{},
		runner:            &remoteRunnerStub{},
		logger:            nil, // must not panic when logger is nil
	}
	stages := []model.StageDefinition{{Id: "s1", Name: "build", Image: "alpine", Script: "echo ok"}}
	stageRuns := map[string]model.PipelineStageRun{"s1": {Id: "sr1", StageId: "s1", StageName: "build"}}
	ok, msg := executor.Execute(context.Background(), context.Background(), "proj-1", model.PipelineRun{Id: "run-1"}, model.Repository{Code: "repo"}, pipelinevariable.RuntimeVariables{Global: map[string]any{}}, stages, stageRuns)
	if ok || !strings.Contains(msg, "build") {
		t.Fatalf("expected failure when CompletePipelineStageRun updated=false: ok=%v msg=%q", ok, msg)
	}

	// 2. Success path sets FinishedAt AFTER saveArtifacts completes.
	orderStore := &stageCompleteSkipStore{updated: true}
	executor2 := Executor{
		pipelineRuns:      orderStore,
		registryArtifacts: orderStore,
		workspace:         &remoteWorkspaceStub{},
		logStore:          &remoteLogStub{},
		runner:            failingOutputRunner{output: "ok\n", exitCode: 0},
		logger:            nil,
	}
	stages2 := []model.StageDefinition{{
		Id: "s1", Name: "build", Image: "alpine", Script: "echo ok",
		Artifacts: []model.ArtifactConfig{{Name: "cmd", Collector: "command", Command: "echo ok", Format: "text"}},
	}}
	ok, msg = executor2.Execute(context.Background(), context.Background(), "proj-1", model.PipelineRun{Id: "run-1"}, model.Repository{Code: "repo"}, pipelinevariable.RuntimeVariables{Global: map[string]any{}}, stages2, stageRuns)
	if !ok || msg != "" {
		t.Fatalf("stage2 ok=%v msg=%q", ok, msg)
	}
	if orderStore.completedStage.FinishedAt == nil || orderStore.completedStage.FinishedAt.Before(orderStore.artifactCreatedAt.Truncate(time.Microsecond)) {
		t.Fatalf("FinishedAt=%v must not precede artifact save=%v", orderStore.completedStage.FinishedAt, orderStore.artifactCreatedAt)
	}

	// 3. Failure log tail is bounded and UTF-8 safe without calling LogReader.Read.
	hugeLine := strings.Repeat("界", 2000) + "\n"
	failStore := &stageCompleteSkipStore{updated: true}
	executor3 := Executor{
		pipelineRuns: failStore,
		workspace:    &remoteWorkspaceStub{},
		logStore:     &remoteLogStub{},
		runner:       failingOutputRunner{output: strings.Repeat("noise\n", 4000) + hugeLine, exitCode: 2},
		logger:       nil,
	}
	ok, _ = executor3.Execute(context.Background(), context.Background(), "proj-1", model.PipelineRun{Id: "run-1"}, model.Repository{Code: "repo"}, pipelinevariable.RuntimeVariables{Global: map[string]any{}}, stages, stageRuns)
	if ok {
		t.Fatal("expected non-zero exit stage to fail")
	}
	if failStore.completedStage.ErrorMessage == nil || len(*failStore.completedStage.ErrorMessage) > maxStageErrorMessageBytes || !utf8.ValidString(*failStore.completedStage.ErrorMessage) {
		t.Fatalf("stage error message invalid or oversized: len=%d valid=%v", len(*failStore.completedStage.ErrorMessage), utf8.ValidString(*failStore.completedStage.ErrorMessage))
	}
}

func TestForkBuildVersionSkipsWhenExecutionCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &forkBuildVersionStoreStub{binding: model.PipelineRunVersionBinding{SourceVersionId: "v1"}}
	forker := &buildVersionForkerStub{}
	err := forkBuildVersion(ctx, store, store, &transactionRunnerStub{}, forker, "proj-1", model.PipelineRun{Id: "run-1"}, nil, "20261217090000")
	if !errors.Is(err, context.Canceled) || forker.calledInTransaction {
		t.Fatalf("canceled forkBuildVersion err=%v called=%v", err, forker.calledInTransaction)
	}
}

func TestTriggerSetsUTCCreatedAtAndParseOptionalRunTimeUTC(t *testing.T) {
	environment := &runTargetEnvironmentStore{target: readyLocalTarget()}
	repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://git.example.test/repo.git", DefaultBranch: "main"}
	service, runStore := targetTestService(environment, repo)
	before := time.Now().UTC().Add(-time.Second)
	created, err := service.TriggerPipeline(context.Background(), "user-1", "project-1", "pipeline-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if created.Run.CreatedAt.IsZero() || created.Run.CreatedAt.Location() != time.UTC || created.Run.CreatedAt.Before(before) {
		t.Fatalf("TriggerPipeline CreatedAt = %v (loc=%v), want recent UTC", created.Run.CreatedAt, created.Run.CreatedAt.Location())
	}
	runStore.run = created.Run

	// Parse non-UTC timestamp -> UTC
	parsed, err := parseOptionalRunTime("2026-12-17T08:30:00+08:00", "date_from")
	if err != nil || parsed == nil || parsed.Location() != time.UTC || parsed.Hour() != 0 || parsed.Minute() != 30 {
		t.Fatalf("parseOptionalRunTime = %v, err=%v", parsed, err)
	}
}

type countingStore struct {
	directTriggerProjectStore
	directTriggerPipelineStore
	directTriggerPipelineRunStore
	membershipCalls int
	pipelineCalls   int
	snapshotCalls   int
	runsPage        repository.Page[model.PipelineRun]
	lastSearch      string
	cancelOK        bool
	reReadRun       model.PipelineRun
	reReadErr       error
	readCount       int
}

func (*countingStore) HasCDConfigurationReferences(context.Context, string) (bool, error) {
	return false, nil
}
func (s *countingStore) IsProjectMember(ctx context.Context, projectId, userId string) (bool, error) {
	s.membershipCalls++
	return s.directTriggerProjectStore.IsProjectMember(ctx, projectId, userId)
}
func (s *countingStore) Pipeline(ctx context.Context, projectId, id string) (model.Pipeline, error) {
	s.pipelineCalls++
	return s.directTriggerPipelineStore.Pipeline(ctx, projectId, id)
}
func (s *countingStore) PipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	s.snapshotCalls++
	return model.PipelineSnapshot{Id: "snap-shared", StagesSnapshot: `[]`}, nil
}
func (s *countingStore) LatestPipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return model.PipelineSnapshot{Id: "snap-shared", PipelineVersion: 1, StagesSnapshot: `[]`}, nil
}
func (s *countingStore) ListPipelineRuns(_ context.Context, _, _, _ string, _, _ *time.Time, search string, _, _ int) (repository.Page[model.PipelineRun], error) {
	s.lastSearch = search
	return s.runsPage, nil
}
func (s *countingStore) PipelineRun(context.Context, string, string) (model.PipelineRun, error) {
	s.readCount++
	if s.readCount > 1 && (s.reReadErr != nil || s.reReadRun.Id != "") {
		return s.reReadRun, s.reReadErr
	}
	return s.run, nil
}
func (s *countingStore) CancelPipelineRun(context.Context, string, string) (bool, error) {
	return s.cancelOK, nil
}

func TestServiceQueryCachesSnapshotsRetryAuthOnceCancelCASReReadAndCDValidation(t *testing.T) {
	// 1. EnsureNoCDConfigurationReferences rejects empty project_id
	if err := (Service{}).EnsureNoCDConfigurationReferences(context.Background(), "user-1", ""); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("empty projectId err = %v, want KindValidation", err)
	}

	// 2. ListPipelineRuns caches snapshot per SnapshotId and forwards search
	store := &countingStore{
		runsPage: repository.Page[model.PipelineRun]{
			Items: []model.PipelineRun{
				{Id: "run-1", SnapshotId: "snap-shared", VariablesSnapshot: `[]`},
				{Id: "run-2", SnapshotId: "snap-shared", VariablesSnapshot: `[]`},
				{Id: "run-3", SnapshotId: "snap-shared", VariablesSnapshot: `[]`},
			},
			Total: 3, Page: 1, PerPage: 20,
		},
	}
	svc := Service{projects: store, pipelines: store, pipelineRuns: store}
	page, err := svc.ListPipelineRuns(context.Background(), "user-1", pipelinerundto.PipelineRunListInput{
		ProjectId: "proj-1", Search: "api", Page: 1, PerPage: 20,
	})
	if err != nil || len(page.Items) != 3 || store.lastSearch != "api" || store.snapshotCalls != 1 {
		t.Fatalf("ListPipelineRuns len=%d search=%q snapshotCalls=%d err=%v", len(page.Items), store.lastSearch, store.snapshotCalls, err)
	}

	// 3. CancelPipelineRun CAS failure re-reads actual status
	cancelStore := &countingStore{
		directTriggerPipelineRunStore: directTriggerPipelineRunStore{
			run: model.PipelineRun{Id: "run-1", Status: status.WorkStatusRunning},
		},
		cancelOK:  false,
		reReadRun: model.PipelineRun{Id: "run-1", Status: status.WorkStatusRanToCompletion},
	}
	cancelSvc := Service{projects: cancelStore, pipelineRuns: cancelStore}
	_, err = cancelSvc.CancelPipelineRun(context.Background(), "user-1", "proj-1", "run-1")
	if err == nil || !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), status.WorkStatusRanToCompletion) {
		t.Fatalf("CancelPipelineRun CAS re-read err = %v, want actual status %s", err, status.WorkStatusRanToCompletion)
	}

	// 4. RetryPipelineRun performs single membership check and single Pipeline lookup
	projectId, repoId := "proj-1", "repo-1"
	retryStore := &countingStore{
		directTriggerPipelineStore: directTriggerPipelineStore{
			pipeline: model.Pipeline{Id: "pipe-1", ProjectId: &projectId, RepositoryId: &repoId, Kind: model.PipelineKindApplication, Version: 1, VariableDeclarations: `[]`},
		},
		directTriggerPipelineRunStore: directTriggerPipelineRunStore{
			run: model.PipelineRun{Id: "run-prev", PipelineId: "pipe-1", Status: status.WorkStatusFaulted, VariablesSnapshot: `[]`},
		},
	}
	retrySvc := Service{
		projects:       retryStore,
		repositories:   directTriggerRepositoryStore{repository: model.Repository{Id: repoId, Code: "repo", RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://git.example.test/repo.git", DefaultBranch: "main"}},
		pipelines:      retryStore,
		pipelineRuns:   retryStore,
		targetResolver: directTriggerTargetResolver{target: readyLocalTarget()},
		workspace:      directTriggerWorkspace{},
	}
	if _, err := retrySvc.RetryPipelineRun(context.Background(), "user-1", projectId, "run-prev"); err != nil {
		t.Fatal(err)
	}
	if retryStore.membershipCalls != 1 || retryStore.pipelineCalls != 1 {
		t.Fatalf("RetryPipelineRun membershipCalls=%d pipelineCalls=%d, want 1 and 1", retryStore.membershipCalls, retryStore.pipelineCalls)
	}
}

func TestWaitPipelineRunPollsLightweightWithoutEnrichingIntermediateTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runStore := &waitRunStore{statuses: []string{
			status.WorkStatusWaitingToRun,
			status.WorkStatusRunning,
			status.WorkStatusRunning,
			status.WorkStatusRanToCompletion,
		}}
		pipeStore := &countingStore{}
		svc := Service{projects: pipeStore, pipelineRuns: runStore, pipelines: pipeStore}
		got, err := svc.WaitPipelineRun(t.Context(), "user-1", "project-1", "run-1", nil)
		if err != nil || got.TimedOut || got.Run.Run.Status != status.WorkStatusRanToCompletion {
			t.Fatalf("wait = %+v, err = %v", got, err)
		}
		if pipeStore.membershipCalls != 1 || pipeStore.snapshotCalls != 1 || runStore.stageListCalls != 1 {
			t.Fatalf("wait queries: membership=%d snapshot=%d stages=%d; want 1, 1, 1",
				pipeStore.membershipCalls, pipeStore.snapshotCalls, runStore.stageListCalls)
		}
	})
}

func TestTargetRawErrorsMappedToAppError(t *testing.T) {
	if _, err := workspaceForTarget(context.Background(), nil, environmentport.Target{
		Environment: model.Environment{WorkspaceRoot: ""},
		Access:      model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("empty workspace root err = %v, want KindValidation", err)
	}
	if _, err := (Service{
		targetResolver: directTriggerTargetResolver{target: readySSHTarget()},
	}).runtimeForRun(context.Background(), "proj-1", func() model.PipelineRun {
		r := model.PipelineRun{Id: "run-1"}
		applyRunTargetSnapshot(&r, readySSHTarget())
		return r
	}()); !apperror.IsKind(err, apperror.KindUnavailable) {
		t.Fatalf("missing remote runtime err = %v, want KindUnavailable", err)
	}
}
