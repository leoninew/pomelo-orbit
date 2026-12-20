package tasksvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type taskRepositoryStub struct {
	task       Task
	enqueueErr error
	findErr    error
	findCalls  int
	lastFindId string
}

func (s *taskRepositoryStub) Enqueue(_ context.Context, id string, taskType string, payloadJSON string, maxAttempts int, targetNodeId string, entityType string, entityId string) error {
	if s.enqueueErr != nil {
		return s.enqueueErr
	}
	s.task = Task{Id: id, TaskType: taskType, PayloadJSON: payloadJSON, MaxAttempts: maxAttempts, TargetNodeId: targetNodeId, EntityType: entityType, EntityId: entityId}
	return nil
}

func (s *taskRepositoryStub) FindById(_ context.Context, id string) (*Task, error) {
	s.findCalls++
	s.lastFindId = id
	if s.findErr != nil {
		return nil, s.findErr
	}
	copied := s.task
	return &copied, nil
}

func TestCreateGeneratesULIDAndAppliesNodeIdWithoutReadback(t *testing.T) {
	repo := &taskRepositoryStub{}
	service := New(repo, 2, "Node-A")

	task, err := service.Create(context.Background(), CreateInput{TaskType: "test", EntityType: " deployment ", EntityId: " dep-1 "})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if _, err := ulid.ParseStrict(task.Id); err != nil {
		t.Fatalf("expected ULID task Id, got %q: %v", task.Id, err)
	}
	if task.Status != status.TaskPending || task.Attempts != 0 {
		t.Fatalf("unexpected initial status/attempts: %+v", task)
	}
	if task.MaxAttempts != 2 {
		t.Fatalf("max attempts = %d, want 2", task.MaxAttempts)
	}
	if task.TargetNodeId != "node-a" {
		t.Fatalf("target_node_id = %q, want %q", task.TargetNodeId, "node-a")
	}
	if task.EntityType != "deployment" || task.EntityId != "dep-1" || task.AvailableAt == nil {
		t.Fatalf("unexpected entity/available_at fields: %+v", task)
	}
	if task.CreatedAt.IsZero() || task.UpdatedAt.IsZero() {
		t.Fatalf("expected UTC timestamps, got created=%v updated=%v", task.CreatedAt, task.UpdatedAt)
	}
	if repo.findCalls != 0 {
		t.Fatalf("expected zero post-enqueue FindById calls, got %d", repo.findCalls)
	}
}

func TestCreateValidationAndDuplicateConflict(t *testing.T) {
	t.Run("rejects empty task type", func(t *testing.T) {
		service := New(&taskRepositoryStub{}, 1, "node-a")
		if _, err := service.Create(context.Background(), CreateInput{TaskType: "   "}); !errors.Is(err, ErrTaskTypeRequired) {
			t.Fatalf("err = %v, want ErrTaskTypeRequired", err)
		}
	})

	t.Run("rejects invalid JSON payload", func(t *testing.T) {
		service := New(&taskRepositoryStub{}, 1, "node-a")
		if _, err := service.Create(context.Background(), CreateInput{TaskType: "test", PayloadJSON: "{invalid"}); !errors.Is(err, ErrInvalidPayload) {
			t.Fatalf("err = %v, want ErrInvalidPayload", err)
		}
	})

	t.Run("rejects non-positive default max_attempts", func(t *testing.T) {
		service := New(&taskRepositoryStub{}, 0, "node-a")
		if _, err := service.Create(context.Background(), CreateInput{TaskType: "test"}); !errors.Is(err, ErrInvalidMaxAttempts) {
			t.Fatalf("err = %v, want ErrInvalidMaxAttempts", err)
		}
	})

	t.Run("rejects task id longer than 26 characters", func(t *testing.T) {
		service := New(&taskRepositoryStub{}, 1, "node-a")
		_, err := service.Create(context.Background(), CreateInput{Id: strings.Repeat("a", 27), TaskType: "test"})
		if !errors.Is(err, ErrInvalidTaskId) || !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("err = %v, want ErrInvalidTaskId (KindValidation)", err)
		}
	})

	t.Run("maps repository ErrDuplicate to KindConflict", func(t *testing.T) {
		repo := &taskRepositoryStub{enqueueErr: repository.ErrDuplicate}
		service := New(repo, 1, "node-a")
		_, err := service.Create(context.Background(), CreateInput{Id: "task-1", TaskType: "test"})
		if !errors.Is(err, ErrTaskAlreadyExists) || !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("err = %v, want ErrTaskAlreadyExists (KindConflict)", err)
		}
	})
}

func TestFindByIdValidationAndNotFound(t *testing.T) {
	t.Run("rejects empty id", func(t *testing.T) {
		service := New(&taskRepositoryStub{}, 1, "node-a")
		_, err := service.FindById(context.Background(), "   ")
		if !errors.Is(err, ErrTaskIdRequired) || !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("err = %v, want ErrTaskIdRequired (KindValidation)", err)
		}
	})

	t.Run("maps repository ErrNotFound to KindNotFound", func(t *testing.T) {
		repo := &taskRepositoryStub{findErr: repository.ErrNotFound}
		service := New(repo, 1, "node-a")
		_, err := service.FindById(context.Background(), " task-missing ")
		if !errors.Is(err, ErrTaskNotFound) || !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("err = %v, want ErrTaskNotFound (KindNotFound)", err)
		}
		if repo.lastFindId != "task-missing" {
			t.Fatalf("lastFindId = %q, want %q", repo.lastFindId, "task-missing")
		}
	})
}
