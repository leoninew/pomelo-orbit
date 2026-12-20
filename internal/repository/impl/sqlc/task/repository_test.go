package taskrepo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	_ "modernc.org/sqlite"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func openTestDb(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUp(database, "sqlite"); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestRepositoryClaimComplete(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{"pipeline_run_id":"run-1"}`, 1, "node-a", "pipeline_run", "run-1"); err != nil {
		t.Fatal(err)
	}

	claimed, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil {
		t.Fatal("expected task to be claimed")
		return
	}
	if claimed.Id != "task-1" || claimed.Attempts != 1 || claimed.LockedBy == nil || *claimed.LockedBy != "worker-1" {
		t.Fatalf("unexpected claimed task: %+v", claimed)
	}
	if claimed.EntityType != "pipeline_run" || claimed.EntityId != "run-1" {
		t.Fatalf("unexpected entity metadata: %+v", claimed)
	}
	if claimed.HeartbeatAt == nil || claimed.LeaseExpiresAt == nil || claimed.AvailableAt != nil {
		t.Fatalf("unexpected lease fields on claim: heartbeat=%v lease_expires=%v available=%v", claimed.HeartbeatAt, claimed.LeaseExpiresAt, claimed.AvailableAt)
	}

	if err := repo.Complete(ctx, claimed.Id, "worker-1", claimed.Attempts); err != nil {
		t.Fatal(err)
	}

	completed, err := repo.FindById(ctx, claimed.Id)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != status.TaskSucceeded || completed.LockedBy != nil || completed.LockedAt != nil || completed.HeartbeatAt != nil || completed.LeaseExpiresAt != nil || completed.FinishedAt == nil {
		t.Fatalf("unexpected completed task: %+v", completed)
	}
}

func TestRepositoryFailTerminatesTask(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}

	claimed, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Fail(ctx, claimed.Id, "worker-1", claimed.Attempts, "first failure"); err != nil {
		t.Fatal(err)
	}
	failed, err := repo.FindById(ctx, claimed.Id)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != status.TaskFailed || failed.LockedBy != nil || failed.HeartbeatAt != nil || failed.LeaseExpiresAt != nil || failed.AvailableAt != nil || failed.FinishedAt == nil {
		t.Fatalf("expected failed task, got %+v", failed)
	}
}

func TestRepositoryFailRequeuesWithBackoffUntilFrozenAttemptBudgetIsExhausted(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 2, "node-a", "pipeline_run", "run-1"); err != nil {
		t.Fatal(err)
	}

	firstAttempt, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if firstAttempt == nil || firstAttempt.Attempts != 1 || firstAttempt.MaxAttempts != 2 {
		t.Fatalf("unexpected first claim: %+v", firstAttempt)
	}
	beforeFail := time.Now().UTC()
	if err := repo.Fail(ctx, firstAttempt.Id, "worker-1", firstAttempt.Attempts, "first failure"); err != nil {
		t.Fatal(err)
	}

	requeued, err := repo.FindById(ctx, firstAttempt.Id)
	if err != nil {
		t.Fatal(err)
	}
	if requeued.Status != status.TaskPending || requeued.Attempts != 1 || requeued.MaxAttempts != 2 || requeued.FinishedAt != nil {
		t.Fatalf("unexpected requeued task: %+v", requeued)
	}
	if requeued.AvailableAt == nil || requeued.AvailableAt.Before(beforeFail.Add(4*time.Second)) {
		t.Fatalf("expected exponential backoff available_at >= ~5s, got %v (beforeFail=%v)", requeued.AvailableAt, beforeFail)
	}

	// Backoff gate must prevent immediate reclaim.
	if premature, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute); err != nil || premature != nil {
		t.Fatalf("task claimed before available_at backoff elapsed: %+v, err=%v", premature, err)
	}

	// Once available_at has passed, the task becomes claimable again.
	if _, err := database.Exec(`UPDATE background_task SET available_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Second), "task-1"); err != nil {
		t.Fatal(err)
	}

	secondAttempt, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if secondAttempt == nil || secondAttempt.Attempts != 2 {
		t.Fatalf("unexpected second claim: %+v", secondAttempt)
	}
	if err := repo.Fail(ctx, secondAttempt.Id, "worker-1", secondAttempt.Attempts, "second failure"); err != nil {
		t.Fatal(err)
	}

	failed, err := repo.FindById(ctx, secondAttempt.Id)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != status.TaskFailed || failed.Attempts != 2 || failed.MaxAttempts != 2 || failed.AvailableAt != nil || failed.FinishedAt == nil {
		t.Fatalf("unexpected terminal task: %+v", failed)
	}
}

