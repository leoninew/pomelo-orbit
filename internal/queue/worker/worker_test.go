package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestWorkerCompletesClaimedTask(t *testing.T) {
	testWorkerDelivery(t, nil, nil)
}

func TestWorkerRecordsHandlerFailure(t *testing.T) {
	testWorkerDelivery(t, errors.New("execution failed"), nil)
}

func TestWorkerPropagatesResultPersistenceFailure(t *testing.T) {
	for _, handlerErr := range []error{nil, errors.New("execution failed")} {
		name := "complete"
		if handlerErr != nil {
			name = "fail"
		}
		t.Run(name, func(t *testing.T) {
			testWorkerDelivery(t, handlerErr, errors.New("result store unavailable"))
		})
	}
}

func TestWorkerRecoversFromHandlerPanic(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-panic", TaskType: status.TaskTypePipelineRunExecute, Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed}
	router := NewRouter()
	router.Register(claimed.TaskType, HandlerFunc(func(_ context.Context, _ tasksvc.Task) error {
		panic("boom")
	}))

	w := New(repo, router, nil, Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, Concurrency: 1})
	if err := w.runOnce(context.Background(), 0); err != nil {
		t.Fatalf("runOnce returned error after recovered panic: %v", err)
	}
	if repo.failed != claimed.Id || repo.lockedBy != "worker-1" || repo.attempts != 1 {
		t.Fatalf("unexpected fail recording: id=%s lockedBy=%s attempts=%d", repo.failed, repo.lockedBy, repo.attempts)
	}
	if !strings.Contains(repo.message, "task handler panicked: boom") {
		t.Fatalf("unexpected panic failure message: %q", repo.message)
	}
}

func TestWorkerPersistsDeliveryResultAfterParentContextCanceled(t *testing.T) {
	for _, handlerErr := range []error{nil, errors.New("canceled mid-flight")} {
		name := "complete"
		if handlerErr != nil {
			name = "fail"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			claimed := tasksvc.Task{Id: "task-shutdown", TaskType: status.TaskTypeDeploymentDeploy, Attempts: 1, MaxAttempts: 1}
			repo := &deliveryStore{task: claimed}
			router := NewRouter()
			router.Register(claimed.TaskType, HandlerFunc(func(_ context.Context, _ tasksvc.Task) error {
				cancel()
				return handlerErr
			}))

			w := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, Concurrency: 1})
			if err := w.runOnce(ctx, 0); err != nil {
				t.Fatalf("runOnce returned error: %v", err)
			}
			if repo.resultCtx == nil {
				t.Fatal("expected persistence context to be captured")
			}
			if repo.resultCtxErr != nil {
				t.Fatalf("persistence context must not inherit parent cancellation during persistence: %v", repo.resultCtxErr)
			}
			if !repo.resultCtxHasDeadline {
				t.Fatal("persistence context must have a bounded deadline")
			}
		})
	}
}

func TestWorkerRunValidatesDependenciesAndStopsCleanly(t *testing.T) {
	router := NewRouter()
	repo := &deliveryStore{empty: true}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	for _, tc := range []struct {
		name string
		w    *Worker
		want string
	}{
		{"nil repo", New(nil, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, Concurrency: 1}), "repository"},
		{"nil router", New(repo, nil, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, Concurrency: 1}), "router"},
		{"zero poll", New(repo, router, logger, Config{PollInterval: 0, LeaseDuration: time.Second, Concurrency: 1}), "poll_interval"},
		{"zero lease", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: 0, Concurrency: 1}), "lease_duration"},
		{"zero concurrency", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, Concurrency: 0}), "concurrency"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.w.Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run err = %v, want substring %q", err, tc.want)
			}
		})
	}

	t.Run("exits cleanly on context cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		w := New(&deliveryStore{claimErr: context.Canceled}, router, nil, Config{
			WorkerId:      "worker-1",
			NodeId:        "node-a",
			PollInterval:  10 * time.Millisecond,
			LeaseDuration: time.Second,
			Concurrency:   1,
		})
		if err := w.Run(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Run err = %v, want context.Canceled", err)
		}
	})
}

