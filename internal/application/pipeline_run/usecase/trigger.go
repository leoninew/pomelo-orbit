package pipelinerunsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinesvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline/usecase"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) TriggerPipeline(ctx context.Context, userId string, projectId string, pipelineId string, repositoryRef string) (pipelinerundto.PipelineRunDetail, error) {
	if projectId == "" {
		return pipelinerundto.PipelineRunDetail{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	overrides := pipelinevariable.RuntimeVariableOverrides{}
	if ref := strings.TrimSpace(repositoryRef); ref != "" {
		overrides.Global = map[string]string{"repository_ref": ref}
	}
	return s.createPipelineRun(ctx, projectId, pipelineId, overrides, nil)
}

func (s Service) RetryPipelineRun(ctx context.Context, userId string, projectId string, runId string) (pipelinerundto.PipelineRunDetail, error) {
	original, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	declarations, _, err := pipelinevariable.UnmarshalRuntimeVariableSnapshot(original.VariablesSnapshot)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Invalid pipeline run variables", err)
	}
	overrides := pipelinevariable.RuntimeVariableOverrides{Global: make(map[string]string), Stage: make(map[string]map[string]string)}
	for _, declaration := range declarations {
		if declaration.Source == "system" || !pipelinevariable.HasRuntimeValue(declaration.Value) {
			continue
		}
		if declaration.StageId != "" {
			if overrides.Stage[declaration.StageId] == nil {
				overrides.Stage[declaration.StageId] = make(map[string]string)
			}
			overrides.Stage[declaration.StageId][declaration.Name] = fmt.Sprint(declaration.Value)
		} else {
			overrides.Global[declaration.Name] = fmt.Sprint(declaration.Value)
		}
	}
	return s.createPipelineRun(ctx, projectId, original.PipelineId, overrides, &original.Id)
}

