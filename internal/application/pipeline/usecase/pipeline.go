package pipelinesvc

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelineport "github.com/leoninew/pomelo-orbit/internal/application/pipeline/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	project      repository.ProjectReader
	pipeline     repository.PipelineStore
	pipelineRuns repository.PipelineRunActivityReader
	application  repository.ApplicationStore
	repository   repository.RepositoryStore
	registries   repository.ArtifactRegistryReader
	transaction  pipelineport.TransactionRunner
}

func New(project repository.ProjectReader, pipeline repository.PipelineStore, pipelineRuns repository.PipelineRunActivityReader, application repository.ApplicationStore, repositories repository.RepositoryStore, registries repository.ArtifactRegistryReader, _ *slog.Logger) Service {
	return Service{
		project:      project,
		pipeline:     pipeline,
		pipelineRuns: pipelineRuns,
		application:  application,
		repository:   repositories,
		registries:   registries,
	}
}

func (s Service) WithTransactionRunner(runner pipelineport.TransactionRunner) Service {
	s.transaction = runner
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "pipeline transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
}

type pipelineDetailOptions struct {
	repo          *model.Repository
	references    []model.PipelineStageReference
	hasReferences bool
	stages        []model.PipelineStage
	hasStages     bool
	templateCache map[string]*model.PipelineStage
}

// EnsureNoCDConfigurationReferences prevents replacing deployment
// configuration that remains referenced by Pipeline definitions or snapshots.
func (s Service) EnsureNoCDConfigurationReferences(ctx context.Context, userId, projectId string) error {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return err
	}
	referenced, err := s.pipeline.HasCDConfigurationReferences(ctx, projectId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check Pipeline CD configuration references", err)
	}
	if referenced {
		return apperror.New(apperror.KindConflict, "Project Pipeline configuration still references the current CD configuration")
	}
	return nil
}

func (s Service) ListPipelines(ctx context.Context, userId string, projectId string, kind string, page int, perPage int, search string) (repository.Page[pipelinedto.PipelineDetail], error) {
	projectId = strings.TrimSpace(projectId)
	kind = strings.TrimSpace(kind)
	search = strings.TrimSpace(search)
	if projectId == "" {
		return repository.Page[pipelinedto.PipelineDetail]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[pipelinedto.PipelineDetail]{}, err
	}
	if kind != "" && kind != model.PipelineKindTemplate && kind != model.PipelineKindApplication {
		return repository.Page[pipelinedto.PipelineDetail]{}, apperror.New(apperror.KindValidation, "kind must be template or application")
	}
	pageOfPipelines, err := s.pipeline.ListPipelines(ctx, projectId, kind, page, perPage, search)
	if err != nil {
		return repository.Page[pipelinedto.PipelineDetail]{}, apperror.Wrap(apperror.KindInternal, "Failed to list pipelines", err)
	}
	templateCache := make(map[string]*model.PipelineStage)
	items := make([]pipelinedto.PipelineDetail, 0, len(pageOfPipelines.Items))
	for _, pipeline := range pageOfPipelines.Items {
		detail, err := s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{templateCache: templateCache})
		if err != nil {
			return repository.Page[pipelinedto.PipelineDetail]{}, err
		}
		items = append(items, detail)
	}
	return repository.Page[pipelinedto.PipelineDetail]{Items: items, Total: pageOfPipelines.Total, Page: pageOfPipelines.Page, PerPage: pageOfPipelines.PerPage}, nil
}

// CreatePipeline only creates a template. Application pipelines are created
// by InstantiatePipeline so their immutable identity is always complete.
func (s Service) CreatePipeline(ctx context.Context, userId string, input pipelinedto.PipelineCreateInput) (pipelinedto.PipelineDetail, error) {
	projectId := input.ProjectId
	if projectId == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if strings.TrimSpace(input.Kind) != model.PipelineKindTemplate {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "application pipelines must be instantiated from a template")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "name is required")
	}
	if err := s.ensurePipelineNameAvailable(ctx, projectId, model.PipelineKindTemplate, name, ""); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	variableDeclarations, err := pipelinevariable.NormalizePipelineVariables(input.VariableDeclarations)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	variables, err := marshalPipelineVariables(variableDeclarations)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline := model.Pipeline{Id: idutil.NewId(), Kind: model.PipelineKindTemplate, Name: name, Description: input.Description, VariableDeclarations: variables, Version: 1}
	if err := pipelinevariable.ValidateNestedVariableValues(nil, pipeline, nil); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if err := s.pipeline.CreatePipeline(ctx, pipeline); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline '"+pipeline.Name+"' already exists")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to create pipeline", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		references:    []model.PipelineStageReference{},
		hasReferences: true,
	})
}

