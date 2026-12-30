package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type SnapshotStore interface {
	LatestPipelineSnapshot(ctx context.Context, projectId string, pipelineId string) (model.PipelineSnapshot, error)
	PipelineSnapshot(ctx context.Context, projectId string, id string) (model.PipelineSnapshot, error)
	CreatePipelineSnapshot(ctx context.Context, snapshot model.PipelineSnapshot) error
	PipelineStageNodes(ctx context.Context, projectId string, pipelineId string) ([]model.PipelineStageNode, error)
}

// GetOrCreatePipelineSnapshot materializes the immutable definition of either
// pipeline kind. Application snapshots additionally contain the resolved
// runtime variable declarations used by a Run.
func GetOrCreatePipelineSnapshot(ctx context.Context, store SnapshotStore, projectId string, pipeline model.Pipeline, repo model.Repository) (model.PipelineSnapshot, error) {
	latest, err := store.LatestPipelineSnapshot(ctx, projectId, pipeline.Id)
	if err == nil && latest.PipelineVersion == pipeline.Version {
		return latest, nil
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline snapshot", err)
	}
	if pipeline.Kind != model.PipelineKindApplication && pipeline.Kind != model.PipelineKindTemplate {
		return model.PipelineSnapshot{}, apperror.New(apperror.KindValidation, "unknown pipeline kind")
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		if pipeline.ApplicationId != nil || pipeline.RepositoryId != nil || pipeline.SourcePipelineId != nil || pipeline.VersionForkStrategy != nil || pipeline.FixedVersionId != nil {
			return model.PipelineSnapshot{}, apperror.New(apperror.KindValidation, "template pipeline cannot have application bindings")
		}
	}
	nodes, err := store.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage nodes", err)
	}
	definitions, err := pipelineStageNodeDefinitions(pipeline, nodes)
	if err != nil {
		return model.PipelineSnapshot{}, err
	}
	if err := validatePipelineDAG(definitions); err != nil {
		return model.PipelineSnapshot{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		if err := pipelinevariable.ValidateNestedVariableValues(nil, pipeline, definitions); err != nil {
			return model.PipelineSnapshot{}, err
		}
	}
	for _, stage := range definitions {
		for index := range stage.Artifacts {
			stage.Artifacts[index].RegistryId, stage.Artifacts[index].ImageName = nil, nil
		}
	}
	stageData, err := json.Marshal(definitions)
	if err != nil {
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Invalid pipeline snapshot stages", err)
	}
	var variables []model.VariableDeclaration
	if pipeline.Kind == model.PipelineKindApplication {
		variables, err = pipelinevariable.RuntimeVariableDeclarations(repo, pipeline, definitions)
		if err != nil {
			return model.PipelineSnapshot{}, err
		}
	} else {
		variables, err = pipelinevariable.VariableDeclarations(pipeline.VariableDeclarations)
		if err != nil {
			return model.PipelineSnapshot{}, err
		}
	}
	variableData, err := json.Marshal(variables)
	if err != nil {
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Invalid pipeline snapshot variables", err)
	}
	snapshot := model.PipelineSnapshot{
		Id: idutil.NewId(), ProjectId: pipeline.ProjectId, PipelineId: pipeline.Id, PipelineName: pipeline.Name, PipelineVersion: pipeline.Version,
		VersionForkStrategy: pipeline.VersionForkStrategy, FixedVersionId: pipeline.FixedVersionId, FixedVersionLabel: pipeline.FixedVersionLabel,
		StagesSnapshot: string(stageData), VariablesSnapshot: string(variableData),
	}
	if pipeline.Kind == model.PipelineKindApplication {
		if pipeline.SourcePipelineId == nil || pipeline.SourceTemplateName == nil || pipeline.SourceTemplateVersion == nil || pipeline.RepositoryId == nil || pipeline.RepositoryName == nil || (pipeline.ApplicationId == nil) != (pipeline.ApplicationName == nil) {
			return model.PipelineSnapshot{}, apperror.New(apperror.KindValidation, "application pipeline identity is incomplete")
		}
		snapshot.SourcePipelineId = *pipeline.SourcePipelineId
		snapshot.SourceTemplateName = *pipeline.SourceTemplateName
		snapshot.SourceTemplateVersion = *pipeline.SourceTemplateVersion
		snapshot.ApplicationId = pipeline.ApplicationId
		snapshot.ApplicationName = pipeline.ApplicationName
		snapshot.RepositoryId = *pipeline.RepositoryId
		snapshot.RepositoryName = *pipeline.RepositoryName
	}
	if err := store.CreatePipelineSnapshot(ctx, snapshot); err != nil {
		latest, latestErr := store.LatestPipelineSnapshot(ctx, projectId, pipeline.Id)
		if latestErr == nil && latest.PipelineVersion == pipeline.Version {
			return latest, nil
		}
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Failed to create pipeline snapshot", err)
	}
	created, err := store.PipelineSnapshot(ctx, projectId, snapshot.Id)
	if err != nil {
		return model.PipelineSnapshot{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline snapshot", err)
	}
	return created, nil
}
