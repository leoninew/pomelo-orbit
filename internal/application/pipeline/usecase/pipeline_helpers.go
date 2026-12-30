package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) PipelineSnapshotForUser(ctx context.Context, userId string, projectId string, snapshotId string) (pipelinedto.PipelineSnapshotDetail, error) {
	if projectId == "" {
		return pipelinedto.PipelineSnapshotDetail{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return pipelinedto.PipelineSnapshotDetail{}, err
	}
	snapshot, err := s.pipeline.PipelineSnapshot(ctx, projectId, snapshotId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return pipelinedto.PipelineSnapshotDetail{}, apperror.New(apperror.KindNotFound, "Pipeline snapshot "+snapshotId+" not found")
		}
		return pipelinedto.PipelineSnapshotDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline snapshot", err)
	}
	stages, err := snapshotStages(snapshot.StagesSnapshot)
	if err != nil {
		return pipelinedto.PipelineSnapshotDetail{}, err
	}
	variables, err := snapshotVariables(snapshot.VariablesSnapshot)
	if err != nil {
		return pipelinedto.PipelineSnapshotDetail{}, err
	}
	variableViews, err := variableview.Snapshot(stages, variables)
	if err != nil {
		return pipelinedto.PipelineSnapshotDetail{}, err
	}
	return pipelinedto.PipelineSnapshotDetail{Snapshot: snapshot, StagesSnapshot: stages, Variables: variableViews}, nil
}

func (s Service) loadPipelineForUser(ctx context.Context, userId string, projectId string, pipelineId string) (model.Pipeline, error) {
	if projectId == "" {
		return model.Pipeline{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Pipeline{}, err
	}
	pipeline, err := s.pipeline.Pipeline(ctx, projectId, pipelineId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Pipeline{}, apperror.New(apperror.KindNotFound, "Pipeline "+pipelineId+" not found")
		}
		return model.Pipeline{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline", err)
	}
	return pipeline, nil
}

func (s Service) pipelineDetail(ctx context.Context, projectId string, pipeline model.Pipeline) (pipelinedto.PipelineDetail, error) {
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{})
}

func (s Service) pipelineDetailWithOptions(ctx context.Context, projectId string, pipeline model.Pipeline, opts pipelineDetailOptions) (pipelinedto.PipelineDetail, error) {
	nodes, stageNodes, err := s.pipelineStageNodes(ctx, projectId, pipeline, opts)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	repo := opts.repo
	if repo == nil && pipeline.Kind == model.PipelineKindApplication && pipeline.RepositoryId != nil {
		item, err := s.globalRepository(ctx, *pipeline.RepositoryId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		repo = &item
	}
	var snapshot *model.PipelineSnapshot
	if pipeline.Kind == model.PipelineKindApplication && pipeline.SourcePipelineId != nil && pipeline.SourceTemplateVersion != nil {
		loaded, err := s.pipeline.PipelineSnapshotAtVersion(ctx, projectId, *pipeline.SourcePipelineId, *pipeline.SourceTemplateVersion)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load adopted template snapshot", err)
		}
		if err == nil {
			snapshot = &loaded
		}
	}
	return assemblePipelineDetail(pipeline, stageNodes, nodes, repo, snapshot)
}

func assemblePipelineDetail(pipeline model.Pipeline, stageNodes []model.PipelineStageNode, nodeDetails []pipelinedto.PipelineStageNodeDetail, repo *model.Repository, snapshot *model.PipelineSnapshot) (pipelinedto.PipelineDetail, error) {
	templateVariables, err := adoptedTemplateVariablesFromSnapshot(snapshot, stageNodes)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	variables, err := variableview.PipelineStageNodes(pipeline, stageNodes, repo, templateVariables...)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	return pipelinedto.PipelineDetail{Pipeline: pipeline, StageNodes: nodeDetails, Variables: variables}, nil
}

func adoptedTemplateVariablesFromSnapshot(snapshot *model.PipelineSnapshot, stages []model.PipelineStageNode) ([]model.VariableDeclaration, error) {
	if snapshot == nil {
		return nil, nil
	}
	templateStages, err := snapshotStages(snapshot.StagesSnapshot)
	if err != nil {
		return nil, err
	}
	templateVariables, err := snapshotVariables(snapshot.VariablesSnapshot)
	if err != nil {
		return nil, err
	}
	sourceByTemplateStage := make(map[string]string, len(templateStages))
	for _, stage := range templateStages {
		if stage.SourceTemplateStageId != "" {
			sourceByTemplateStage[stage.Id] = stage.SourceTemplateStageId
		}
	}
	stageBySource := make(map[string]string, len(stages))
	for _, stage := range stages {
		if stage.SourceTemplateStageId != nil && *stage.SourceTemplateStageId != "" {
			stageBySource[*stage.SourceTemplateStageId] = stage.Id
		}
	}
	result := make([]model.VariableDeclaration, 0, len(templateVariables))
	for _, declaration := range templateVariables {
		if declaration.StageId == "" {
			result = append(result, declaration)
			continue
		}
		sourceId, ok := sourceByTemplateStage[declaration.StageId]
		if !ok {
			continue
		}
		stageId, ok := stageBySource[sourceId]
		if !ok {
			continue
		}
		declaration.StageId = stageId
		result = append(result, declaration)
	}
	return result, nil
}

