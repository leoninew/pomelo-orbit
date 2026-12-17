package pipelinerunsvc

import (
	"context"
	"errors"
	"unicode/utf8"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	defaultStageLogBytes = 65536
	maxStageLogBytes     = 262144
)

func (s Service) StageLog(ctx context.Context, userId, projectId, runId, stageRunId string, offset int64, maxBytes int) (pipelinerundto.StageLog, error) {
	if offset < 0 {
		return pipelinerundto.StageLog{}, apperror.New(apperror.KindValidation, "offset must be non-negative")
	}
	if maxBytes < 0 || maxBytes > maxStageLogBytes {
		return pipelinerundto.StageLog{}, apperror.New(apperror.KindValidation, "max_bytes must be between 0 and 262144")
	}
	if maxBytes == 0 {
		maxBytes = defaultStageLogBytes
	}
	log, err := s.openStageLog(ctx, userId, projectId, runId, stageRunId)
	if err != nil {
		return pipelinerundto.StageLog{}, err
	}
	defer func() { _ = log.reader.Close() }()
	data, _, err := log.reader.Read(ctx, offset, maxBytes+1)
	if err != nil {
		return pipelinerundto.StageLog{}, apperror.Wrap(apperror.KindUnavailable, "Failed to read pipeline logs", err)
	}
	complete := status.WorkStatusIsComplete(log.stage.Status)
	page := data[:min(len(data), maxBytes)]
	if len(page) < len(data) || !complete {
		page = trimIncompleteRune(page)
	}
	return pipelinerundto.StageLog{
		Logs: string(page), Offset: offset + int64(len(page)), Truncated: len(page) < len(data),
		Status: log.stage.Status, IsComplete: complete,
	}, nil
}

func trimIncompleteRune(page []byte) []byte {
	for start := len(page) - 1; start >= 0 && len(page)-start < utf8.UTFMax; start-- {
		if utf8.RuneStart(page[start]) {
			if !utf8.FullRune(page[start:]) {
				return page[:start]
			}
			break
		}
	}
	return page
}

type stageLogSource struct {
	stage       model.PipelineStageRun
	environment model.Environment
	target      environmentport.Target
	reader      logport.Reader
}

func (s Service) openStageLog(ctx context.Context, userId, projectId, runId, stageRunId string) (stageLogSource, error) {
	run, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return stageLogSource{}, err
	}
	stage, err := s.stageForLog(ctx, projectId, run.Id, stageRunId)
	if err != nil {
		return stageLogSource{}, err
	}
	runtime, err := s.runtimeForRun(ctx, projectId, run)
	if err != nil {
		return stageLogSource{}, err
	}
	if runtime.reader == nil {
		return stageLogSource{}, apperror.New(apperror.KindUnavailable, "Pipeline log reader is not configured")
	}
	reader, err := runtime.reader.OpenReader(ctx, runtime.workspace.StageLogPath(run.Id, stage.Id))
	if err != nil {
		return stageLogSource{}, apperror.Wrap(apperror.KindUnavailable, "Failed to open pipeline logs", err)
	}
	return stageLogSource{stage: stage, environment: runtime.environment, target: runtime.target, reader: reader}, nil
}

func (s Service) stageForLog(ctx context.Context, projectId, runId, stageRunId string) (model.PipelineStageRun, error) {
	stage, err := s.pipelineRuns.PipelineStageRun(ctx, projectId, stageRunId)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return model.PipelineStageRun{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage", err)
	}
	if err != nil || stage.PipelineRunId != runId {
		return model.PipelineStageRun{}, apperror.New(apperror.KindNotFound, "Pipeline stage not found")
	}
	return stage, nil
}
