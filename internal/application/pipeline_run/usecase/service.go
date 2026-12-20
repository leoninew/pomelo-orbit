package pipelinerunsvc

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	registries        repository.ArtifactRegistryReader
	registryArtifacts repository.RegistryArtifactStore
	projects          repository.ProjectReader
	repositories      repository.RepositoryStore
	pipelines         repository.PipelineStore
	pipelineRuns      repository.PipelineRunStore
	applications      repository.ApplicationStore
	targetResolver    environmentport.TargetResolver
	transactionRunner pipelinerunport.TransactionRunner
	dispatcher        pipelinerunport.PipelineRunDispatcher
	workspace         pipelinerunport.Workspace
	logStore          pipelinerunport.LogReader
	logger            *slog.Logger
	remoteRuntime     pipelinerunport.RemoteRuntimeFactory
}

func New(registries repository.ArtifactRegistryReader, registryArtifacts repository.RegistryArtifactStore, project repository.ProjectReader, repos repository.RepositoryStore, pipeline repository.PipelineStore, pipelineRun repository.PipelineRunStore, application repository.ApplicationStore, _ repository.EnvironmentStore, targetResolver environmentport.TargetResolver, transactionRunner pipelinerunport.TransactionRunner, dispatcher pipelinerunport.PipelineRunDispatcher, workspace pipelinerunport.Workspace, logger *slog.Logger, logStore pipelinerunport.LogReader) Service {
	return Service{
		registries:        registries,
		registryArtifacts: registryArtifacts,
		projects:          project,
		repositories:      repos,
		pipelines:         pipeline,
		pipelineRuns:      pipelineRun,
		applications:      application,
		targetResolver:    targetResolver,
		transactionRunner: transactionRunner,
		dispatcher:        dispatcher,
		workspace:         workspace,
		logger:            logger,
		logStore:          logStore,
	}
}

func (s Service) WithRemoteRuntime(runtime pipelinerunport.RemoteRuntimeFactory) Service {
	s.remoteRuntime = runtime
	return s
}

// EnsureNoCDConfigurationReferences prevents replacing deployment
// configuration that remains referenced by Pipeline Run bindings.
func (s Service) EnsureNoCDConfigurationReferences(ctx context.Context, userId, projectId string) error {
	if projectId == "" {
		return apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return err
	}
	referenced, err := s.pipelineRuns.HasCDConfigurationReferences(ctx, projectId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check Pipeline Run CD configuration references", err)
	}
	if referenced {
		return apperror.New(apperror.KindConflict, "Project Pipeline Run history still references the current CD configuration")
	}
	return nil
}

func (s Service) DeletePipelineRun(ctx context.Context, userId string, projectId string, runId string) error {
	run, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return err
	}
	if !status.WorkStatusIsComplete(run.Status) {
		return apperror.New(apperror.KindValidation, "Cannot delete pipeline run with status "+run.Status)
	}
	files, err := s.runtimeForRun(ctx, projectId, run)
	if err != nil {
		if _, ok := apperror.As(err); ok {
			return err
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to resolve pipeline workspace", err)
	}
	if files.target.IsSSH() {
		if err := files.workspace.RemoveRunFiles(run.Id); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return apperror.Wrap(apperror.KindInternal, "Failed to delete remote pipeline run files", err)
		}
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		return s.pipelineRuns.DeletePipelineRun(txCtx, projectId, run.Id)
	}); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindConflict, "Pipeline run is still referenced")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline run", err)
	}
	if !files.target.IsSSH() {
		if err := files.workspace.RemoveRunFiles(run.Id); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				s.warnPipelineRunFileCleanupSkipped(run.Id, "pipeline run file or directory does not exist")
			} else {
				return apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline run files", err)
			}
		}
	}
	return nil
}

func (s Service) CancelPipelineRun(ctx context.Context, userId string, projectId string, runId string) (pipelinerundto.PipelineRunDetail, error) {
	run, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	if run.Status != status.WorkStatusWaitingToRun && run.Status != status.WorkStatusRunning {
		return pipelinerundto.PipelineRunDetail{}, apperror.New(apperror.KindValidation, "Cannot cancel run with status "+run.Status)
	}
	var canceled bool
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		var err error
		canceled, err = s.pipelineRuns.CancelPipelineRun(txCtx, projectId, run.Id)
		return err
	}); err != nil {
		return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to cancel pipeline run", err)
	}
	if !canceled {
		current, readErr := s.pipelineRuns.PipelineRun(ctx, projectId, run.Id)
		if errors.Is(readErr, repository.ErrNotFound) {
			return pipelinerundto.PipelineRunDetail{}, apperror.New(apperror.KindNotFound, "Pipeline run "+runId+" not found")
		}
		if readErr != nil {
			return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline run", readErr)
		}
		return pipelinerundto.PipelineRunDetail{}, apperror.New(apperror.KindValidation, "Cannot cancel run with status "+current.Status)
	}
	updated, err := s.pipelineRuns.PipelineRun(ctx, projectId, run.Id)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline run", err)
	}
	return s.pipelineRunDetail(ctx, projectId, updated, true)
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transactionRunner != nil {
		return s.transactionRunner.RunInTransaction(ctx, fn)
	}
	return fn(ctx)
}

func (s Service) warnPipelineRunFileCleanupSkipped(runId string, reason string) {
	if s.logger != nil {
		s.logger.Warn("skipped pipeline run file cleanup", "run_id", runId, "reason", reason)
	}
}