func TestRepositoryClaimRespectsTargetNodeId(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-a", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "deployment", "dep-a"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-any", status.TaskTypeDeploymentDeploy, `{}`, 1, "", "", ""); err != nil {
		t.Fatal(err)
	}

	// Node B must skip task-a and only claim task-any.
	claimedB, err := repo.ClaimNext(ctx, "worker-b", "node-b", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if claimedB == nil || claimedB.Id != "task-any" {
		t.Fatalf("node-b claimed %+v, want task-any", claimedB)
	}
	if nextB, err := repo.ClaimNext(ctx, "worker-b", "node-b", time.Minute); err != nil || nextB != nil {
		t.Fatalf("node-b must not claim node-a task: %+v, err=%v", nextB, err)
	}

	// Node A claims task-a.
	claimedA, err := repo.ClaimNext(ctx, "worker-a", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if claimedA == nil || claimedA.Id != "task-a" || claimedA.TargetNodeId != "node-a" {
		t.Fatalf("node-a claimed %+v, want task-a", claimedA)
	}
}

func TestRepositoryExpiredLeaseReclaimBoundedAndPoisonPillReaped(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}

	// Attempt 1 claimed by worker-1.
	first, err := repo.ClaimNext(ctx, "worker-1", "node-a", 30*time.Second)
	if err != nil || first == nil || first.Attempts != 1 {
		t.Fatalf("first claim = %+v, err = %v", first, err)
	}

	// Active lease must NOT be stolen by worker-2.
	if stolen, err := repo.ClaimNext(ctx, "worker-2", "node-a", 30*time.Second); err != nil || stolen != nil {
		t.Fatalf("active lease was stolen: %+v, err = %v", stolen, err)
	}

	// Heartbeat renewal extends lease_expires_at and rejects stale owners.
	if err := repo.RenewLease(ctx, "task-1", "worker-2", 1, time.Minute); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("wrong owner renew err = %v, want ErrStateConflict", err)
	}
	if err := repo.RenewLease(ctx, "task-1", "worker-1", 1, 2*time.Minute); err != nil {
		t.Fatalf("RenewLease failed: %v", err)
	}
	renewed, err := repo.FindById(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if renewed.LeaseExpiresAt == nil || !renewed.LeaseExpiresAt.After(*first.LeaseExpiresAt) {
		t.Fatalf("expected renewed lease_expires_at > %v, got %v", first.LeaseExpiresAt, renewed.LeaseExpiresAt)
	}

	// Expire the lease: attempts == max_attempts (1 <= 1), so 1 crash-recovery redelivery is allowed (attempts -> 2).
	expiredAt := time.Now().UTC().Add(-2 * time.Minute)
	if _, err := database.Exec(`UPDATE background_task SET lease_expires_at = ? WHERE id = ?`, expiredAt, "task-1"); err != nil {
		t.Fatal(err)
	}

	recovered, err := repo.ClaimNext(ctx, "worker-2", "node-a", 30*time.Second)
	if err != nil || recovered == nil {
		t.Fatalf("expected expired task recovery claim, got %+v, err=%v", recovered, err)
	}
	if recovered.Attempts != 2 || recovered.LockedBy == nil || *recovered.LockedBy != "worker-2" {
		t.Fatalf("unexpected recovered claim: %+v", recovered)
	}

	// Stale worker-1 must NOT be able to RenewLease, Complete, or Fail worker-2's active lease.
	if err := repo.RenewLease(ctx, "task-1", "worker-1", 1, time.Minute); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("stale renew err = %v, want ErrStateConflict", err)
	}
	if err := repo.Complete(ctx, "task-1", "worker-1", 1); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("stale complete err = %v, want ErrStateConflict", err)
	}
	if err := repo.Fail(ctx, "task-1", "worker-1", 1, "late failure"); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("stale fail err = %v, want ErrStateConflict", err)
	}
	if err := repo.Complete(ctx, "task-1", "worker-2", 1); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("wrong attempt complete err = %v, want ErrStateConflict", err)
	}

	// Expire the recovery lease as well: attempts (2) > max_attempts (1).
	// ClaimNext is pure claim (must not claim it), and ReapExpired reaps it to failed.
	if _, err := database.Exec(`UPDATE background_task SET lease_expires_at = ? WHERE id = ?`, expiredAt, "task-1"); err != nil {
		t.Fatal(err)
	}

	third, err := repo.ClaimNext(ctx, "worker-3", "node-a", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if third != nil {
		t.Fatalf("expired poison-pill task must not be reclaimed, got %+v", third)
	}
	stillRunning, err := repo.FindById(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if stillRunning.Status != status.TaskRunning {
		t.Fatalf("ClaimNext must not reap expired poison pills inline; got status %q", stillRunning.Status)
	}

	count, err := repo.ReapExpired(ctx, "node-a")
	if err != nil || count != 1 {
		t.Fatalf("ReapExpired = (%d, %v), want (1, nil)", count, err)
	}

	reaped, err := repo.FindById(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if reaped.Status != status.TaskFailed || reaped.LockedBy != nil || reaped.LockedAt != nil || reaped.HeartbeatAt != nil || reaped.LeaseExpiresAt != nil || reaped.FinishedAt == nil {
		t.Fatalf("expected reaped failed task, got %+v", reaped)
	}
	if reaped.ErrorMessage == nil || !strings.Contains(*reaped.ErrorMessage, "expired") {
		t.Fatalf("expected expiration error message, got %v", reaped.ErrorMessage)
	}
}

func TestRepositoryPruneCompletedDeletesOnlyOldTerminalTasks(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	for _, id := range []string{"task-old-ok", "task-old-fail", "task-recent-ok", "task-pending"} {
		if err := repo.Enqueue(ctx, id, status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	oldFinished := time.Now().UTC().Add(-10 * 24 * time.Hour)
	recentFinished := time.Now().UTC().Add(-2 * time.Hour)
	if _, err := database.Exec(`UPDATE background_task SET status = ?, finished_at = ? WHERE id = ?`, status.TaskSucceeded, oldFinished, "task-old-ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE background_task SET status = ?, finished_at = ? WHERE id = ?`, status.TaskFailed, oldFinished, "task-old-fail"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE background_task SET status = ?, finished_at = ? WHERE id = ?`, status.TaskSucceeded, recentFinished, "task-recent-ok"); err != nil {
		t.Fatal(err)
	}

	deleted, err := repo.PruneCompleted(ctx, 7*24*time.Hour)
	if err != nil || deleted != 2 {
		t.Fatalf("PruneCompleted = (%d, %v), want (2, nil)", deleted, err)
	}
	for _, id := range []string{"task-old-ok", "task-old-fail"} {
		if _, err := repo.FindById(ctx, id); !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("expected %s to be pruned, got err=%v", id, err)
		}
	}
	for _, id := range []string{"task-recent-ok", "task-pending"} {
		if _, err := repo.FindById(ctx, id); err != nil {
			t.Fatalf("expected %s to be retained, got err=%v", id, err)
		}
	}
}

func TestRepositoryEnqueueDuplicateAndFindByIdNotFound(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-dup", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-dup", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate enqueue err = %v, want ErrDuplicate", err)
	}
	if _, err := repo.FindById(ctx, "missing-task"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing FindById err = %v, want ErrNotFound", err)
	}
}

func TestRepositoryFailTruncatesErrorMessageSafelyOnUTF8Boundary(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-big", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}
	claimed, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil || claimed == nil {
		t.Fatalf("claim = %+v, err = %v", claimed, err)
	}

	// Each '中' is 3 bytes; 7000 repetitions = 21000 bytes > 16 KiB and 16384 is not divisible by 3.
	oversized := strings.Repeat("中", 7000)
	if err := repo.Fail(ctx, claimed.Id, "worker-1", claimed.Attempts, oversized); err != nil {
		t.Fatal(err)
	}
	failed, err := repo.FindById(ctx, claimed.Id)
	if err != nil {
		t.Fatal(err)
	}
	if failed.ErrorMessage == nil {
		t.Fatal("expected error message to be saved")
	}
	got := *failed.ErrorMessage
	if len(got) > maxErrorMessageBytes {
		t.Fatalf("stored error_message length = %d, want <= %d", len(got), maxErrorMessageBytes)
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncated error_message broke UTF-8 boundary")
	}
	if len(got) == 0 {
		t.Fatal("truncated error_message must not be empty")
	}
}

func TestRepositoryClaimNextPreservesFIFOOrder(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	t1 := time.Now().UTC().Add(-2 * time.Second)
	t2 := time.Now().UTC().Add(-1 * time.Second)
	if err := repo.Enqueue(ctx, "task-2", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE background_task SET created_at = ? WHERE id = ?`, t2, "task-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE background_task SET created_at = ? WHERE id = ?`, t1, "task-1"); err != nil {
		t.Fatal(err)
	}

	first, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil || first == nil || first.Id != "task-1" {
		t.Fatalf("first claimed = %+v, err = %v, want task-1", first, err)
	}
	second, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil || second == nil || second.Id != "task-2" {
		t.Fatalf("second claimed = %+v, err = %v, want task-2", second, err)
	}
}

func TestRepositoryClaimNextEmptyQueueDoesNotBeginTransaction(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	mock.ExpectQuery(`FROM background_task`).
		WillReturnError(sql.ErrNoRows)

	claimed, err := NewRepository(database).ClaimNext(context.Background(), "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatalf("ClaimNext err = %v", err)
	}
	if claimed != nil {
		t.Fatalf("expected nil task for empty queue, got %+v", claimed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}

func TestRepositoryClaimNextRetriesAfterCASMiss(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	now := time.Now().UTC()
	columns := []string{
		"id", "task_type", "payload_json", "status", "attempts", "max_attempts",
		"target_node_id", "locked_by", "locked_at", "heartbeat_at", "lease_expires_at",
		"available_at", "entity_type", "entity_id", "started_at", "finished_at",
		"error_message", "created_at", "updated_at",
	}

	mock.ExpectQuery(`FROM background_task`).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			"task-1", status.TaskTypeDeploymentDeploy, `{}`, status.TaskPending, int64(0), int64(1),
			"node-a", nil, nil, nil, nil, now, "", "", nil, nil, nil, now, now,
		))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE background_task`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	mock.ExpectQuery(`FROM background_task`).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			"task-2", status.TaskTypeDeploymentDeploy, `{}`, status.TaskPending, int64(0), int64(1),
			"node-a", nil, nil, nil, nil, now, "", "", nil, nil, nil, now, now,
		))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE background_task`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`FROM background_task`).
		WithArgs("task-2").
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			"task-2", status.TaskTypeDeploymentDeploy, `{}`, status.TaskRunning, int64(1), int64(1),
			"node-a", "worker-1", now, now, now.Add(time.Minute), nil, "", "", now, nil, nil, now, now,
		))
	mock.ExpectCommit()

	claimed, err := NewRepository(database).ClaimNext(context.Background(), "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatalf("ClaimNext err = %v", err)
	}
	if claimed == nil || claimed.Id != "task-2" || claimed.Attempts != 1 {
		t.Fatalf("claimed = %+v, want task-2 attempt 1", claimed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}
