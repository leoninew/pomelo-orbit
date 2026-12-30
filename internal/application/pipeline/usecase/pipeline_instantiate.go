package pipelinesvc

import (
	"context"
	"errors"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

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
