package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelineport "github.com/leoninew/pomelo-orbit/internal/application/pipeline/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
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

func (s Service) InstantiatePipeline(ctx context.Context, userId string, projectId string, templateId string, input pipelinedto.PipelineInstantiateInput) (pipelinedto.PipelineDetail, error) {
	template, err := s.loadPipelineForUser(ctx, userId, projectId, templateId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if template.Kind != model.PipelineKindTemplate {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "only template pipelines can be instantiated")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "name is required")
	}
	if err := s.ensurePipelineNameAvailable(ctx, projectId, model.PipelineKindApplication, name, ""); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	repo, err := s.globalRepository(ctx, input.RepositoryId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	var applicationId, applicationName *string
	if input.ApplicationId != nil {
		id := *input.ApplicationId
		if id == "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "application_id cannot be empty")
		}
		application, err := s.applicationInProject(ctx, id, projectId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		applicationId, applicationName = &application.Id, &application.Name
	}
	references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, template.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load template pipeline stage references", err)
	}
	if err := validateTemplatePipelineConfiguration(template, references); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	templateIdCopy, templateName, templateVersion := template.Id, template.Name, template.Version
	repositoryId, repositoryName := repo.Id, repo.Name
	pipelineId := idutil.NewId()
	stages, stageIdMap, err := clonePipelineStageReferences(references, pipelineId, projectId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	variables, err := remapPipelineVariableStageIds(template.VariableDeclarations, stageIdMap)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline := model.Pipeline{
		Id: pipelineId, ProjectId: &projectId, Kind: model.PipelineKindApplication,
		SourcePipelineId: &templateIdCopy, SourceTemplateName: &templateName, SourceTemplateVersion: &templateVersion,
		ApplicationId: applicationId, ApplicationName: applicationName, RepositoryId: &repositoryId, RepositoryName: &repositoryName,
		Name: name, Description: input.Description, VariableDeclarations: variables, Version: 1,
	}
	if len(input.ArtifactBindings) > 0 && applicationId == nil {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "artifact bindings require an application")
	}
	if err := applyPipelineArtifactBindings(stages, references, input.ArtifactBindings); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if _, err := s.applyVersionForkStrategy(ctx, projectId, &pipeline, input.VersionForkStrategy, input.FixedVersionId, false); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if _, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{
		repo:                  &repo,
		fixedVersionValidated: true,
	}); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if _, err := GetOrCreatePipelineSnapshot(txCtx, s.pipeline, projectId, template, model.Repository{}); err != nil {
			return err
		}
		if err := s.pipeline.CreateApplicationPipelineWithStages(txCtx, pipeline, stages); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return apperror.New(apperror.KindConflict, "Pipeline '"+pipeline.Name+"' already exists")
			}
			if errors.Is(err, repository.ErrMissingReference) {
				return apperror.New(apperror.KindValidation, "Archive registry does not exist")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to instantiate pipeline", err)
		}
		return nil
	}); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:      &repo,
		stages:    stages,
		hasStages: true,
	})
}

func applyPipelineArtifactBindings(stages []model.PipelineStage, references []model.PipelineStageReference, bindings []pipelinedto.PipelineArtifactBinding) error {
	if len(bindings) == 0 {
		return nil
	}
	if len(stages) != len(references) {
		return apperror.New(apperror.KindInternal, "pipeline stage references could not be materialized")
	}
	stageIndexByReferenceId := make(map[string]int, len(references))
	for index, reference := range references {
		stageIndexByReferenceId[reference.Id] = index
	}
	seen := make(map[string]struct{}, len(bindings))
	for _, binding := range bindings {
		stageId, artifactName := binding.StageId, strings.TrimSpace(binding.ArtifactName)
		componentName, err := optionalComponentName(stringPtr(binding.ComponentName))
		if err != nil || componentName == nil || stageId == "" || artifactName == "" {
			return apperror.New(apperror.KindValidation, "invalid pipeline artifact binding")
		}
		key := stageId + "\x00" + artifactName
		if _, exists := seen[key]; exists {
			return apperror.New(apperror.KindValidation, "pipeline artifact may only be bound once")
		}
		seen[key] = struct{}{}
		index, exists := stageIndexByReferenceId[stageId]
		if !exists {
			return apperror.New(apperror.KindValidation, "pipeline artifact binding stage does not exist")
		}
		artifacts, err := pipelineStageArtifacts(stages[index])
		if err != nil {
			return err
		}
		found := false
		for artifactIndex := range artifacts {
			if artifacts[artifactIndex].Name == artifactName {
				if artifacts[artifactIndex].Collector != "docker_image" {
					return apperror.New(apperror.KindValidation, "only docker_image artifacts can bind a component")
				}
				artifacts[artifactIndex].ComponentName = componentName
				found = true
				break
			}
		}
		if !found {
			return apperror.New(apperror.KindValidation, "pipeline artifact binding artifact does not exist")
		}
		items := make([]pipelinedto.ArtifactConfig, 0, len(artifacts))
		items = append(items, artifacts...)
		data, err := marshalPipelineStageArtifacts(items)
		if err != nil {
			return err
		}
		if data == nil {
			return apperror.New(apperror.KindValidation, "application pipeline stage artifacts are required")
		}
		stages[index].Artifacts = data
	}
	return nil
}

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
	nodes, stageViews, err := s.pipelineStageNodes(ctx, projectId, pipeline, opts)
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
	templateVariables, err := s.adoptedTemplateVariables(ctx, projectId, pipeline, stageViews)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	variables, err := variableview.PipelineStages(pipeline, stageViews, repo, templateVariables...)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	return pipelinedto.PipelineDetail{Pipeline: pipeline, StageNodes: nodes, Variables: variables}, nil
}

func (s Service) adoptedTemplateVariables(ctx context.Context, projectId string, pipeline model.Pipeline, stages []model.PipelineStage) ([]model.VariableDeclaration, error) {
	if pipeline.Kind != model.PipelineKindApplication || pipeline.SourcePipelineId == nil || pipeline.SourceTemplateVersion == nil {
		return nil, nil
	}
	snapshot, err := s.pipeline.PipelineSnapshotAtVersion(ctx, projectId, *pipeline.SourcePipelineId, *pipeline.SourceTemplateVersion)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil
		}
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load adopted template snapshot", err)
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

func (s Service) populateFixedVersionLabel(ctx context.Context, projectId string, pipeline *model.Pipeline) error {
	if pipeline.VersionForkStrategy == nil || *pipeline.VersionForkStrategy != model.VersionForkStrategyFixed || pipeline.FixedVersionId == nil {
		pipeline.FixedVersionLabel = nil
		return nil
	}
	version, err := s.application.Version(ctx, projectId, *pipeline.FixedVersionId)
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, "Fixed version not found")
	}
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load fixed version", err)
	}
	if pipeline.ApplicationId == nil || version.ApplicationId != *pipeline.ApplicationId {
		return apperror.New(apperror.KindValidation, "fixed_version_id must belong to pipeline application")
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
