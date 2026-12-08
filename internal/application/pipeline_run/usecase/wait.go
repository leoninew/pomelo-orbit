package pipelinerunsvc

import (
	"context"
	"time"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

const (
	defaultPipelineRunWaitTimeout = 300 * time.Second
	maxPipelineRunWaitTimeout     = 30 * time.Minute
	pipelineRunWaitPollInterval   = time.Second
)

func (s Service) WaitPipelineRun(ctx context.Context, userId, projectId, runId string, timeout *time.Duration) (pipelinerundto.PipelineRunWaitResult, error) {
	limit := defaultPipelineRunWaitTimeout
	if timeout != nil {
		limit = *timeout
	}
	if limit < time.Second || limit > maxPipelineRunWaitTimeout {
		return pipelinerundto.PipelineRunWaitResult{}, apperror.New(apperror.KindValidation, "timeout_seconds must be between 1 and 1800")
	}
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	ticker := time.NewTicker(pipelineRunWaitPollInterval)
	defer ticker.Stop()
	for {
		detail, err := s.PipelineRunForUser(ctx, userId, projectId, runId)
		if ctx.Err() != nil {
			return pipelinerundto.PipelineRunWaitResult{}, ctx.Err()
		}
		if err != nil {
			return pipelinerundto.PipelineRunWaitResult{}, err
		}
		if status.WorkStatusIsComplete(detail.Run.Status) {
			return pipelinerundto.PipelineRunWaitResult{Run: detail}, nil
		}
		select {
		case <-ctx.Done():
			return pipelinerundto.PipelineRunWaitResult{}, ctx.Err()
		case <-deadline.C:
			return pipelinerundto.PipelineRunWaitResult{Run: detail, TimedOut: true}, nil
		case <-ticker.C:
		}
	}
}
