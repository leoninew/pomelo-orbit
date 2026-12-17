package pipelinerunhandler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/queue/dispatch"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
)

type PipelineExecutor interface {
	ExecutePipelineRun(ctx context.Context, input pipelinerundto.ExecutePipelineRunInput) error
}

type Handler struct {
	executor PipelineExecutor
}

func NewHandler(executor PipelineExecutor) Handler {
	return Handler{executor: executor}
}

func (h Handler) Handle(ctx context.Context, item tasksvc.Task) error {
	var payload dispatch.PipelineRunExecutePayload
	if err := json.Unmarshal([]byte(item.PayloadJSON), &payload); err != nil {
		return fmt.Errorf("parse pipeline_run task payload: %w", err)
	}
	pipelineRunId := strings.TrimSpace(payload.PipelineRunId)
	projectId := strings.TrimSpace(payload.ProjectId)
	if pipelineRunId == "" || projectId == "" {
		return fmt.Errorf("pipeline_run_id and project_id are required")
	}
	return h.executor.ExecutePipelineRun(ctx, pipelinerundto.ExecutePipelineRunInput{
		Attempt:       item.Attempts,
		PipelineRunId: pipelineRunId,
		ProjectId:     projectId,
	})
}
