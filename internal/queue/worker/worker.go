package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	resultPersistenceTimeout  = 5 * time.Second
	defaultCompletedRetention = 7 * 24 * time.Hour
	completedPruneInterval    = time.Hour
)

type Handler interface {
	Handle(ctx context.Context, task tasksvc.Task) error
}

type HandlerFunc func(ctx context.Context, task tasksvc.Task) error

func (f HandlerFunc) Handle(ctx context.Context, task tasksvc.Task) error {
	return f(ctx, task)
}

type Router struct {
	handlers map[string]Handler
}

func NewRouter() *Router {
	return &Router{handlers: map[string]Handler{}}
}

func (r *Router) Register(taskType string, handler Handler) {
	r.handlers[taskType] = handler
}

func (r *Router) Handle(ctx context.Context, item tasksvc.Task) error {
	handler, ok := r.handlers[item.TaskType]
	if !ok {
		return fmt.Errorf("no handler registered for task type: %s", item.TaskType)
	}
	return handler.Handle(ctx, item)
}

type Repository interface {
	ClaimNext(ctx context.Context, workerId string, nodeId string, lockTimeout time.Duration) (*tasksvc.Task, error)
	RenewLease(ctx context.Context, taskId string, lockedBy string, attempts int, leaseDuration time.Duration) error
	ReapExpired(ctx context.Context, nodeId string) (int64, error)
	PruneCompleted(ctx context.Context, olderThan time.Duration) (int64, error)
	Complete(ctx context.Context, taskId string, lockedBy string, attempts int) error
	Fail(ctx context.Context, taskId string, lockedBy string, attempts int, message string) error
}

type Worker struct {
	repo               Repository
	router             Handler
	logger             *slog.Logger
	workerId           string
	nodeId             string
	pollInterval       time.Duration
	leaseDuration      time.Duration
	heartbeatInterval  time.Duration
	completedRetention time.Duration
	concurrency        int
}

type Config struct {
	WorkerId           string
	NodeId             string
	PollInterval       time.Duration
	LeaseDuration      time.Duration
	HeartbeatInterval  time.Duration
	CompletedRetention time.Duration
	Concurrency        int
}

// New constructs a worker.
//
// ClaimNext owns the short claim transaction. The worker passes a lease-bound
// context to handlers without opening a transaction and renews the task lease
// in a background heartbeat goroutine. Complete/Fail persist the delivery
// result only after the heartbeat goroutine has stopped.
func New(repo Repository, router Handler, logger *slog.Logger, cfg Config) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	retention := cfg.CompletedRetention
	if retention <= 0 {
		retention = defaultCompletedRetention
	}
	return &Worker{
		repo:               repo,
		router:             router,
		logger:             logger,
		workerId:           cfg.WorkerId,
		nodeId:             cfg.NodeId,
		pollInterval:       cfg.PollInterval,
		leaseDuration:      cfg.LeaseDuration,
		heartbeatInterval:  cfg.HeartbeatInterval,
		completedRetention: retention,
		concurrency:        cfg.Concurrency,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	if w.repo == nil {
		return errors.New("worker repository is required")
	}
	if w.router == nil {
		return errors.New("worker router is required")
	}
	if w.pollInterval <= 0 {
		return errors.New("worker poll_interval must be positive")
	}
	if w.leaseDuration <= 0 {
		return errors.New("worker lease_duration must be positive")
	}
	if w.heartbeatInterval <= 0 || w.heartbeatInterval >= w.leaseDuration {
		return errors.New("worker heartbeat_interval must be positive and less than lease_duration")
	}
	if w.concurrency < 1 {
		return errors.New("worker concurrency must be at least 1")
	}

	logger := w.log()
	logger.Info(
		"background worker started",
		"worker_id", w.workerId,
		"node_id", w.nodeId,
		"concurrency", w.concurrency,
		"lease_duration", w.leaseDuration,
		"heartbeat_interval", w.heartbeatInterval,
	)

	w.reapExpired(ctx)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		w.runSweeper(ctx)
	}()
	for i := range w.concurrency {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			w.runSlot(ctx, slot)
		}(i)
	}

	<-ctx.Done()
	wg.Wait()
	logger.Info("background worker stopped", "worker_id", w.workerId, "node_id", w.nodeId)
	return ctx.Err()
}