func (s Service) PipelineForUser(ctx context.Context, userId string, projectId string, pipelineId string) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	return s.pipelineDetail(ctx, projectId, pipeline)
}

func (s Service) UpdatePipeline(ctx context.Context, userId string, projectId string, pipelineId string, input pipelinedto.PipelineUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	changed := false
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "name is required")
		}
		if err := s.ensurePipelineNameAvailable(ctx, projectId, pipeline.Kind, name, pipeline.Id); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if name != pipeline.Name {
			pipeline.Name = name
			changed = true
		}
	}
	if input.Description != nil && *input.Description != pipeline.Description {
		pipeline.Description = *input.Description
		changed = true
	}
	if input.VariableDeclarations != nil {
		variablesToStore, err := pipelinevariable.NormalizePipelineVariables(*input.VariableDeclarations)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		variables, err := marshalPipelineVariables(variablesToStore)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if variables != pipeline.VariableDeclarations {
			pipeline.VariableDeclarations = variables
			changed = true
		}
	}
	if input.ApplicationId != nil {
		bound, err := s.bindApplicationIfUnbound(ctx, projectId, &pipeline, *input.ApplicationId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if bound {
			changed = true
		}
	}
	resources, err := s.validateStoredPipelineConfiguration(ctx, projectId, pipeline)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if changed {
		pipeline.Version++
		if err := s.pipeline.UpdatePipeline(ctx, projectId, pipeline); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline '"+pipeline.Name+"' already exists")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline", err)
		}
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:          resources.repo,
		references:    resources.references,
		hasReferences: resources.hasReferences,
		stages:        resources.stages,
		hasStages:     resources.hasStages,
	})
}

// bindApplicationIfUnbound sets application identity only when the pipeline has none.
// Rebinding or clearing an existing application is rejected.
func (s Service) bindApplicationIfUnbound(ctx context.Context, projectId string, pipeline *model.Pipeline, applicationId string) (bool, error) {
	if pipeline.Kind != model.PipelineKindApplication {
		return false, apperror.New(apperror.KindValidation, "only application pipelines can bind an application")
	}
	id := applicationId
	if id == "" {
		return false, apperror.New(apperror.KindValidation, "application_id cannot be empty")
	}
	if pipeline.ApplicationId != nil {
		if *pipeline.ApplicationId == id {
			return false, nil
		}
		return false, apperror.New(apperror.KindValidation, "application binding cannot be changed once set")
	}
	application, err := s.applicationInProject(ctx, id, projectId)
	if err != nil {
		return false, err
	}
	pipeline.ApplicationId = &application.Id
	pipeline.ApplicationName = &application.Name
	return true, nil
}

func (s Service) DeletePipeline(ctx context.Context, userId string, projectId string, pipelineId string) error {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return err
	}
	deleteRecord := func(txCtx context.Context) error {
		if err := s.pipeline.DeletePipeline(txCtx, projectId, pipeline.Id); err != nil {
			if errors.Is(err, repository.ErrReferenced) {
				return apperror.New(apperror.KindValidation, "Pipeline is referenced and cannot be deleted")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline", err)
		}
		return nil
	}
	if pipeline.Kind == model.PipelineKindApplication {
		return s.runInTransaction(ctx, func(txCtx context.Context) error {
			if err := s.pipeline.LockApplicationPipeline(txCtx, projectId, pipeline.Id); err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return apperror.New(apperror.KindNotFound, "Pipeline "+pipeline.Id+" not found")
				}
				return apperror.Wrap(apperror.KindInternal, "Failed to lock application pipeline", err)
			}
			active, err := s.pipelineRuns.PipelineHasActiveRun(txCtx, projectId, pipeline.Id)
			if err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to check active pipeline runs", err)
			}
			if active {
				return apperror.New(apperror.KindConflict, "Application pipeline has unfinished runs. Wait for them to finish or cancel them before deleting it.")
			}
			return deleteRecord(txCtx)
		})
	}
	return deleteRecord(ctx)
}
