package taskrepo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{"pipeline_run_id":"run-1"}`, 1, "node-a"); err != nil {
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

	if err := repo.Complete(ctx, claimed.Id, "worker-1", claimed.Attempts); err != nil {
		t.Fatal(err)
	}

	completed, err := repo.FindById(ctx, claimed.Id)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != status.TaskSucceeded || completed.LockedBy != nil || completed.LockedAt != nil || completed.FinishedAt == nil {
		t.Fatalf("unexpected completed task: %+v", completed)
	}
}

func TestRepositoryFailTerminatesTask(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 1, "node-a"); err != nil {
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
	if failed.Status != status.TaskFailed || failed.LockedBy != nil || failed.FinishedAt == nil {
		t.Fatalf("expected failed task, got %+v", failed)
	}
}

func TestRepositoryFailRequeuesUntilFrozenAttemptBudgetIsExhausted(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 2, "node-a"); err != nil {
		t.Fatal(err)
	}

	firstAttempt, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if firstAttempt == nil || firstAttempt.Attempts != 1 || firstAttempt.MaxAttempts != 2 {
		t.Fatalf("unexpected first claim: %+v", firstAttempt)
	}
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
	if failed.Status != status.TaskFailed || failed.Attempts != 2 || failed.MaxAttempts != 2 || failed.FinishedAt == nil {
		t.Fatalf("unexpected terminal task: %+v", failed)
	}
}

func TestRepositoryClaimRespectsTargetNodeId(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-a", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-any", status.TaskTypeDeploymentDeploy, `{}`, 1, ""); err != nil {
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
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypePipelineRunExecute, `{}`, 1, "node-a"); err != nil {
		t.Fatal(err)
	}

	// Attempt 1 claimed by worker-1.
	first, err := repo.ClaimNext(ctx, "worker-1", "node-a", time.Minute)
	if err != nil || first == nil || first.Attempts != 1 {
		t.Fatalf("first claim = %+v, err = %v", first, err)
	}

	// Active lease must NOT be stolen by worker-2.
	if stolen, err := repo.ClaimNext(ctx, "worker-2", "node-a", time.Minute); err != nil || stolen != nil {
		t.Fatalf("active lease was stolen: %+v, err = %v", stolen, err)
	}

	// Expire the lease: attempts == max_attempts (1 <= 1), so 1 crash-recovery redelivery is allowed (attempts -> 2).
	expiredAt := time.Now().UTC().Add(-2 * time.Minute)
	if _, err := database.Exec(`UPDATE background_task SET locked_at = ? WHERE id = ?`, expiredAt, "task-1"); err != nil {
		t.Fatal(err)
	}

	recovered, err := repo.ClaimNext(ctx, "worker-2", "node-a", time.Minute)
	if err != nil || recovered == nil {
		t.Fatalf("expected expired task recovery claim, got %+v, err=%v", recovered, err)
	}
	if recovered.Attempts != 2 || recovered.LockedBy == nil || *recovered.LockedBy != "worker-2" {
		t.Fatalf("unexpected recovered claim: %+v", recovered)
	}

	// Stale worker-1 must NOT be able to Complete or Fail worker-2's active lease.
	if err := repo.Complete(ctx, "task-1", "worker-1", 1); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("stale complete err = %v, want ErrStateConflict", err)
	}
	if err := repo.Fail(ctx, "task-1", "worker-1", 1, "late failure"); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("stale fail err = %v, want ErrStateConflict", err)
	}
	if err := repo.Complete(ctx, "task-1", "worker-2", 1); !errors.Is(err, repository.ErrStateConflict) {
		t.Fatalf("wrong attempt complete err = %v, want ErrStateConflict", err)
	}

	// Expire the recovery lease as well: attempts (2) > max_attempts (1) -> must be reaped to failed, NOT claimed again.
	if _, err := database.Exec(`UPDATE background_task SET locked_at = ? WHERE id = ?`, expiredAt, "task-1"); err != nil {
		t.Fatal(err)
	}

	third, err := repo.ClaimNext(ctx, "worker-3", "node-a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if third != nil {
		t.Fatalf("expired poison-pill task must not be reclaimed, got %+v", third)
	}

	reaped, err := repo.FindById(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if reaped.Status != status.TaskFailed || reaped.LockedBy != nil || reaped.LockedAt != nil || reaped.FinishedAt == nil {
		t.Fatalf("expected reaped failed task, got %+v", reaped)
	}
	if reaped.ErrorMessage == nil || !strings.Contains(*reaped.ErrorMessage, "expired") {
		t.Fatalf("expected expiration error message, got %v", reaped.ErrorMessage)
	}
}

func TestRepositoryEnqueueDuplicateAndFindByIdNotFound(t *testing.T) {
	database := openTestDb(t)
	defer func() { _ = database.Close() }()

	repo := NewRepository(database)
	ctx := context.Background()
	if err := repo.Enqueue(ctx, "task-dup", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-dup", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); !errors.Is(err, repository.ErrDuplicate) {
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
	if err := repo.Enqueue(ctx, "task-big", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); err != nil {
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
	if err := repo.Enqueue(ctx, "task-2", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Enqueue(ctx, "task-1", status.TaskTypeDeploymentDeploy, `{}`, 1, "node-a"); err != nil {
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
