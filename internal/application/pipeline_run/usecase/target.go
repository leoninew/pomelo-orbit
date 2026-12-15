package pipelinerunsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func applyRunTargetSnapshot(run *model.PipelineRun, target environmentport.Target) {
	environment := target.Environment
	access := target.Access
	run.EnvironmentId = &environment.Id
	run.EnvironmentTargetType = &access.TargetType
	run.EnvironmentTargetRevision = &environment.TargetRevision
	run.EnvironmentAccessId = &access.Id
	run.EnvironmentAccessRevision = &access.Revision
	run.SSHCredentialId = nil
	run.SSHCredentialRevision = nil
	if access.IsSSH() {
		credId := access.SSH.CredentialId
		credRev := access.SSH.CredentialRevision
		run.SSHCredentialId = &credId
		run.SSHCredentialRevision = &credRev
	}
}

// verifyRunTargetSnapshot performs full snapshot verification (environment,
// access, and SSH credential) before a queued pipeline run begins executing.
func verifyRunTargetSnapshot(run model.PipelineRun, target environmentport.Target) error {
	if run.EnvironmentId == nil || *run.EnvironmentId == "" ||
		run.EnvironmentTargetType == nil || run.EnvironmentTargetRevision == nil || *run.EnvironmentTargetRevision < 1 ||
		run.EnvironmentAccessId == nil || *run.EnvironmentAccessId == "" ||
		run.EnvironmentAccessRevision == nil || *run.EnvironmentAccessRevision < 1 {
		return apperror.New(apperror.KindConflict, "pipeline run has no environment target snapshot; retry run")
	}
	environment := target.Environment
	access := target.Access
	if *run.EnvironmentId != environment.Id ||
		*run.EnvironmentTargetRevision != environment.TargetRevision ||
		*run.EnvironmentAccessId != access.Id ||
		*run.EnvironmentTargetType != access.TargetType ||
		*run.EnvironmentAccessRevision != access.Revision ||
		(access.IsLocal() && (run.SSHCredentialId != nil || run.SSHCredentialRevision != nil)) ||
		(access.IsSSH() && (run.SSHCredentialId == nil || run.SSHCredentialRevision == nil ||
			*run.SSHCredentialId != access.SSH.CredentialId || *run.SSHCredentialRevision != access.SSH.CredentialRevision)) ||
		(!access.IsLocal() && !access.IsSSH()) {
		return apperror.New(apperror.KindConflict, "project environment changed after pipeline run was queued; retry run")
	}
	return nil
}

// verifyRunEnvironmentIdentity checks only physical environment identity and
// workspace revision so historical runs can be read or cleaned up from any
// Orbit node using that node's active access.
func verifyRunEnvironmentIdentity(run model.PipelineRun, environment model.Environment) error {
	if run.EnvironmentId == nil && run.EnvironmentTargetType == nil && run.EnvironmentTargetRevision == nil &&
		run.EnvironmentAccessId == nil && run.EnvironmentAccessRevision == nil &&
		run.SSHCredentialId == nil && run.SSHCredentialRevision == nil {
		if environment.CreatedAt.After(run.CreatedAt) ||
			environment.UpdatedAt.IsZero() || !environment.UpdatedAt.Add(time.Second).Before(run.CreatedAt) {
			return apperror.New(apperror.KindConflict, "historical pipeline run target cannot be verified; files cannot be located safely")
		}
		return nil
	}
	if run.EnvironmentId == nil || *run.EnvironmentId == "" ||
		run.EnvironmentTargetRevision == nil || *run.EnvironmentTargetRevision < 1 {
		return apperror.New(apperror.KindConflict, "pipeline run has no environment target snapshot; retry run")
	}
	if *run.EnvironmentId != environment.Id || *run.EnvironmentTargetRevision != environment.TargetRevision {
		return apperror.New(apperror.KindConflict, "project environment changed after pipeline run was created; pipeline run files cannot be located safely")
	}
	return nil
}

func resolveProjectTarget(ctx context.Context, resolver environmentport.TargetResolver, projectId string) (environmentport.Target, error) {
	if resolver == nil {
		return environmentport.Target{}, apperror.New(apperror.KindInternal, "pipeline target resolver is not configured")
	}
	return resolver.ResolveProjectTarget(ctx, projectId)
}

