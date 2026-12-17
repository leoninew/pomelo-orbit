package pipelinerunsvc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestExecutionReadFailuresCompleteRunWithBoundedCleanup(t *testing.T) {
	readFailure := errors.New("storage read failed")
	cleanupFailure := errors.New("storage completion failed")
	for _, test := range []struct {
		name        string
		failRead    int
		snapshotErr error
		cancel      bool
		completeErr error
	}{
		{name: "initial run read", failRead: 1},
		{name: "snapshot read", snapshotErr: readFailure},
		{name: "final run read", failRead: 2},
		{name: "worker cancellation", failRead: 1, cancel: true},
		{name: "cleanup failure propagates", failRead: 1, completeErr: cleanupFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			target := readyLocalTarget()
			variables, err := pipelinevariable.MarshalRuntimeVariableSnapshot(pipelinevariable.RuntimeVariables{Global: map[string]any{"repository_ref": "main"}}, []model.VariableDeclaration{{Name: "repository_ref", Value: "main", Source: "runtime", Editable: true}})
			if err != nil {
				t.Fatal(err)
			}
			store := &executionFailureStore{failRead: test.failRead, readErr: readFailure, snapshotErr: test.snapshotErr, completeErr: test.completeErr,
				run: model.PipelineRun{Id: "run-1", RepositoryId: "repo-1", RepositoryRef: "main", VariablesSnapshot: variables, Status: status.WorkStatusRunning}}
			applyRunTargetSnapshot(&store.run, target)
			if test.cancel {
				store.beforeRead = cancel
			}
			service := ExecutionService{repositories: store, pipelines: store, pipelineRuns: store, targetResolver: directTriggerTargetResolver{target: target}, workspace: executionWorkspace{}, executionTimeout: time.Minute, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
			err = service.ExecutePipelineRun(ctx, pipelinerundto.ExecutePipelineRunInput{ProjectId: "project-1", PipelineRunId: "run-1", Attempt: 1})
			if !errors.Is(err, readFailure) {
				t.Fatalf("execution error=%v", err)
			}
			if test.completeErr != nil && !errors.Is(err, cleanupFailure) {
				t.Fatalf("cleanup failure lost: %v", err)
			}
			if store.completedStatus != status.WorkStatusFaulted || !strings.Contains(store.completedMessage, readFailure.Error()) {
				t.Fatalf("completion=%q/%q", store.completedStatus, store.completedMessage)
			}
			if store.cleanupCanceled || !store.cleanupBounded {
				t.Fatal("cleanup must have its own live, bounded context")
			}
		})
	}
}

type executionFailureStore struct {
	repository.RepositoryStore
	repository.PipelineStore
	repository.PipelineRunStore
	run                               model.PipelineRun
	readCount, failRead               int
	readErr, snapshotErr, completeErr error
	beforeRead                        func()
	completedStatus, completedMessage string
	completeCalls                     int
	cleanupCanceled, cleanupBounded   bool
	readCanceled, readBounded         bool
	completedStage                    model.PipelineStageRun
}

type executionWorkspace struct{ pipelinerunport.Workspace }

func (executionWorkspace) CreateRunDirectories(string, string) error { return nil }
func (w executionWorkspace) WorkspaceForTarget(context.Context, environmentport.Target) (pipelinerunport.Workspace, error) {
	return w, nil
}

func (s *executionFailureStore) CompletePipelineStageRun(ctx context.Context, _ string, stage model.PipelineStageRun) (bool, error) {
	s.completedStage = stage
	s.cleanupCanceled = ctx.Err() != nil
	_, s.cleanupBounded = ctx.Deadline()
	return true, nil
}

func TestStageFailurePersistsAfterExecutionCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &executionFailureStore{}
	executor := Executor{pipelineRuns: store, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if executor.failStage(ctx, "project-1", model.PipelineStageRun{Id: "stage-1"}, "execution canceled") {
		t.Fatal("canceled stage succeeded")
	}
	if store.completedStage.Status != status.WorkStatusFaulted || store.cleanupCanceled || !store.cleanupBounded {
		t.Fatalf("stage cleanup failed: %+v", store.completedStage)
	}
}