// applyVersionForkStrategy changes the version selection captured while an
// application pipeline is instantiated.
func (s Service) applyVersionForkStrategy(ctx context.Context, projectId string, pipeline *model.Pipeline, strategyInput *string, fixedVersionInput *string, clear bool) (bool, error) {
	if strategyInput == nil && fixedVersionInput == nil && !clear {
		return false, nil
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		return false, apperror.New(apperror.KindValidation, "template pipelines cannot configure a version strategy")
	}
	if clear {
		if strategyInput != nil || fixedVersionInput != nil {
			return false, apperror.New(apperror.KindValidation, "cannot set and clear version strategy together")
		}
		if pipeline.VersionForkStrategy == nil && pipeline.FixedVersionId == nil {
			return false, nil
		}
		pipeline.VersionForkStrategy, pipeline.FixedVersionId, pipeline.FixedVersionLabel = nil, nil, nil
		return true, nil
	}

	strategy := pipeline.VersionForkStrategy
	if strategyInput != nil {
		value := strings.TrimSpace(*strategyInput)
		strategy = &value
	}
	fixed := pipeline.FixedVersionId
	if fixedVersionInput != nil {
		value := strings.TrimSpace(*fixedVersionInput)
		if value == "" {
			fixed = nil
		} else {
			fixed = &value
		}
	}
	changed := !stringPointerEqual(pipeline.VersionForkStrategy, strategy) || !stringPointerEqual(pipeline.FixedVersionId, fixed)
	pipeline.VersionForkStrategy, pipeline.FixedVersionId = strategy, fixed
	if err := s.populateFixedVersionLabel(ctx, projectId, pipeline); err != nil {
		return false, err
	}
	return changed, nil
}

func stringPointerEqual(left *string, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (s Service) ensurePipelineNameAvailable(ctx context.Context, projectId, kind, name, currentId string) error {
	existing, err := s.pipeline.PipelineByName(ctx, projectId, kind, name)
	if err == nil && existing.Id != currentId {
		return apperror.New(apperror.KindConflict, "Pipeline '"+name+"' already exists")
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check pipeline name", err)
	}
	return nil
}

func (s Service) applicationInProject(ctx context.Context, applicationId string, projectId string) (model.Application, error) {
	app, err := s.application.Application(ctx, projectId, applicationId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Application{}, apperror.New(apperror.KindNotFound, "Application "+applicationId+" not found")
	}
	if err != nil {
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load application", err)
	}
	return app, nil
}

func (s Service) globalRepository(ctx context.Context, repositoryId string) (model.Repository, error) {
	repo, err := s.repository.Repository(ctx, repositoryId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Repository{}, apperror.New(apperror.KindNotFound, "Repository "+repositoryId+" not found")
	}
	if err != nil {
		return model.Repository{}, apperror.Wrap(apperror.KindInternal, "Failed to load repository", err)
	}
	return repo, nil
}

func (s Service) validateFixedVersion(ctx context.Context, projectId string, pipeline model.Pipeline) (model.Version, error) {
	version, err := s.application.Version(ctx, projectId, *pipeline.FixedVersionId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Version{}, apperror.New(apperror.KindNotFound, "Fixed version not found")
	}
	if err != nil {
		return model.Version{}, apperror.Wrap(apperror.KindInternal, "Failed to load fixed version", err)
	}
	if pipeline.ApplicationId == nil || version.ApplicationId != *pipeline.ApplicationId {
		return model.Version{}, apperror.New(apperror.KindValidation, "fixed_version_id must belong to pipeline application")
	}
	return version, nil
}

func (s Service) populateFixedVersionLabel(ctx context.Context, projectId string, pipeline *model.Pipeline) error {
	if pipeline.VersionForkStrategy == nil || *pipeline.VersionForkStrategy != model.VersionForkStrategyFixed || pipeline.FixedVersionId == nil {
		pipeline.FixedVersionLabel = nil
		return nil
	}
	version, err := s.validateFixedVersion(ctx, projectId, *pipeline)
	if err != nil {
		return err
	}
	label := version.Label
	pipeline.FixedVersionLabel = &label
	return nil
}

func marshalPipelineVariables(variables []map[string]any) (string, error) {
	if variables == nil {
		variables = []map[string]any{}
	}
	data, err := json.Marshal(variables)
	if err != nil {
		return "", apperror.Wrap(apperror.KindValidation, "Invalid variable_declarations", err)
	}
	return string(data), nil
}

func remapPipelineVariableStageIds(value string, stageIdMap map[string]string) (string, error) {
	variables, err := pipelinevariable.PipelineVariables(value)
	if err != nil {
		return "", err
	}
	for _, variable := range variables {
		stageId, _ := variable["stage_id"].(string)
		if stageId == "" {
			continue
		}
		mapped, exists := stageIdMap[stageId]
		if !exists {
			return "", apperror.New(apperror.KindValidation, "Pipeline variable stage_id does not exist: "+stageId)
		}
		variable["stage_id"] = mapped
	}
	return marshalPipelineVariables(variables)
}

func snapshotStages(value string) ([]model.StageDefinition, error) {
	if strings.TrimSpace(value) == "" {
		return []model.StageDefinition{}, nil
	}
	var stages []model.StageDefinition
	if err := json.Unmarshal([]byte(value), &stages); err != nil {
		return nil, apperror.New(apperror.KindInternal, "Invalid pipeline snapshot stages")
	}
	return stages, nil
}

func snapshotVariables(value string) ([]model.VariableDeclaration, error) {
	if strings.TrimSpace(value) == "" {
		return []model.VariableDeclaration{}, nil
	}
	var variables []model.VariableDeclaration
	if err := json.Unmarshal([]byte(value), &variables); err != nil {
		return nil, apperror.New(apperror.KindInternal, "Invalid pipeline snapshot variables")
	}
	return variables, nil
}