func (s Service) createPipelineRun(ctx context.Context, projectId string, pipelineId string, overrides pipelinevariable.RuntimeVariableOverrides, retryOf *string) (pipelinerundto.PipelineRunDetail, error) {
	var detail pipelinerundto.PipelineRunDetail
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.pipelines.LockApplicationPipeline(txCtx, projectId, pipelineId); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				existing, lookupErr := s.pipelines.Pipeline(txCtx, projectId, pipelineId)
				if lookupErr == nil && existing.Kind != model.PipelineKindApplication {
					return apperror.New(apperror.KindValidation, "template pipelines cannot run")
				}
				if lookupErr != nil && !errors.Is(lookupErr, repository.ErrNotFound) {
					return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline", lookupErr)
				}
				return apperror.New(apperror.KindNotFound, "Pipeline "+pipelineId+" not found")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to lock application pipeline", err)
		}
		pipeline, err := s.pipelines.Pipeline(txCtx, projectId, pipelineId)
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Pipeline "+pipelineId+" not found")
		}
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline", err)
		}
		if pipeline.Kind != model.PipelineKindApplication {
			return apperror.New(apperror.KindValidation, "template pipelines cannot run")
		}
		if pipeline.RepositoryId == nil {
			return apperror.New(apperror.KindValidation, "application pipeline identity is incomplete")
		}
		repo, err := s.repositoryForPipeline(txCtx, pipeline)
		if err != nil {
			return err
		}
		if err := s.ensureRepositoryHasNoRunningPipelineRun(txCtx, projectId, repo.Id); err != nil {
			return err
		}
		stages, err := s.pipelines.PipelineStageNodes(txCtx, projectId, pipeline.Id)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
		}
		if _, _, err := pipelinevariable.ResolveRuntimeVariablesFromPipelineStageNodes(repo, pipeline, stages, overrides); err != nil {
			return err
		}
		target, err := resolveProjectTarget(txCtx, s.targetResolver, projectId)
		if err != nil {
			return err
		}
		if target.IsSSH() {
			if repo.RepositoryType == model.RepositoryTypeLocalDirectory {
				return apperror.New(apperror.KindValidation, "Local directory repositories cannot run on SSH environments; use an HTTPS Git repository")
			}
			remoteURL, err := url.Parse(repo.RepositoryUrl)
			if repo.RepositoryType != model.RepositoryTypeRemoteGit || err != nil || remoteURL.Scheme != "https" || remoteURL.Hostname() == "" {
				return apperror.New(apperror.KindValidation, "SSH pipeline runs require an HTTPS Git repository URL")
			}
			if (target.Environment.Platform != model.EnvironmentPlatformWindows && target.Environment.Platform != model.EnvironmentPlatformLinux) || s.remoteRuntime == nil {
				return apperror.New(apperror.KindValidation, "SSH pipeline execution is not installed for this environment")
			}
		}
		if target.IsLocal() {
			if err := s.ensureWorkspaceReady(txCtx, target); err != nil {
				return err
			}
		}
		snapshot, err := pipelinesvc.GetOrCreatePipelineSnapshot(txCtx, s.pipelines, projectId, pipeline, repo)
		if err != nil {
			return err
		}
		var snapshotStages []model.StageDefinition
		if err := json.Unmarshal([]byte(snapshot.StagesSnapshot), &snapshotStages); err != nil {
			return apperror.New(apperror.KindInternal, "Invalid pipeline snapshot stages")
		}
		declarations, variablesSnapshot, ref, runtimeDatetime, err := buildPipelineRunVariables(repo, pipeline, snapshotStages, overrides)
		if err != nil {
			return err
		}
		binding, err := s.resolvePipelineRunVersionBinding(txCtx, projectId, snapshot, snapshotStages)
		if err != nil {
			return err
		}
		run := model.PipelineRun{
			Id:                idutil.NewId(),
			ProjectId:         pipeline.ProjectId,
			RepositoryId:      repo.Id,
			RepositoryName:    repo.Name,
			SnapshotId:        snapshot.Id,
			PipelineId:        pipeline.Id,
			PipelineName:      pipeline.Name,
			PipelineVersion:   pipeline.Version,
			Trigger:           "manual",
			RepositoryRef:     ref,
			VariablesSnapshot: variablesSnapshot,
			Status:            status.WorkStatusWaitingToRun,
			RetryOf:           retryOf,
			CreatedAt:         time.Now().UTC(),
		}
		applyRunTargetSnapshot(&run, target)
		run.ArchiveTargets, err = freezeArchiveTargets(txCtx, s.registries, runtimeDatetime, stages)
		if err != nil {
			return err
		}
		stageRuns := pipelineStageRuns(run.Id, snapshotStages)
		if err := s.pipelineRuns.CreatePipelineRun(txCtx, run, binding, stageRuns); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return apperror.New(apperror.KindConflict, "Pipeline run already exists")
			}
			if errors.Is(err, repository.ErrMissingReference) {
				return apperror.New(apperror.KindValidation, "Pipeline run references a missing resource")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to create pipeline run", err)
		}
		if s.dispatcher != nil {
			if err := s.dispatcher.DispatchPipelineRun(txCtx, pipelinerundto.PipelineRunDispatchInput{PipelineRunId: run.Id, ProjectId: projectId}); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to enqueue pipeline run", err)
			}
		}
		variableViews, err := variableview.Snapshot(snapshotStages, declarations)
		if err != nil {
			return err
		}
		detail = pipelinerundto.PipelineRunDetail{
			Run:            run,
			Variables:      variableViews,
			VersionBinding: binding,
		}
		return nil
	}); err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	return detail, nil
}

func (s Service) ensureWorkspaceReady(ctx context.Context, target environmentport.Target) error {
	if _, err := workspaceForTarget(ctx, s.workspace, target); err != nil {
		return apperror.New(apperror.KindValidation, err.Error())
	}
	return nil
}

