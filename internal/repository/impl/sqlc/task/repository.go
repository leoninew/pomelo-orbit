package taskrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	tasksqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/task"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
	"github.com/leoninew/pomelo-orbit/internal/queue/worker"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

const (
	maxClaimRetries         = 3
	maxErrorMessageBytes    = 16 * 1024
	expiredTaskErrorMessage = "task lease expired after exhausting retry attempts"
)

var (
	_ tasksvc.Repository = Repository{}
	_ worker.Repository  = Repository{}
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *tasksqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *tasksqlc.Queries {
		return tasksqlc.New(dbtx)
	})
}

func (r Repository) Enqueue(ctx context.Context, id string, taskType string, payloadJSON string, maxAttempts int, targetNodeId string) error {
	now := time.Now().UTC()
	err := r.q(ctx).EnqueueTask(ctx, tasksqlc.EnqueueTaskParams{
		Id:           id,
		TaskType:     taskType,
		PayloadJson:  payloadJSON,
		Status:       status.TaskPending,
		MaxAttempts:  int64(maxAttempts),
		TargetNodeId: strings.ToLower(strings.TrimSpace(targetNodeId)),
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return fmt.Errorf("enqueue task: %w", translateWriteError(err))
	}
	return nil
}

func (r Repository) ClaimNext(ctx context.Context, workerId string, nodeId string, lockTimeout time.Duration) (*tasksvc.Task, error) {
	normalizedNodeId := strings.ToLower(strings.TrimSpace(nodeId))
	var claimed *tasksvc.Task
	err := tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		now := time.Now().UTC()
		cutoff := now.Add(-lockTimeout)
		if _, err := q.FailExpiredTasks(txCtx, tasksqlc.FailExpiredTasksParams{
			FailedStatus:  status.TaskFailed,
			FinishedAt:    sql.NullTime{Time: now, Valid: true},
			UpdatedAt:     now,
			ErrorMessage:  sql.NullString{String: expiredTaskErrorMessage, Valid: true},
			NodeId:        normalizedNodeId,
			RunningStatus: status.TaskRunning,
			LockCutoff:    sql.NullTime{Time: cutoff, Valid: true},
		}); err != nil {
			return fmt.Errorf("fail expired tasks: %w", sqlcommon.TranslateError(err))
		}

		for range maxClaimRetries {
			attemptNow := time.Now().UTC()
			attemptCutoff := attemptNow.Add(-lockTimeout)
			task, err := q.TaskToClaim(txCtx, tasksqlc.TaskToClaimParams{
				NodeId:        normalizedNodeId,
				PendingStatus: status.TaskPending,
				RunningStatus: status.TaskRunning,
				LockCutoff:    sql.NullTime{Time: attemptCutoff, Valid: true},
			})
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("select task to claim: %w", sqlcommon.TranslateError(err))
			}
			rows, err := q.ClaimTask(txCtx, tasksqlc.ClaimTaskParams{
				RunningStatus: status.TaskRunning,
				LockedBy:      sql.NullString{String: workerId, Valid: true},
				LockedAt:      sql.NullTime{Time: attemptNow, Valid: true},
				StartedAt:     sql.NullTime{Time: attemptNow, Valid: true},
				UpdatedAt:     attemptNow,
				Id:            task.Id,
				NodeId:        normalizedNodeId,
				PendingStatus: status.TaskPending,
				LockCutoff:    sql.NullTime{Time: attemptCutoff, Valid: true},
			})
			if err != nil {
				return fmt.Errorf("claim task %s: %w", task.Id, sqlcommon.TranslateError(err))
			}
			if rows == 0 {
				continue
			}
			found, err := q.FindTaskById(txCtx, task.Id)
			if err != nil {
				return fmt.Errorf("load claimed task %s: %w", task.Id, sqlcommon.TranslateError(err))
			}
			converted := taskFromSQLC(found)
			claimed = &converted
			return nil
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (r Repository) Complete(ctx context.Context, taskId string, lockedBy string, attempts int) error {
	now := time.Now().UTC()
	rows, err := r.q(ctx).CompleteTask(ctx, tasksqlc.CompleteTaskParams{
		SucceededStatus: status.TaskSucceeded,
		FinishedAt:      sql.NullTime{Time: now, Valid: true},
		UpdatedAt:       now,
		Id:              taskId,
		RunningStatus:   status.TaskRunning,
		LockedBy:        sql.NullString{String: lockedBy, Valid: true},
		Attempts:        int64(attempts),
	})
	if err != nil {
		return fmt.Errorf("complete task %s: %w", taskId, sqlcommon.TranslateError(err))
	}
	if rows == 0 {
		return fmt.Errorf("complete task %s: %w", taskId, repository.ErrStateConflict)
	}
	return nil
}

func (r Repository) Fail(ctx context.Context, taskId string, lockedBy string, attempts int, message string) error {
	now := time.Now().UTC()
	rows, err := r.q(ctx).FailTask(ctx, tasksqlc.FailTaskParams{
		FailedStatus:  status.TaskFailed,
		PendingStatus: status.TaskPending,
		FinishedAt:    sql.NullTime{Time: now, Valid: true},
		UpdatedAt:     now,
		ErrorMessage:  sql.NullString{String: truncateUTF8(message, maxErrorMessageBytes), Valid: true},
		Id:            taskId,
		RunningStatus: status.TaskRunning,
		LockedBy:      sql.NullString{String: lockedBy, Valid: true},
		Attempts:      int64(attempts),
	})
	if err != nil {
		return fmt.Errorf("fail task %s: %w", taskId, sqlcommon.TranslateError(err))
	}
	if rows == 0 {
		return fmt.Errorf("fail task %s: %w", taskId, repository.ErrStateConflict)
	}
	return nil
}

func (r Repository) FindById(ctx context.Context, id string) (*tasksvc.Task, error) {
	task, err := r.q(ctx).FindTaskById(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find task %s: %w", id, sqlcommon.TranslateError(err))
	}
	converted := taskFromSQLC(task)
	return &converted, nil
}

func taskFromSQLC(task tasksqlc.BackgroundTask) tasksvc.Task {
	return tasksvc.Task{
		Id:           task.Id,
		TaskType:     task.TaskType,
		PayloadJSON:  task.PayloadJson,
		Status:       task.Status,
		Attempts:     int(task.Attempts),
		MaxAttempts:  int(task.MaxAttempts),
		TargetNodeId: task.TargetNodeId,
		LockedBy:     dbmodel.StringPtr(task.LockedBy),
		LockedAt:     dbmodel.TimePtr(task.LockedAt),
		StartedAt:    dbmodel.TimePtr(task.StartedAt),
		FinishedAt:   dbmodel.TimePtr(task.FinishedAt),
		ErrorMessage: dbmodel.StringPtr(task.ErrorMessage),
		CreatedAt:    utcTime(task.CreatedAt),
		UpdatedAt:    utcTime(task.UpdatedAt),
	}
}

func utcTime(value time.Time) time.Time {
	if value.IsZero() {
		return value
	}
	return value.UTC()
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}

func isUniqueOrPrimaryKeyViolation(err error) bool {
	if sqlcommon.IsUniqueViolation(err) {
		return true
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func translateWriteError(err error) error {
	if isUniqueOrPrimaryKeyViolation(err) {
		return errors.Join(repository.ErrDuplicate, err)
	}
	return sqlcommon.TranslateError(err)
}
