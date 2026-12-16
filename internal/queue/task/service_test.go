package tasksvc

import (
	"context"
	"testing"

	"github.com/oklog/ulid/v2"
)

type taskRepositoryStub struct {
	task Task
}

func (s *taskRepositoryStub) Enqueue(_ context.Context, id string, taskType string, payloadJSON string, maxAttempts int, targetNodeId string) error {
	s.task = Task{Id: id, TaskType: taskType, PayloadJSON: payloadJSON, MaxAttempts: maxAttempts, TargetNodeId: targetNodeId}
	return nil
}

func (s *taskRepositoryStub) FindById(_ context.Context, _ string) (*Task, error) {
	return &s.task, nil
}

func TestCreateGeneratesULIDAndAppliesNodeId(t *testing.T) {
	repo := &taskRepositoryStub{}
	service := New(repo, 2, "Node-A")

	task, err := service.Create(context.Background(), CreateInput{TaskType: "test"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if _, err := ulid.ParseStrict(task.Id); err != nil {
		t.Fatalf("expected ULID task Id, got %q: %v", task.Id, err)
	}
	if task.MaxAttempts != 2 {
		t.Fatalf("max attempts = %d, want 2", task.MaxAttempts)
	}
	if task.TargetNodeId != "node-a" {
		t.Fatalf("target_node_id = %q, want %q", task.TargetNodeId, "node-a")
	}
}