func TestWorkerUnregisteredTaskTypeFailsTask(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-unknown", TaskType: "unknown.type", Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed}
	w := New(repo, NewRouter(), slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, Concurrency: 1})

	if err := w.runOnce(context.Background(), 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.failed != claimed.Id || !strings.Contains(repo.message, "no handler registered") {
		t.Fatalf("unexpected fail result: id=%s message=%q", repo.failed, repo.message)
	}
}

func TestWorkerPropagatesLeaseLostConflict(t *testing.T) {
	testWorkerDelivery(t, nil, repository.ErrStateConflict)
	testWorkerDelivery(t, errors.New("execution failed"), repository.ErrStateConflict)
}

func testWorkerDelivery(t *testing.T, handlerErr, storeErr error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	claimed := tasksvc.Task{Id: "task-1", TaskType: status.TaskTypePipelineRunExecute, PayloadJSON: `{"pipeline_run_id":"run-1"}`, Attempts: 2, MaxAttempts: 3}
	repo := &deliveryStore{task: claimed, resultError: storeErr}
	router := NewRouter()
	calls := 0
	router.Register(claimed.TaskType, HandlerFunc(func(gotCtx context.Context, item tasksvc.Task) error {
		calls++
		if gotCtx != ctx || item.Id != claimed.Id || item.PayloadJSON != claimed.PayloadJSON || item.Attempts != claimed.Attempts {
			t.Fatalf("handler lost lifecycle context or claimed task: %+v", item)
		}
		if repo.completed != "" || repo.failed != "" {
			t.Fatal("result persisted before handler")
		}
		return handlerErr
	}))
	worker := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, Concurrency: 1})
	err := worker.runOnce(ctx, 0)
	if storeErr == nil {
		if err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, storeErr) || (handlerErr != nil && !errors.Is(err, handlerErr)) {
		t.Fatalf("delivery error=%v, want storage error and original handler failure", err)
	}
	if calls != 1 || repo.workerId != "worker-1" || repo.nodeId != "node-a" || repo.lease != time.Minute || repo.claimCtx != ctx {
		t.Fatalf("claim worker=%s node=%s lease=%v handler calls=%d", repo.workerId, repo.nodeId, repo.lease, calls)
	}
	if repo.lockedBy != "worker-1" || repo.attempts != claimed.Attempts {
		t.Fatalf("fence args lockedBy=%q attempts=%d, want worker-1 / %d", repo.lockedBy, repo.attempts, claimed.Attempts)
	}
	if handlerErr == nil {
		if repo.completed != claimed.Id || repo.failed != "" {
			t.Fatalf("complete=%s fail=%s", repo.completed, repo.failed)
		}
	} else if repo.failed != claimed.Id || repo.message != handlerErr.Error() || repo.completed != "" {
		t.Fatalf("complete=%s fail=%s message=%s", repo.completed, repo.failed, repo.message)
	}
}

type deliveryStore struct {
	task                 tasksvc.Task
	empty                bool
	claimErr             error
	claimCtx             context.Context
	resultCtx            context.Context
	resultCtxErr         error
	resultCtxHasDeadline bool
	workerId             string
	nodeId               string
	lease                time.Duration
	completed            string
	failed               string
	lockedBy             string
	attempts             int
	message              string
	resultError          error
}

func (s *deliveryStore) ClaimNext(ctx context.Context, workerId string, nodeId string, lease time.Duration) (*tasksvc.Task, error) {
	s.claimCtx, s.workerId, s.nodeId, s.lease = ctx, workerId, nodeId, lease
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if s.empty {
		return nil, nil
	}
	copied := s.task
	return &copied, nil
}

func (s *deliveryStore) Complete(ctx context.Context, id string, lockedBy string, attempts int) error {
	_, hasDeadline := ctx.Deadline()
	s.resultCtx, s.resultCtxErr, s.resultCtxHasDeadline = ctx, ctx.Err(), hasDeadline
	s.completed, s.lockedBy, s.attempts = id, lockedBy, attempts
	return s.resultError
}

func (s *deliveryStore) Fail(ctx context.Context, id string, lockedBy string, attempts int, message string) error {
	_, hasDeadline := ctx.Deadline()
	s.resultCtx, s.resultCtxErr, s.resultCtxHasDeadline = ctx, ctx.Err(), hasDeadline
	s.failed, s.lockedBy, s.attempts, s.message = id, lockedBy, attempts, message
	return s.resultError
}