func (w *Worker) runSweeper(ctx context.Context) {
	reapTicker := time.NewTicker(w.heartbeatInterval)
	defer reapTicker.Stop()
	pruneTicker := time.NewTicker(completedPruneInterval)
	defer pruneTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-reapTicker.C:
			w.reapExpired(ctx)
		case <-pruneTicker.C:
			w.pruneCompleted(ctx)
		}
	}
}

func (w *Worker) reapExpired(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	count, err := w.repo.ReapExpired(ctx, w.nodeId)
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return
		}
		w.log().Warn("failed to reap expired tasks", "error", err)
		return
	}
	if count > 0 {
		w.log().Warn("reaped expired background tasks", "count", count, "node_id", w.nodeId)
	}
}

func (w *Worker) pruneCompleted(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	count, err := w.repo.PruneCompleted(ctx, w.completedRetention)
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return
		}
		w.log().Warn("failed to prune completed tasks", "error", err)
		return
	}
	if count > 0 {
		w.log().Info("pruned completed background tasks", "count", count, "retention", w.completedRetention)
	}
}

func (w *Worker) runSlot(ctx context.Context, slot int) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}
		if err := w.runOnce(ctx, slot); err != nil {
			if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return
			}
			w.log().Error("worker iteration failed", "slot", slot, "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) runOnce(ctx context.Context, slot int) error {
	taskItem, err := w.repo.ClaimNext(ctx, w.workerId, w.nodeId, w.leaseDuration)
	if err != nil {
		return err
	}
	if taskItem == nil {
		return nil
	}

	logger := w.log().With("slot", slot, "task_id", taskItem.Id, "task_type", taskItem.TaskType, "attempt", taskItem.Attempts)
	logger.Info("task claimed")

	taskCtx, cancelTask := context.WithCancel(ctx)
	hbCtx, stopHB := context.WithCancel(ctx)
	hbDone := make(chan struct{})
	go w.runHeartbeat(hbCtx, logger, *taskItem, cancelTask, hbDone)

	execErr := w.executeHandler(taskCtx, logger, *taskItem)
	stopHB()
	<-hbDone
	cancelTask()

	if execErr != nil {
		logger.Error("task failed", "error", execErr)
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resultPersistenceTimeout)
		defer cancel()
		if failErr := w.repo.Fail(persistCtx, taskItem.Id, w.workerId, taskItem.Attempts, execErr.Error()); failErr != nil {
			if errors.Is(failErr, repository.ErrStateConflict) {
				logger.Warn("task lease lost before failure could be persisted", "error", failErr)
			}
			return errors.Join(execErr, failErr)
		}
		return nil
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resultPersistenceTimeout)
	defer cancel()
	if err := w.repo.Complete(persistCtx, taskItem.Id, w.workerId, taskItem.Attempts); err != nil {
		if errors.Is(err, repository.ErrStateConflict) {
			logger.Warn("task lease lost before completion could be persisted", "error", err)
		}
		return err
	}
	logger.Info("task completed")
	return nil
}

func (w *Worker) runHeartbeat(ctx context.Context, logger *slog.Logger, taskItem tasksvc.Task, cancelTask context.CancelFunc, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(w.heartbeatInterval)
	defer ticker.Stop()
	leaseDeadline := time.Now().Add(w.leaseDuration)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			renewCtx, cancelRenew := context.WithTimeout(ctx, min(w.heartbeatInterval, resultPersistenceTimeout))
			err := w.repo.RenewLease(renewCtx, taskItem.Id, w.workerId, taskItem.Attempts, w.leaseDuration)
			cancelRenew()
			if err == nil {
				leaseDeadline = time.Now().Add(w.leaseDuration)
				continue
			}
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, repository.ErrStateConflict) {
				logger.Error("task lease lost during execution; cancelling task", "error", err)
				cancelTask()
				return
			}
			logger.Warn("task lease renewal failed", "error", err, "lease_deadline", leaseDeadline)
			if !time.Now().Before(leaseDeadline) {
				logger.Error("task lease expired after consecutive renewal failures; cancelling task", "error", err)
				cancelTask()
				return
			}
		}
	}
}

func (w *Worker) executeHandler(ctx context.Context, logger *slog.Logger, taskItem tasksvc.Task) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Error("task handler panicked", "panic", recovered, "stack", string(debug.Stack()))
			err = fmt.Errorf("task handler panicked: %v", recovered)
		}
	}()
	return w.router.Handle(ctx, taskItem)
}

func (w *Worker) log() *slog.Logger {
	if w.logger == nil {
		return slog.Default()
	}
	return w.logger
}
