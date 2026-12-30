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

func (s Service) ListPipelineStageTemplates(ctx context.Context, userId, projectId string, page, perPage int, search string) (repository.Page[pipelinedto.PipelineStageTemplateDetail], error) {
	projectId = strings.TrimSpace(projectId)
	search = strings.TrimSpace(search)
	if projectId == "" {
		return repository.Page[pipelinedto.PipelineStageTemplateDetail]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[pipelinedto.PipelineStageTemplateDetail]{}, err
	}
	pageOfStages, err := s.pipeline.ListPipelineStageTemplates(ctx, page, perPage, search)
	if err != nil {
		return repository.Page[pipelinedto.PipelineStageTemplateDetail]{}, apperror.Wrap(apperror.KindInternal, "Failed to list pipeline stages", err)
	}
	items := make([]pipelinedto.PipelineStageTemplateDetail, 0, len(pageOfStages.Items))
	for _, stage := range pageOfStages.Items {
		detail, err := pipelineStageTemplateDetail(stage)
		if err != nil {
			return repository.Page[pipelinedto.PipelineStageTemplateDetail]{}, err
		}
		items = append(items, detail)
	}
	return repository.Page[pipelinedto.PipelineStageTemplateDetail]{Items: items, Total: pageOfStages.Total, Page: pageOfStages.Page, PerPage: pageOfStages.PerPage}, nil
}

func (s Service) PipelineStageTemplateForUser(ctx context.Context, userId string, projectId string, stageId string) (pipelinedto.PipelineStageTemplateDetail, error) {
	stage, err := s.pipelineStageTemplateForUser(ctx, userId, projectId, stageId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	return pipelineStageTemplateDetail(stage)
}

func (s Service) CreatePipelineStageTemplate(ctx context.Context, userId string, input pipelinedto.PipelineStageTemplateCreateInput) (pipelinedto.PipelineStageTemplateDetail, error) {
	projectId := input.ProjectId
	if projectId == "" {
		return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	stage, err := pipelineStageTemplateFromInput(input.Name, input.Image, input.Script, input.Description, input.Artifacts)
	if err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	if err := s.ensurePipelineStageTemplateNameAvailable(ctx, stage.Name, ""); err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	if err := validatePipelineStageTemplate(stage); err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	if err := s.pipeline.CreatePipelineStageTemplate(ctx, stage); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+stage.Name+"' already exists")
		}
		return pipelinedto.PipelineStageTemplateDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to create pipeline stage", err)
	}
	return pipelineStageTemplateDetail(stage)
}

func (s Service) UpdatePipelineStageTemplate(ctx context.Context, userId string, projectId string, stageId string, input pipelinedto.PipelineStageTemplateUpdateInput) (pipelinedto.PipelineStageTemplateDetail, error) {
	if input.DependsOn != nil || input.SortOrder != nil || input.PipelineId != nil || input.VersionForkStrategy != nil || input.FixedVersionId != nil || input.ClearVersionForkStrategy {
		return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindValidation, "pipeline stage templates cannot contain pipeline configuration")
	}
	stage, err := s.pipelineStageTemplateForUser(ctx, userId, projectId, stageId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	changed := false
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindValidation, "name is required")
		}
		if err := s.ensurePipelineStageTemplateNameAvailable(ctx, name, stage.Id); err != nil {
			return pipelinedto.PipelineStageTemplateDetail{}, err
		}
		if stage.Name != name {
			stage.Name, changed = name, true
		}
	}
	if input.Image != nil {
		image := strings.TrimSpace(*input.Image)
		if image == "" {
			return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindValidation, "image is required")
		}
		if stage.Image != image {
			stage.Image, changed = image, true
		}
	}
	if input.Script != nil {
		script := strings.TrimSpace(*input.Script)
		if stage.Script != script {
			stage.Script, changed = script, true
		}
	}
	if input.Description != nil && stage.Description != *input.Description {
		stage.Description, changed = *input.Description, true
	}
	if input.Artifacts != nil {
		artifacts, err := marshalTemplateStageArtifacts(*input.Artifacts)
		if err != nil {
			return pipelinedto.PipelineStageTemplateDetail{}, err
		}
		if stage.Artifacts != artifacts {
			stage.Artifacts, changed = artifacts, true
		}
	}
	if changed {
		if stage.Version <= 0 {
			return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindValidation, "pipeline stage template version is required")
		}
		stage.Version++
		if err := validatePipelineStageTemplate(stage); err != nil {
			return pipelinedto.PipelineStageTemplateDetail{}, err
		}
		if err := s.pipeline.UpdatePipelineStageTemplate(ctx, stage); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineStageTemplateDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+stage.Name+"' already exists")
			}
			return pipelinedto.PipelineStageTemplateDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage", err)
		}
	}
	return pipelineStageTemplateDetail(stage)
}

func (s Service) DeletePipelineStageTemplate(ctx context.Context, userId string, projectId string, stageId string) error {
	stage, err := s.pipelineStageTemplateForUser(ctx, userId, projectId, stageId)
	if err != nil {
		return err
	}
	if err := s.pipeline.DeletePipelineStageTemplate(ctx, stage.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindValidation, "Pipeline stage template is referenced and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
	}
	return nil
}

