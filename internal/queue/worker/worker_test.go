package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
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

	w := New(repo, router, nil, Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, HeartbeatInterval: 10 * time.Second, Concurrency: 1})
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

			w := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, HeartbeatInterval: 10 * time.Second, Concurrency: 1})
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
		{"nil repo", New(nil, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, HeartbeatInterval: 100 * time.Millisecond, Concurrency: 1}), "repository"},
		{"nil router", New(repo, nil, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, HeartbeatInterval: 100 * time.Millisecond, Concurrency: 1}), "router"},
		{"zero poll", New(repo, router, logger, Config{PollInterval: 0, LeaseDuration: time.Second, HeartbeatInterval: 100 * time.Millisecond, Concurrency: 1}), "poll_interval"},
		{"zero lease", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: 0, HeartbeatInterval: 100 * time.Millisecond, Concurrency: 1}), "lease_duration"},
		{"zero heartbeat", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, HeartbeatInterval: 0, Concurrency: 1}), "heartbeat_interval"},
		{"heartbeat >= lease", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, HeartbeatInterval: time.Second, Concurrency: 1}), "heartbeat_interval"},
		{"zero concurrency", New(repo, router, logger, Config{PollInterval: time.Millisecond, LeaseDuration: time.Second, HeartbeatInterval: 100 * time.Millisecond, Concurrency: 0}), "concurrency"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.w.Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run err = %v, want substring %q", err, tc.want)
			}
		})
	}

	t.Run("exits cleanly on context cancel and runs initial reap", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		repo := &deliveryStore{claimErr: context.Canceled}
		w := New(repo, router, nil, Config{
			WorkerId:          "worker-1",
			NodeId:            "node-a",
			PollInterval:      10 * time.Millisecond,
			LeaseDuration:     time.Second,
			HeartbeatInterval: 100 * time.Millisecond,
			Concurrency:       1,
		})
		if err := w.Run(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Run err = %v, want context.Canceled", err)
		}
	})
}

func TestWorkerHeartbeatRenewsLongTaskAndStopsBeforePersistence(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-long", TaskType: status.TaskTypePipelineRunExecute, Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed}
	var renewAtComplete int64
	repo.onComplete = func() {
		renewAtComplete = repo.renewCalls.Load()
	}

	router := NewRouter()
	router.Register(claimed.TaskType, HandlerFunc(func(ctx context.Context, _ tasksvc.Task) error {
		deadline := time.Now().Add(time.Second)
		for repo.renewCalls.Load() < 2 && time.Now().Before(deadline) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			time.Sleep(5 * time.Millisecond)
		}
		if repo.renewCalls.Load() < 2 {
			t.Fatalf("expected >=2 heartbeat renewals during long task, got %d", repo.renewCalls.Load())
		}
		return nil
	}))

	w := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{
		WorkerId:          "worker-1",
		NodeId:            "node-a",
		PollInterval:      time.Second,
		LeaseDuration:     150 * time.Millisecond,
		HeartbeatInterval: 15 * time.Millisecond,
		Concurrency:       1,
	})
	if err := w.runOnce(context.Background(), 0); err != nil {
		t.Fatalf("runOnce returned error: %v", err)
	}
	if repo.completed != claimed.Id {
		t.Fatalf("expected task completion, got completed=%q failed=%q", repo.completed, repo.failed)
	}
	if repo.activeRenews.Load() != 0 {
		t.Fatalf("heartbeat goroutine still active after Complete: %d", repo.activeRenews.Load())
	}
	if repo.renewCalls.Load() != renewAtComplete {
		t.Fatalf("heartbeat renewed after Complete started: atComplete=%d final=%d", renewAtComplete, repo.renewCalls.Load())
	}
}

func TestWorkerHeartbeatConflictCancelsTaskImmediately(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-stolen", TaskType: status.TaskTypeDeploymentDeploy, Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed, renewErr: repository.ErrStateConflict, resultError: repository.ErrStateConflict}
	canceled := false
	router := NewRouter()
	router.Register(claimed.TaskType, HandlerFunc(func(ctx context.Context, _ tasksvc.Task) error {
		select {
		case <-ctx.Done():
			canceled = true
			return ctx.Err()
		case <-time.After(time.Second):
			return errors.New("task was not canceled after lease conflict")
		}
	}))

	w := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{
		WorkerId:          "worker-1",
		NodeId:            "node-a",
		PollInterval:      time.Second,
		LeaseDuration:     time.Second,
		HeartbeatInterval: 15 * time.Millisecond,
		Concurrency:       1,
	})
	err := w.runOnce(context.Background(), 0)
	if !canceled {
		t.Fatal("expected taskCtx to be canceled on ErrStateConflict")
	}
	if !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("expected ErrStateConflict, got %v", err)
	}
}

