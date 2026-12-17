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

const resultPersistenceTimeout = 5 * time.Second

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
	Complete(ctx context.Context, taskId string, lockedBy string, attempts int) error
	Fail(ctx context.Context, taskId string, lockedBy string, attempts int, message string) error
}

type Worker struct {
	repo          Repository
	router        Handler
	logger        *slog.Logger
	workerId      string
	nodeId        string
	pollInterval  time.Duration
	leaseDuration time.Duration
	concurrency   int
}

type Config struct {
	WorkerId      string
	NodeId        string
	PollInterval  time.Duration
	LeaseDuration time.Duration
	Concurrency   int
}

// New constructs a worker.
//
// ClaimNext owns the short claim transaction. The worker passes its lifecycle
// context to handlers without opening a transaction; applications own their
// short atomic write phases. Complete/Fail persist the delivery result afterward.
func New(repo Repository, router Handler, logger *slog.Logger, cfg Config) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		repo:          repo,
		router:        router,
		logger:        logger,
		workerId:      cfg.WorkerId,
		nodeId:        cfg.NodeId,
		pollInterval:  cfg.PollInterval,
		leaseDuration: cfg.LeaseDuration,
		concurrency:   cfg.Concurrency,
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
	if w.concurrency < 1 {
		return errors.New("worker concurrency must be at least 1")
	}

	logger := w.log()
	logger.Info("background worker started", "worker_id", w.workerId, "node_id", w.nodeId, "concurrency", w.concurrency)
	var wg sync.WaitGroup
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
	if err := w.executeHandler(ctx, logger, *taskItem); err != nil {
		logger.Error("task failed", "error", err)
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resultPersistenceTimeout)
		defer cancel()
		if failErr := w.repo.Fail(persistCtx, taskItem.Id, w.workerId, taskItem.Attempts, err.Error()); failErr != nil {
			if errors.Is(failErr, repository.ErrStateConflict) {
				logger.Warn("task lease lost before failure could be persisted", "error", failErr)
			}
			return errors.Join(err, failErr)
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