func TestExecutionWorkspaceLockSerializesSameWorkspaceAndHonorsCancel(t *testing.T) {
	target := readyLocalTarget()
	variables, err := pipelinevariable.MarshalRuntimeVariableSnapshot(
		pipelinevariable.RuntimeVariables{Global: map[string]any{"repository_ref": "main"}},
		[]model.VariableDeclaration{{Name: "repository_ref", Value: "main", Source: "runtime", Editable: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	newService := func(locker *workspaceLocker, store *executionFailureStore, workspace pipelinerunport.Workspace) ExecutionService {
		return ExecutionService{
			repositories:     store,
			pipelines:        store,
			pipelineRuns:     store,
			targetResolver:   directTriggerTargetResolver{target: target},
			workspace:        workspace,
			executionTimeout: time.Minute,
			pollInterval:     5 * time.Millisecond,
			logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
			workspaceLocks:   locker,
		}
	}

	t.Run("waits until previous workspace owner releases lock", func(t *testing.T) {
		locker := newWorkspaceLocker()
		unlock, err := locker.Lock(t.Context(), workspaceLockKey(target.Environment.Id, "repo"))
		if err != nil {
			t.Fatal(err)
		}
		store := &executionFailureStore{
			run: model.PipelineRun{Id: "run-2", RepositoryId: "repo-1", RepositoryRef: "main", VariablesSnapshot: variables, Status: status.WorkStatusRunning},
		}
		applyRunTargetSnapshot(&store.run, target)
		entered := make(chan struct{}, 1)
		workspace := notifyingWorkspace{onCreate: func() { entered <- struct{}{} }}
		service := newService(locker, store, workspace)

		done := make(chan error, 1)
		go func() {
			done <- service.ExecutePipelineRun(t.Context(), pipelinerundto.ExecutePipelineRunInput{ProjectId: "project-1", PipelineRunId: "run-2", Attempt: 1})
		}()

		select {
		case <-entered:
			t.Fatal("second run entered workspace while lock was still held")
		case <-time.After(30 * time.Millisecond):
		}

		unlock()

		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for second run to enter workspace after unlock")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("second run failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for second run completion")
		}
		if store.completedStatus != status.WorkStatusRanToCompletion {
			t.Fatalf("completed status = %q, want %q", store.completedStatus, status.WorkStatusRanToCompletion)
		}
	})

	t.Run("returns cleanly when canceled while waiting for workspace lock", func(t *testing.T) {
		locker := newWorkspaceLocker()
		unlock, err := locker.Lock(t.Context(), workspaceLockKey(target.Environment.Id, "repo"))
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		store := &executionFailureStore{
			run: model.PipelineRun{Id: "run-3", RepositoryId: "repo-1", RepositoryRef: "main", VariablesSnapshot: variables, Status: status.WorkStatusRunning},
		}
		applyRunTargetSnapshot(&store.run, target)
		entered := make(chan struct{}, 1)
		workspace := notifyingWorkspace{onCreate: func() { entered <- struct{}{} }}
		service := newService(locker, store, workspace)

		store.run.Status = status.WorkStatusCanceled
		cancel()
		if err := service.ExecutePipelineRun(ctx, pipelinerundto.ExecutePipelineRunInput{ProjectId: "project-1", PipelineRunId: "run-3", Attempt: 1}); err != nil {
			t.Fatalf("canceled waiting run returned error: %v", err)
		}
		select {
		case <-entered:
			t.Fatal("canceled run must not create workspace directories")
		default:
		}
		if store.completedStatus != "" {
			t.Fatalf("canceled run must not overwrite status, got %q", store.completedStatus)
		}
	})

	t.Run("does not block different repository in same environment", func(t *testing.T) {
		locker := newWorkspaceLocker()
		unlock, err := locker.Lock(t.Context(), workspaceLockKey(target.Environment.Id, "other-repo"))
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		store := &executionFailureStore{
			run: model.PipelineRun{Id: "run-4", RepositoryId: "repo-1", RepositoryRef: "main", VariablesSnapshot: variables, Status: status.WorkStatusRunning},
		}
		applyRunTargetSnapshot(&store.run, target)
		service := newService(locker, store, executionWorkspace{})
		if err := service.ExecutePipelineRun(t.Context(), pipelinerundto.ExecutePipelineRunInput{ProjectId: "project-1", PipelineRunId: "run-4", Attempt: 1}); err != nil {
			t.Fatalf("independent repo run failed: %v", err)
		}
		if store.completedStatus != status.WorkStatusRanToCompletion {
			t.Fatalf("completed status = %q, want %q", store.completedStatus, status.WorkStatusRanToCompletion)
		}
	})
}

type notifyingWorkspace struct {
	executionWorkspace
	onCreate func()
}

func (w notifyingWorkspace) CreateRunDirectories(string, string) error {
	if w.onCreate != nil {
		w.onCreate()
	}
	return nil
}

func (w notifyingWorkspace) WorkspaceForTarget(context.Context, environmentport.Target) (pipelinerunport.Workspace, error) {
	return w, nil
}

func (*executionFailureStore) HasCDConfigurationReferences(context.Context, string) (bool, error) {
	return false, nil
}
func (*executionFailureStore) BeginPipelineRun(context.Context, string, string) (bool, error) {
	return true, nil
}
func (s *executionFailureStore) PipelineRun(ctx context.Context, _ string, _ string) (model.PipelineRun, error) {
	s.readCount++
	s.readCanceled = ctx.Err() != nil
	_, s.readBounded = ctx.Deadline()
	if s.beforeRead != nil {
		s.beforeRead()
	}
	if s.readCount == s.failRead {
		return model.PipelineRun{}, s.readErr
	}
	return s.run, nil
}
func (*executionFailureStore) Repository(context.Context, string) (model.Repository, error) {
	return model.Repository{Id: "repo-1", Code: "repo"}, nil
}
func (s *executionFailureStore) PipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return model.PipelineSnapshot{StagesSnapshot: "[]"}, s.snapshotErr
}
func (*executionFailureStore) ListPipelineStageRuns(context.Context, string, string) ([]model.PipelineStageRun, error) {
	return nil, nil
}
func (*executionFailureStore) PipelineRunVersionBinding(context.Context, string, string) (model.PipelineRunVersionBinding, error) {
	return model.PipelineRunVersionBinding{}, repository.ErrNotFound
}
func (s *executionFailureStore) CompletePipelineRun(ctx context.Context, _, _, statusValue, message string) (bool, error) {
	s.completeCalls++
	s.completedStatus, s.completedMessage = statusValue, message
	s.cleanupCanceled = ctx.Err() != nil
	_, s.cleanupBounded = ctx.Deadline()
	return true, s.completeErr
}