func runEnvironment(ctx context.Context, environments repository.EnvironmentStore, projectId string, run model.PipelineRun) (model.Environment, error) {
	if environments == nil {
		return model.Environment{}, errors.New("pipeline environment store is not configured")
	}
	environment, err := environments.EnvironmentByProject(ctx, projectId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Environment{}, apperror.New(apperror.KindConflict, "project environment no longer exists; pipeline run files cannot be located")
	}
	if err != nil {
		return model.Environment{}, fmt.Errorf("load pipeline run environment: %w", err)
	}
	if err := verifyRunEnvironmentIdentity(run, environment); err != nil {
		return model.Environment{}, err
	}
	return environment, nil
}

func (s ExecutionService) resolveQueuedTarget(ctx context.Context, projectId string, run model.PipelineRun) (environmentport.Target, error) {
	if run.EnvironmentId == nil {
		return environmentport.Target{}, errors.New("historical pipeline run cannot execute without a target snapshot; retry run")
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return environmentport.Target{}, fmt.Errorf("project environment is not ready for queued pipeline run: %w; retry run", err)
	}
	if err := verifyRunTargetSnapshot(run, target); err != nil {
		return environmentport.Target{}, err
	}
	return target, nil
}

func workspaceForTarget(ctx context.Context, workspace pipelinerunport.Workspace, target environmentport.Target) (pipelinerunport.Workspace, error) {
	if !target.IsLocal() {
		return nil, errors.New("remote pipeline workspace is not available until SSH CI execution is installed")
	}
	if strings.TrimSpace(target.Environment.WorkspaceRoot) == "" {
		return nil, errors.New("project environment workspace root is required")
	}
	resolver, ok := workspace.(pipelinerunport.TargetWorkspaceResolver)
	if !ok {
		return nil, errors.New("target-aware pipeline workspace is not configured")
	}
	return resolver.WorkspaceForTarget(ctx, target)
}

type runRuntime struct {
	workspace pipelinerunport.Workspace
	runner    pipelinerunport.ContainerRunner
	writer    pipelinerunport.ExecutionLogStore
}

func (s ExecutionService) runtimeForTarget(ctx context.Context, target environmentport.Target) (runRuntime, error) {
	if target.IsSSH() {
		if s.remoteRuntime == nil {
			return runRuntime{}, errors.New("SSH pipeline runtime is not configured")
		}
		workspace, runner, logs, err := s.remoteRuntime.RuntimeForTarget(ctx, target)
		if err != nil {
			return runRuntime{}, err
		}
		return runRuntime{workspace: workspace, runner: runner, writer: logs}, nil
	}
	workspace, err := workspaceForTarget(ctx, s.workspace, target)
	return runRuntime{workspace: workspace, runner: s.runner, writer: s.executionLogStore}, err
}

func (s Service) runtimeForRun(ctx context.Context, projectId string, run model.PipelineRun) (runFiles, error) {
	environment, err := runEnvironment(ctx, s.environments, projectId, run)
	if err != nil {
		return runFiles{}, err
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return runFiles{}, err
	}
	if target.Environment.Id != environment.Id || target.Environment.TargetRevision != environment.TargetRevision {
		return runFiles{}, apperror.New(apperror.KindConflict, "project environment changed while accessing pipeline run files")
	}
	if target.IsSSH() {
		if s.remoteRuntime == nil {
			return runFiles{}, errors.New("SSH pipeline runtime is not configured")
		}
		workspace, _, logs, err := s.remoteRuntime.RuntimeForTarget(ctx, target)
		return runFiles{environment: target.Environment, target: target, workspace: workspace, reader: logs}, err
	}
	workspace, err := workspaceForTarget(ctx, s.workspace, target)
	return runFiles{environment: target.Environment, target: target, workspace: workspace, reader: s.logStore}, err
}

// runFiles is the read/cleanup resource view; it cannot execute a stage.
type runFiles struct {
	environment model.Environment
	target      environmentport.Target
	workspace   pipelinerunport.Workspace
	reader      pipelinerunport.LogReader
}