func TestWorkerHeartbeatContinuousFailurePastLeaseDeadlineCancelsTask(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-db-down", TaskType: status.TaskTypeDeploymentDeploy, Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed, renewErr: errors.New("transient db error")}
	canceled := false
	router := NewRouter()
	router.Register(claimed.TaskType, HandlerFunc(func(ctx context.Context, _ tasksvc.Task) error {
		select {
		case <-ctx.Done():
			canceled = true
			return ctx.Err()
		case <-time.After(time.Second):
			return errors.New("task was not canceled after lease deadline")
		}
	}))

	w := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{
		WorkerId:          "worker-1",
		NodeId:            "node-a",
		PollInterval:      time.Second,
		LeaseDuration:     60 * time.Millisecond,
		HeartbeatInterval: 15 * time.Millisecond,
		Concurrency:       1,
	})
	if err := w.runOnce(context.Background(), 0); err != nil {
		t.Fatalf("runOnce returned unexpected error: %v", err)
	}
	if !canceled {
		t.Fatal("expected taskCtx to be canceled after lease deadline passed")
	}
	if repo.renewCalls.Load() < 2 {
		t.Fatalf("expected multiple renewal attempts before deadline cancel, got %d", repo.renewCalls.Load())
	}
}

func TestWorkerSweeperReapsOnStartupAndPeriodically(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &deliveryStore{empty: true}
	w := New(repo, NewRouter(), slog.New(slog.NewTextHandler(io.Discard, nil)), Config{
		WorkerId:          "worker-1",
		NodeId:            "node-a",
		PollInterval:      100 * time.Millisecond,
		LeaseDuration:     100 * time.Millisecond,
		HeartbeatInterval: 15 * time.Millisecond,
		Concurrency:       1,
	})

	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	deadline := time.Now().Add(time.Second)
	for repo.reapCalls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v, want context.Canceled", err)
	}
	if repo.reapCalls.Load() < 2 {
		t.Fatalf("expected startup + periodic ReapExpired calls, got %d", repo.reapCalls.Load())
	}
}

func TestWorkerUnregisteredTaskTypeFailsTask(t *testing.T) {
	claimed := tasksvc.Task{Id: "task-unknown", TaskType: "unknown.type", Attempts: 1, MaxAttempts: 1}
	repo := &deliveryStore{task: claimed}
	w := New(repo, NewRouter(), slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, HeartbeatInterval: 10 * time.Second, Concurrency: 1})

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
		if item.Id != claimed.Id || item.PayloadJSON != claimed.PayloadJSON || item.Attempts != claimed.Attempts {
			t.Fatalf("handler lost claimed task: %+v", item)
		}
		if gotCtx.Err() != nil {
			t.Fatalf("expected active handler context, got %v", gotCtx.Err())
		}
		if repo.completed != "" || repo.failed != "" {
			t.Fatal("result persisted before handler")
		}
		return handlerErr
	}))
	worker := New(repo, router, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{WorkerId: "worker-1", NodeId: "node-a", PollInterval: time.Second, LeaseDuration: time.Minute, HeartbeatInterval: 10 * time.Second, Concurrency: 1})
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
	mu                   sync.Mutex
	task                 tasksvc.Task
	empty                bool
	claimErr             error
	renewErr             error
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
	renewCalls           atomic.Int64
	activeRenews         atomic.Int64
	reapCalls            atomic.Int64
	pruneCalls           atomic.Int64
	onComplete           func()
}

func (s *deliveryStore) ClaimNext(ctx context.Context, workerId string, nodeId string, lease time.Duration) (*tasksvc.Task, error) {
	s.mu.Lock()
	s.claimCtx, s.workerId, s.nodeId, s.lease = ctx, workerId, nodeId, lease
	claimErr, empty, copied := s.claimErr, s.empty, s.task
	s.mu.Unlock()
	if claimErr != nil {
		return nil, claimErr
	}
	if empty {
		return nil, nil
	}
	return &copied, nil
}

func (s *deliveryStore) RenewLease(_ context.Context, _ string, _ string, _ int, _ time.Duration) error {
	s.activeRenews.Add(1)
	defer s.activeRenews.Add(-1)
	s.renewCalls.Add(1)
	s.mu.Lock()
	err := s.renewErr
	s.mu.Unlock()
	return err
}

func (s *deliveryStore) ReapExpired(_ context.Context, _ string) (int64, error) {
	s.reapCalls.Add(1)
	return 0, nil
}

func (s *deliveryStore) PruneCompleted(_ context.Context, _ time.Duration) (int64, error) {
	s.pruneCalls.Add(1)
	return 0, nil
}

func (s *deliveryStore) Complete(ctx context.Context, id string, lockedBy string, attempts int) error {
	if s.onComplete != nil {
		s.onComplete()
	}
	_, hasDeadline := ctx.Deadline()
	s.mu.Lock()
	s.resultCtx, s.resultCtxErr, s.resultCtxHasDeadline = ctx, ctx.Err(), hasDeadline
	s.completed, s.lockedBy, s.attempts = id, lockedBy, attempts
	err := s.resultError
	s.mu.Unlock()
	return err
}

func (s *deliveryStore) Fail(ctx context.Context, id string, lockedBy string, attempts int, message string) error {
	_, hasDeadline := ctx.Deadline()
	s.mu.Lock()
	s.resultCtx, s.resultCtxErr, s.resultCtxHasDeadline = ctx, ctx.Err(), hasDeadline
	s.failed, s.lockedBy, s.attempts, s.message = id, lockedBy, attempts, message
	err := s.resultError
	s.mu.Unlock()
	return err
}
