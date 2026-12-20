package pipelinerunsvc

import (
	"context"
	"errors"
	"time"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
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
	if projectId == "" {
		return pipelinerundto.PipelineRunWaitResult{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return pipelinerundto.PipelineRunWaitResult{}, err
	}
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	ticker := time.NewTicker(pipelineRunWaitPollInterval)
	defer ticker.Stop()
	for {
		run, err := s.pipelineRuns.PipelineRun(ctx, projectId, runId)
		if ctx.Err() != nil {
			return pipelinerundto.PipelineRunWaitResult{}, ctx.Err()
		}
		if errors.Is(err, repository.ErrNotFound) {
			return pipelinerundto.PipelineRunWaitResult{}, apperror.New(apperror.KindNotFound, "Pipeline run "+runId+" not found")
		}
		if err != nil {
			return pipelinerundto.PipelineRunWaitResult{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline run", err)
		}
		if status.WorkStatusIsComplete(run.Status) {
			detail, detailErr := s.pipelineRunDetail(ctx, projectId, run, true)
			if detailErr != nil {
				return pipelinerundto.PipelineRunWaitResult{}, detailErr
			}
			return pipelinerundto.PipelineRunWaitResult{Run: detail}, nil
		}
		select {
		case <-ctx.Done():
			return pipelinerundto.PipelineRunWaitResult{}, ctx.Err()
		case <-deadline.C:
			detail, detailErr := s.pipelineRunDetail(ctx, projectId, run, true)
			if detailErr != nil {
				return pipelinerundto.PipelineRunWaitResult{}, detailErr
			}
			return pipelinerundto.PipelineRunWaitResult{Run: detail, TimedOut: true}, nil
		case <-ticker.C:
		}
	}
}