func (s Service) repositoryForPipeline(ctx context.Context, pipeline model.Pipeline) (model.Repository, error) {
	if pipeline.RepositoryId == nil {
		return model.Repository{}, apperror.New(apperror.KindValidation, "application pipeline has no repository")
	}
	repo, err := s.repositories.Repository(ctx, *pipeline.RepositoryId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Repository{}, apperror.New(apperror.KindNotFound, "Pipeline repository not found")
	}
	if err != nil {
		return model.Repository{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline repository", err)
	}
	return repo, nil
}

func (s Service) resolvePipelineRunVersionBinding(ctx context.Context, projectId string, snapshot model.PipelineSnapshot, stages []model.StageDefinition) (*model.PipelineRunVersionBinding, error) {
	mappings := componentMappings(stages)
	if len(mappings) == 0 {
		return nil, nil
	}
	if snapshot.ApplicationId == nil || snapshot.ApplicationName == nil {
		return nil, apperror.New(apperror.KindValidation, "component-bound artifacts require an application binding")
	}
	app, err := s.applications.Application(ctx, projectId, *snapshot.ApplicationId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.New(apperror.KindNotFound, "Pipeline application not found")
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline application", err)
	}
	var source model.Version
	switch strategy := snapshot.VersionForkStrategy; {
	case strategy == nil:
		return nil, apperror.New(apperror.KindValidation, "component-bound artifacts require a version strategy")
	case *strategy == model.VersionForkStrategyLatest:
		source, err = s.applications.LatestVersionByApplication(ctx, projectId, *snapshot.ApplicationId)
	case *strategy == model.VersionForkStrategyFixed && snapshot.FixedVersionId != nil:
		source, err = s.applications.Version(ctx, projectId, *snapshot.FixedVersionId)
	default:
		return nil, apperror.New(apperror.KindValidation, "invalid pipeline version strategy")
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.New(apperror.KindNotFound, "Pipeline source version not found")
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline source version", err)
	}
	if source.ApplicationId != *snapshot.ApplicationId {
		return nil, apperror.New(apperror.KindValidation, "Pipeline source version does not belong to its application")
	}
	components, err := s.applications.VersionComponentsByVersion(ctx, projectId, source.Id)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load source version components", err)
	}
	for _, mapping := range mappings {
		if !versionContainsComponent(components, mapping.ComponentName) {
			return nil, apperror.New(apperror.KindValidation, "Source version does not contain component "+mapping.ComponentName)
		}
	}
	return &model.PipelineRunVersionBinding{ApplicationId: app.Id, ApplicationName: app.Name, SourceVersionId: source.Id, SourceVersionLabel: source.Label}, nil
}

func (s Service) ensureRepositoryHasNoRunningPipelineRun(ctx context.Context, projectId, repositoryId string) error {
	running, err := s.pipelineRuns.RepositoryHasActivePipelineRun(ctx, projectId, repositoryId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check running pipeline runs", err)
	}
	if running {
		return apperror.New(apperror.KindConflict, "Repository already has an active pipeline run")
	}
	return nil
}

func pipelineStageRuns(runId string, stages []model.StageDefinition) []model.PipelineStageRun {
	runs := make([]model.PipelineStageRun, 0, len(stages))
	for _, stage := range stages {
		runs = append(runs, model.PipelineStageRun{
			Id:            idutil.NewId(),
			PipelineRunId: runId,
			StageId:       stage.Id,
			StageName:     stage.Name,
			Status:        status.WorkStatusWaitingToRun,
		})
	}
	return runs
}

func buildPipelineRunVariables(repo model.Repository, pipeline model.Pipeline, stages []model.StageDefinition, overrides pipelinevariable.RuntimeVariableOverrides) ([]model.VariableDeclaration, string, string, string, error) {
	declarations, variables, err := pipelinevariable.ResolveRuntimeVariables(repo, pipeline, stages, overrides)
	if err != nil {
		return nil, "", "", "", err
	}
	data, err := pipelinevariable.MarshalRuntimeVariableSnapshot(variables, declarations)
	if err != nil {
		return nil, "", "", "", err
	}
	ref := fmt.Sprint(variables.Global["repository_ref"])
	runtimeDatetime := fmt.Sprint(variables.Global["runtime_datetime"])
	return declarations, data, ref, runtimeDatetime, nil
}

func versionContainsComponent(components []model.VersionComponent, name string) bool {
	for _, component := range components {
		if component.Name == name {
			return true
		}
	}
	return false
}

type componentMapping struct {
	Stage         model.StageDefinition
	Artifact      model.ArtifactConfig
	ComponentName string
}

func componentMappings(stages []model.StageDefinition) []componentMapping {
	mappings := make([]componentMapping, 0)
	for _, stage := range stages {
		for _, artifact := range stage.Artifacts {
			if artifact.Collector == "docker_image" && artifact.ComponentName != nil {
				mappings = append(mappings, componentMapping{Stage: stage, Artifact: artifact, ComponentName: *artifact.ComponentName})
			}
		}
	}
	return mappings
}