func (s Service) pipelineStageTemplateForUser(ctx context.Context, userId string, projectId string, stageId string) (model.PipelineStageTemplate, error) {
	if projectId == "" {
		return model.PipelineStageTemplate{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.PipelineStageTemplate{}, err
	}
	return s.loadPipelineStageTemplate(ctx, stageId)
}

func (s Service) loadPipelineStageTemplate(ctx context.Context, stageId string) (model.PipelineStageTemplate, error) {
	stage, err := s.pipeline.PipelineStageTemplate(ctx, stageId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.PipelineStageTemplate{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	if err != nil {
		return model.PipelineStageTemplate{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage", err)
	}
	if err := validatePipelineStageTemplate(stage); err != nil {
		return model.PipelineStageTemplate{}, err
	}
	return stage, nil
}

func (s Service) ensurePipelineStageTemplateNameAvailable(ctx context.Context, name, currentId string) error {
	existing, err := s.pipeline.PipelineStageTemplateByName(ctx, name)
	if err == nil && existing.Id != currentId {
		return apperror.New(apperror.KindConflict, "Pipeline stage '"+name+"' already exists")
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check pipeline stage name", err)
	}
	return nil
}

func pipelineStageTemplateFromInput(name, image, script, description string, inputArtifacts []pipelinedto.ArtifactConfig) (model.PipelineStageTemplate, error) {
	name, image, script = strings.TrimSpace(name), strings.TrimSpace(image), strings.TrimSpace(script)
	if name == "" || image == "" {
		return model.PipelineStageTemplate{}, apperror.New(apperror.KindValidation, "name and image are required")
	}
	artifacts, err := marshalTemplateStageArtifacts(inputArtifacts)
	if err != nil {
		return model.PipelineStageTemplate{}, err
	}
	stage := model.PipelineStageTemplate{
		Id:          idutil.NewId(),
		Name:        name,
		Image:       image,
		Script:      script,
		Description: description,
		Version:     1,
		Artifacts:   artifacts,
	}
	if err := validatePipelineStageTemplate(stage); err != nil {
		return model.PipelineStageTemplate{}, err
	}
	return stage, nil
}

func pipelineStageTemplateDetail(stage model.PipelineStageTemplate) (pipelinedto.PipelineStageTemplateDetail, error) {
	artifacts, err := templateStageArtifacts(stage.Artifacts)
	if err != nil {
		return pipelinedto.PipelineStageTemplateDetail{}, err
	}
	items := make([]pipelinedto.ArtifactConfig, 0, len(artifacts))
	for _, artifact := range artifacts {
		items = append(items, pipelinedto.ArtifactConfig{Name: artifact.Name, Collector: artifact.Collector, Reference: artifact.Reference, Command: artifact.Command, Format: artifact.Format})
	}
	return pipelinedto.PipelineStageTemplateDetail{Stage: stage, Artifacts: items}, nil
}

func marshalTemplateStageArtifacts(input []pipelinedto.ArtifactConfig) (string, error) {
	for _, artifact := range input {
		if artifact.ComponentName != nil {
			return "", apperror.New(apperror.KindValidation, "pipeline stage template artifacts cannot contain component_name")
		}
	}
	return marshalPipelineStageArtifacts(input)
}

func templateStageArtifacts(artifactsJSON string) ([]model.ArtifactConfig, error) {
	if strings.TrimSpace(artifactsJSON) == "" {
		return []model.ArtifactConfig{}, nil
	}
	artifacts, err := stageNodeArtifacts(artifactsJSON)
	if err != nil {
		return nil, err
	}
	for _, artifact := range artifacts {
		if artifact.ComponentName != nil {
			return nil, apperror.New(apperror.KindValidation, "pipeline stage template artifacts cannot contain component_name")
		}
	}
	return artifacts, nil
}

func templateStageArtifactsJSON(template model.PipelineStageTemplate) (string, error) {
	if _, err := templateStageArtifacts(template.Artifacts); err != nil {
		return "", err
	}
	if strings.TrimSpace(template.Artifacts) == "" {
		return "[]", nil
	}
	return template.Artifacts, nil
}

func mergeTemplateStageArtifacts(templateArtifactsJSON string, existingJSON string) (string, error) {
	artifacts, err := templateStageArtifacts(templateArtifactsJSON)
	if err != nil {
		return "", err
	}
	existingArtifacts, err := stageNodeArtifacts(existingJSON)
	if err != nil {
		return "", err
	}
	mappings := make(map[string]model.ArtifactConfig, len(existingArtifacts))
	for _, artifact := range existingArtifacts {
		if artifact.Collector == "docker_image" {
			mappings[artifact.Name] = artifact
		}
	}
	items := make([]pipelinedto.ArtifactConfig, 0, len(artifacts))
	for _, artifact := range artifacts {
		previous := mappings[artifact.Name]
		artifact.ComponentName = previous.ComponentName
		if artifact.Collector == "docker_image" {
			artifact.RegistryId, artifact.ImageName = previous.RegistryId, previous.ImageName
			delete(mappings, artifact.Name)
		}
		items = append(items, artifact)
	}
	for _, previous := range existingArtifacts {
		if mappings[previous.Name].RegistryId != nil {
			return "", apperror.New(apperror.KindConflict, "Template removes or changes archived image output: "+previous.Name+". Clear the archive binding before applying the update.")
		}
	}
	return marshalPipelineStageArtifacts(items)
}
