package pipelinerunsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ListPipelineRuns(ctx context.Context, userId string, input pipelinerundto.PipelineRunListInput) (repository.Page[pipelinerundto.PipelineRunDetail], error) {
	projectId := input.ProjectId
	if projectId == "" {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
	}
	from, err := parseOptionalRunTime(input.DateFrom, "date_from")
	if err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
	}
	to, err := parseOptionalRunTime(input.DateTo, "date_to")
	if err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
	}
	if err := s.ensureRunRepositoryFilter(ctx, input.RepositoryId); err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
	}
	if err := s.ensureRunPipelineFilter(ctx, projectId, input.PipelineId); err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
	}
	items, err := s.pipelineRuns.ListPipelineRuns(ctx, projectId, input.RepositoryId, input.PipelineId, from, to, input.Search, input.Page, input.PerPage)
	if err != nil {
		return repository.Page[pipelinerundto.PipelineRunDetail]{}, apperror.Wrap(apperror.KindInternal, "Failed to list pipeline runs", err)
	}
	return s.pipelineRunDetails(ctx, projectId, items, false)
}

func (s Service) PipelineRunForUser(ctx context.Context, userId string, projectId string, runId string) (pipelinerundto.PipelineRunDetail, error) {
	run, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	return s.pipelineRunDetail(ctx, projectId, run, true)
}

func (s Service) ListPipelineRunOutputs(ctx context.Context, userId string, projectId string, runId string) (pipelinerundto.PipelineRunOutputs, error) {
	run, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
	if err != nil {
		return pipelinerundto.PipelineRunOutputs{}, err
	}
	outputs, err := s.pipelineRuns.ListPipelineRunOutputsByRun(ctx, projectId, run.Id)
	if err != nil {
		return pipelinerundto.PipelineRunOutputs{}, apperror.Wrap(apperror.KindInternal, "Failed to list pipeline run outputs", err)
	}
	artifacts, err := s.registryArtifacts.ListRegistryArtifactsByRun(ctx, projectId, run.Id)
	if err != nil {
		return pipelinerundto.PipelineRunOutputs{}, apperror.Wrap(apperror.KindInternal, "Failed to list registry artifacts", err)
	}
	return pipelinerundto.PipelineRunOutputs{Outputs: outputs, Artifacts: artifacts}, nil
}

func (s Service) loadPipelineRunForUser(ctx context.Context, userId string, projectId string, runId string) (model.PipelineRun, error) {
	if projectId == "" {
		return model.PipelineRun{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := projectaccess.EnsureMember(ctx, s.projects, projectId, userId); err != nil {
		return model.PipelineRun{}, err
	}
	run, err := s.pipelineRuns.PipelineRun(ctx, projectId, runId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.PipelineRun{}, apperror.New(apperror.KindNotFound, "Pipeline run "+runId+" not found")
	}
	if err != nil {
		return model.PipelineRun{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline run", err)
	}
	return run, nil
}

func (s Service) ensureRunRepositoryFilter(ctx context.Context, repositoryId string) error {
	if repositoryId == "" {
		return nil
	}
	_, err := s.repositories.Repository(ctx, repositoryId)
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, "Repository "+repositoryId+" not found")
	}
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load repository", err)
	}
	return nil
}

func (s Service) ensureRunPipelineFilter(ctx context.Context, projectId, pipelineId string) error {
	if pipelineId == "" {
		return nil
	}
	_, err := s.pipelines.Pipeline(ctx, projectId, pipelineId)
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, "Pipeline "+pipelineId+" not found")
	}
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline", err)
	}
	return nil
}

func (s Service) pipelineRunDetails(ctx context.Context, projectId string, page repository.Page[model.PipelineRun], includeStages bool) (repository.Page[pipelinerundto.PipelineRunDetail], error) {
	items := make([]pipelinerundto.PipelineRunDetail, 0, len(page.Items))
	snapshotStagesCache := make(map[string][]model.StageDefinition, len(page.Items))
	for _, run := range page.Items {
		snapshotStages, ok := snapshotStagesCache[run.SnapshotId]
		if !ok {
			var err error
			snapshotStages, err = s.loadSnapshotStages(ctx, projectId, run.SnapshotId)
			if err != nil {
				return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
			}
			snapshotStagesCache[run.SnapshotId] = snapshotStages
		}
		detail, err := s.buildPipelineRunDetail(ctx, projectId, run, snapshotStages, includeStages)
		if err != nil {
			return repository.Page[pipelinerundto.PipelineRunDetail]{}, err
		}
		items = append(items, detail)
	}
	return repository.Page[pipelinerundto.PipelineRunDetail]{Items: items, Total: page.Total, Page: page.Page, PerPage: page.PerPage}, nil
}

func (s Service) pipelineRunDetail(ctx context.Context, projectId string, run model.PipelineRun, includeStages bool) (pipelinerundto.PipelineRunDetail, error) {
	snapshotStages, err := s.loadSnapshotStages(ctx, projectId, run.SnapshotId)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	return s.buildPipelineRunDetail(ctx, projectId, run, snapshotStages, includeStages)
}

func (s Service) loadSnapshotStages(ctx context.Context, projectId string, snapshotId string) ([]model.StageDefinition, error) {
	snapshot, err := s.pipelines.PipelineSnapshot(ctx, projectId, snapshotId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline snapshot", err)
	}
	var snapshotStages []model.StageDefinition
	if err := json.Unmarshal([]byte(snapshot.StagesSnapshot), &snapshotStages); err != nil {
		return nil, apperror.New(apperror.KindInternal, "Invalid pipeline snapshot stages")
	}
	return snapshotStages, nil
}

func (s Service) buildPipelineRunDetail(ctx context.Context, projectId string, run model.PipelineRun, snapshotStages []model.StageDefinition, includeStages bool) (pipelinerundto.PipelineRunDetail, error) {
	variables, _, err := pipelinevariable.UnmarshalRuntimeVariableSnapshot(run.VariablesSnapshot)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	variableViews, err := variableview.Snapshot(snapshotStages, variables)
	if err != nil {
		return pipelinerundto.PipelineRunDetail{}, err
	}
	detail := pipelinerundto.PipelineRunDetail{Run: run, Variables: variableViews}
	if includeStages {
		stages, err := s.pipelineRuns.ListPipelineStageRuns(ctx, projectId, run.Id)
		if err != nil {
			return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage runs", err)
		}
		detail.PipelineStageRuns = stages
	}
	binding, err := s.pipelineRuns.PipelineRunVersionBinding(ctx, projectId, run.Id)
	if err == nil {
		detail.VersionBinding = &binding
	} else if !errors.Is(err, repository.ErrNotFound) {
		return pipelinerundto.PipelineRunDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load run version binding", err)
	}
	return detail, nil
}

func parseOptionalRunTime(value, name string) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, apperror.New(apperror.KindValidation, name+" must be ISO 8601")
	}
	utc := parsed.UTC()
	return &utc, nil
}
