package pipelinerunhandler

import (
	"context"
	"strings"
	"testing"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
)

func TestHandleRejectsInvalidPayload(t *testing.T) {
	handler := NewHandler(&fakeExecutor{})
	err := handler.Handle(context.Background(), tasksvc.Task{PayloadJSON: `{invalid`})
	if err == nil || !strings.Contains(err.Error(), "parse pipeline_run task payload") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

func TestHandleRequiresPipelineRunId(t *testing.T) {
	for _, payload := range []string{
		`{}`,
		`{"pipeline_run_id":"   ","project_id":"project-1"}`,
		`{"pipeline_run_id":"run-1","project_id":"\t"}`,
	} {
		handler := NewHandler(&fakeExecutor{})
		err := handler.Handle(context.Background(), tasksvc.Task{PayloadJSON: payload})
		if err == nil || !strings.Contains(err.Error(), "pipeline_run_id and project_id are required") {
			t.Fatalf("payload=%s expected required field error, got %v", payload, err)
		}
	}
}

func TestHandleTrimsIds(t *testing.T) {
	executor := &fakeExecutor{}
	handler := NewHandler(executor)
	if err := handler.Handle(context.Background(), tasksvc.Task{Attempts: 1, PayloadJSON: `{"pipeline_run_id":" run-1 ","project_id":" project-1 "}`}); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if executor.input.PipelineRunId != "run-1" || executor.input.ProjectId != "project-1" {
		t.Fatalf("expected trimmed ids, got %+v", executor.input)
	}
}

func TestHandleExecutesPipelineRun(t *testing.T) {
	executor := &fakeExecutor{}
	handler := NewHandler(executor)

	err := handler.Handle(context.Background(), tasksvc.Task{Attempts: 2, PayloadJSON: `{"pipeline_run_id":"run-1","project_id":"project-1"}`})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if executor.input.PipelineRunId != "run-1" {
		t.Fatalf("unexpected pipeline run id: %s", executor.input.PipelineRunId)
	}
	if executor.input.Attempt != 2 {
		t.Fatalf("unexpected execution attempt: %d", executor.input.Attempt)
	}
	if executor.input.ProjectId != "project-1" {
		t.Fatalf("unexpected project id: %s", executor.input.ProjectId)
	}
}

type fakeExecutor struct {
	input pipelinerundto.ExecutePipelineRunInput
}

func (e *fakeExecutor) ExecutePipelineRun(ctx context.Context, input pipelinerundto.ExecutePipelineRunInput) error {
	e.input = input
	return nil
}
