package pipelinesvc

import (
	"context"
	"errors"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ImportPipelineStage(ctx context.Context, userId string, projectId string, pipelineId string, input pipelinedto.PipelineStageImportInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	template, err := s.loadPipelineStageTemplate(ctx, projectId, input.SourceTemplateStageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	name, description, dependsOn, err := importNodeFields(template, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	templateCache := map[string]*model.PipelineStage{template.Id: &template}
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		artifacts, err := templateStageArtifactsJSON(template)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		references = append(references, model.PipelineStageReference{Id: idutil.NewId(), PipelineId: pipeline.Id, SourceTemplateStageId: template.Id, SourceTemplateStageName: template.Name, SourceTemplateStageVersion: requiredStageVersion(template), SourceTemplateStageDescription: template.Description, Name: name, Image: template.Image, Script: template.Script, Description: description, Artifacts: artifacts, DependsOn: dependsOn, SortOrder: input.SortOrder})
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+name+"' already exists")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to import pipeline stage", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
			templateCache: templateCache,
		})
	}
	if pipeline.Kind != model.PipelineKindApplication {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "unknown pipeline kind")
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	pipelineIdCopy, sourceId, sourceName, sourceDescription := pipeline.Id, template.Id, template.Name, template.Description
	version := requiredStageVersion(template)
	artifacts, err := templateStageArtifactsJSON(template)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	stages = append(stages, model.PipelineStage{Id: idutil.NewId(), ProjectId: projectId, Kind: model.PipelineStageKindApplication, PipelineId: &pipelineIdCopy, Name: name, Image: template.Image, Script: template.Script, Description: description, SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageVersion: &version, SourceTemplateStageDescription: &sourceDescription, Artifacts: &artifacts, DependsOn: &dependsOn, SortOrder: input.SortOrder})
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage '"+name+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to import pipeline stage", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:          repo,
		stages:        stages,
		hasStages:     true,
		templateCache: templateCache,
	})
}

func (s Service) UpdatePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		if input.Image != nil || input.Script != nil || input.ArchiveBindings != nil {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "template pipeline stage references only accept name, description, dependencies, and sort order")
		}
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		changed, found, err := applyTemplateReferenceUpdate(references, stageId, input)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if !found {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if changed {
			pipeline.Version++
			if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
				if errors.Is(err, repository.ErrDuplicate) {
					return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
				}
				return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage", err)
			}
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
		})
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	changed, found, err := applyApplicationStageUpdate(stages, stageId, input)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if changed {
		pipeline.Version++
		if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
			}
			if errors.Is(err, repository.ErrMissingReference) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage", err)
		}
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:      repo,
		stages:    stages,
		hasStages: true,
	})
}

func (s Service) DeletePipelineStageNode(ctx context.Context, userId string, projectId string, pipelineId string, stageId string) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		stageName, dependentStageName, err := templateStageDeletionDependency(references, stageId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if stageName == "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		if dependentStageName != "" {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Cannot delete stage "+stageName+" because stage "+dependentStageName+" depends on it")
		}
		remaining, found := removeTemplateReference(references, stageId)
		if !found {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
		}
		pipeline.VariableDeclarations, err = removePipelineVariablesForStage(pipeline.VariableDeclarations, stageId)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		if err := validateTemplatePipelineConfiguration(pipeline, remaining); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, remaining); err != nil {
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    remaining,
			hasReferences: true,
		})
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	stageName, dependentStageName, err := applicationStageDeletionDependency(stages, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if stageName == "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	if dependentStageName != "" {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Cannot delete stage "+stageName+" because stage "+dependentStageName+" depends on it")
	}
	remaining, found := removeApplicationStage(stages, stageId)
	if !found {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	pipeline.VariableDeclarations, err = removePipelineVariablesForStage(pipeline.VariableDeclarations, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	mappings, err := componentMappingsForStages(remaining)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if len(mappings) == 0 {
		pipeline.VersionForkStrategy, pipeline.FixedVersionId, pipeline.FixedVersionLabel = nil, nil, nil
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, remaining, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, remaining); err != nil {
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to delete pipeline stage", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:      repo,
		stages:    remaining,
		hasStages: true,
	})
}

func (s Service) PipelineStageTemplateUpdatePreview(ctx context.Context, userId string, projectId string, pipelineId string, stageId string) (pipelinedto.PipelineStageTemplateUpdatePreview, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
	}
	target, err := s.loadStageNodeTarget(ctx, projectId, pipeline, stageId)
	if err != nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
	}
	if target.template == nil {
		return pipelinedto.PipelineStageTemplateUpdatePreview{Available: false, Node: target.node}, nil
	}
	template := *target.template
	if template.Version == nil || *template.Version <= target.node.Node.SourceTemplateStageVersion {
		return pipelinedto.PipelineStageTemplateUpdatePreview{Available: false, Node: target.node, CurrentTemplate: template}, nil
	}
	differences := templateDifferences(target.node.Node, template)
	if pipeline.Kind == model.PipelineKindApplication {
		if _, err := mergeTemplateStageArtifacts(template, target.node.Node.Artifacts); err != nil {
			return pipelinedto.PipelineStageTemplateUpdatePreview{}, err
		}
	}
	return pipelinedto.PipelineStageTemplateUpdatePreview{
		Available:                     true,
		Node:                          target.node,
		CurrentTemplate:               template,
		ExpectedSourceTemplateVersion: target.node.Node.SourceTemplateStageVersion,
		TargetTemplateVersion:         *template.Version,
		Differences:                   differences,
	}, nil
}

func (s Service) ApplyPipelineStageTemplateUpdate(ctx context.Context, userId string, projectId string, pipelineId string, stageId string, input pipelinedto.PipelineStageTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	target, err := s.loadStageNodeTarget(ctx, projectId, pipeline, stageId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if target.node.Node.SourceTemplateStageVersion != input.ExpectedSourceTemplateStageVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage source version changed; reload the template update preview")
	}
	if target.template == nil {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindNotFound, "Pipeline stage template not found")
	}
	template := *target.template
	if template.Version == nil || *template.Version != input.TargetTemplateStageVersion || *template.Version <= target.node.Node.SourceTemplateStageVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage template version changed; reload the template update preview")
	}
	templateCache := map[string]*model.PipelineStage{template.Id: &template}
	if pipeline.Kind == model.PipelineKindTemplate {
		references := target.references
		artifacts, err := templateStageArtifactsJSON(template)
		if err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		references[target.index].Image = template.Image
		references[target.index].Script = template.Script
		references[target.index].Artifacts = artifacts
		references[target.index].SourceTemplateStageName = template.Name
		references[target.index].SourceTemplateStageDescription = template.Description
		references[target.index].SourceTemplateStageVersion = *template.Version
		if err := validateTemplatePipelineConfiguration(pipeline, references); err != nil {
			return pipelinedto.PipelineDetail{}, err
		}
		pipeline.Version++
		if err := s.pipeline.UpdateTemplatePipelineWithReferences(ctx, projectId, pipeline, references); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
			}
			return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage template", err)
		}
		return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
			references:    references,
			hasReferences: true,
			templateCache: templateCache,
		})
	}
	stages := target.stages
	artifacts, err := mergeTemplateStageArtifacts(template, stages[target.index].Artifacts)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	stages[target.index].Image = template.Image
	stages[target.index].Script = template.Script
	stages[target.index].Artifacts = artifacts
	stages[target.index].SourceTemplateStageName = stringPtr(template.Name)
	stages[target.index].SourceTemplateStageDescription = stringPtr(template.Description)
	version := *template.Version
	stages[target.index].SourceTemplateStageVersion = &version
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, stages, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	pipeline.Version++
	if err := s.pipeline.UpdateApplicationPipelineWithStages(ctx, projectId, pipeline, stages); err != nil {
		if errors.Is(err, repository.ErrMissingReference) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "Archive registry does not exist")
		}
		if errors.Is(err, repository.ErrDuplicate) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline stage name already exists")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update pipeline stage template", err)
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:          repo,
		stages:        stages,
		hasStages:     true,
		templateCache: templateCache,
	})
}

type stageNodeTarget struct {
	node       pipelinedto.PipelineStageNodeDetail
	template   *model.PipelineStage
	index      int
	references []model.PipelineStageReference
	stages     []model.PipelineStage
}

func (s Service) loadStageNodeTarget(ctx context.Context, projectId string, pipeline model.Pipeline, stageId string) (stageNodeTarget, error) {
	if pipeline.Kind == model.PipelineKindTemplate {
		references, err := s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
		if err != nil {
			return stageNodeTarget{}, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
		}
		for index, reference := range references {
			if reference.Id != stageId {
				continue
			}
			template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, reference.SourceTemplateStageId)
			if err != nil {
				return stageNodeTarget{}, err
			}
			node, err := referenceNodeDetailWithTemplate(reference, template)
			if err != nil {
				return stageNodeTarget{}, err
			}
			return stageNodeTarget{node: node, template: template, index: index, references: references}, nil
		}
		return stageNodeTarget{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
	}
	stages, err := s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
	if err != nil {
		return stageNodeTarget{}, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
	}
	for index, stage := range stages {
		if stage.Id != stageId {
			continue
		}
		if stage.SourceTemplateStageId == nil {
			return stageNodeTarget{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, *stage.SourceTemplateStageId)
		if err != nil {
			return stageNodeTarget{}, err
		}
		node, err := applicationNodeDetailWithTemplate(stage, template)
		if err != nil {
			return stageNodeTarget{}, err
		}
		singleNode := []pipelinedto.PipelineStageNodeDetail{node}
		if err := s.populateArchiveRegistries(ctx, pipeline.Id, singleNode); err != nil {
			return stageNodeTarget{}, err
		}
		return stageNodeTarget{node: singleNode[0], template: template, index: index, stages: stages}, nil
	}
	return stageNodeTarget{}, apperror.New(apperror.KindNotFound, "Pipeline stage "+stageId+" not found")
}

func (s Service) loadOptionalPipelineStageTemplate(ctx context.Context, projectId string, templateId string) (*model.PipelineStage, error) {
	template, err := s.pipeline.PipelineStageTemplate(ctx, projectId, templateId)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage template", err)
	}
	return &template, nil
}

func removePipelineVariablesForStage(value, stageId string) (string, error) {
	variables, err := pipelinevariable.PipelineVariables(value)
	if err != nil {
		return "", err
	}
	variables, err = pipelinevariable.NormalizePipelineVariables(variables)
	if err != nil {
		return "", err
	}
	remaining := make([]map[string]any, 0, len(variables))
	for _, variable := range variables {
		if variable["stage_id"] == stageId {
			continue
		}
		remaining = append(remaining, variable)
	}
	return marshalPipelineVariables(remaining)
}

func templateStageDeletionDependency(references []model.PipelineStageReference, stageId string) (string, string, error) {
	targetId := stageId
	targetName := ""
	for _, reference := range references {
		if reference.Id == targetId {
			targetName = reference.Name
			break
		}
	}
	if targetName == "" {
		return "", "", nil
	}
	for _, reference := range references {
		if reference.Id == targetId {
			continue
		}
		dependsOn, err := dependsOnFromJSON(reference.DependsOn)
		if err != nil {
			return "", "", err
		}
		for _, dependency := range dependsOn {
			if dependency == targetId {
				return targetName, reference.Name, nil
			}
		}
	}
	return targetName, "", nil
}

func applicationStageDeletionDependency(stages []model.PipelineStage, stageId string) (string, string, error) {
	targetId := stageId
	targetName := ""
	for _, stage := range stages {
		if stage.Id == targetId {
			targetName = stage.Name
			break
		}
	}
	if targetName == "" {
		return "", "", nil
	}
	for _, stage := range stages {
		if stage.Id == targetId {
			continue
		}
		dependsOn, err := stageDependsOn(stage)
		if err != nil {
			return "", "", err
		}
		for _, dependency := range dependsOn {
			if dependency == targetId {
				return targetName, stage.Name, nil
			}
		}
	}
	return targetName, "", nil
}

func importNodeFields(template model.PipelineStage, input pipelinedto.PipelineStageImportInput) (string, string, string, error) {
	name, description := template.Name, template.Description
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		description = *input.Description
	}
	if name == "" || input.SortOrder < 0 {
		return "", "", "", apperror.New(apperror.KindValidation, "invalid pipeline stage node fields")
	}
	dependsOn, err := marshalDependsOn(input.DependsOn)
	if err != nil {
		return "", "", "", err
	}
	return name, description, dependsOn, nil
}

func (s Service) pipelineStageNodes(ctx context.Context, projectId string, pipeline model.Pipeline, opts pipelineDetailOptions) ([]pipelinedto.PipelineStageNodeDetail, []model.PipelineStage, error) {
	templateCache := opts.templateCache
	if templateCache == nil {
		templateCache = make(map[string]*model.PipelineStage)
	}
	if pipeline.Kind == model.PipelineKindTemplate {
		references := opts.references
		if !opts.hasReferences {
			var err error
			references, err = s.pipeline.TemplatePipelineStageReferences(ctx, projectId, pipeline.Id)
			if err != nil {
				return nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load pipeline stage references", err)
			}
		}
		nodes := make([]pipelinedto.PipelineStageNodeDetail, 0, len(references))
		stageViews := make([]model.PipelineStage, 0, len(references))
		for _, reference := range references {
			template, err := s.loadCachedPipelineStageTemplate(ctx, projectId, reference.SourceTemplateStageId, templateCache)
			if err != nil {
				return nil, nil, err
			}
			node, err := referenceNodeDetailWithTemplate(reference, template)
			if err != nil {
				return nil, nil, err
			}
			nodes = append(nodes, node)
			artifacts := reference.Artifacts
			stageViews = append(stageViews, model.PipelineStage{Id: reference.Id, Name: reference.Name, Image: reference.Image, Script: reference.Script, Artifacts: &artifacts})
		}
		return nodes, stageViews, nil
	}
	stages := opts.stages
	if !opts.hasStages {
		var err error
		stages, err = s.pipeline.ApplicationPipelineStages(ctx, projectId, pipeline.Id)
		if err != nil {
			return nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stages", err)
		}
	}
	nodes := make([]pipelinedto.PipelineStageNodeDetail, 0, len(stages))
	for _, stage := range stages {
		if stage.SourceTemplateStageId == nil {
			return nil, nil, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
		}
		template, err := s.loadCachedPipelineStageTemplate(ctx, projectId, *stage.SourceTemplateStageId, templateCache)
		if err != nil {
			return nil, nil, err
		}
		node, err := applicationNodeDetailWithTemplate(stage, template)
		if err != nil {
			return nil, nil, err
		}
		nodes = append(nodes, node)
	}
	if err := s.populateArchiveRegistries(ctx, pipeline.Id, nodes); err != nil {
		return nil, nil, err
	}
	return nodes, stages, nil
}

func (s Service) loadCachedPipelineStageTemplate(ctx context.Context, projectId string, templateId string, cache map[string]*model.PipelineStage) (*model.PipelineStage, error) {
	if cached, ok := cache[templateId]; ok {
		return cached, nil
	}
	template, err := s.loadOptionalPipelineStageTemplate(ctx, projectId, templateId)
	if err != nil {
		return nil, err
	}
	cache[templateId] = template
	return template, nil
}

func (s Service) populateArchiveRegistries(ctx context.Context, pipelineId string, nodes []pipelinedto.PipelineStageNodeDetail) error {
	var registries map[string]model.ArtifactRegistry
	for _, node := range nodes {
		for index := range node.Artifacts {
			output := &node.Artifacts[index]
			if output.RegistryId == nil {
				continue
			}
			if registries == nil {
				var err error
				registries, err = s.registries.ArtifactRegistriesByPipeline(ctx, pipelineId)
				if err != nil {
					return apperror.Wrap(apperror.KindInternal, "Failed to load pipeline archive registries", err)
				}
			}
			if registry, ok := registries[*output.RegistryId]; ok {
				output.RegistryName, output.RegistryHost, output.RegistryNamespace = &registry.Name, &registry.Host, &registry.Namespace
			}
		}
	}
	return nil
}

func referenceNodeDetailWithTemplate(reference model.PipelineStageReference, template *model.PipelineStage) (pipelinedto.PipelineStageNodeDetail, error) {
	dependsOn, err := dependsOnFromJSON(reference.DependsOn)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactData := reference.Artifacts
	artifacts, err := pipelineStageArtifacts(model.PipelineStage{Artifacts: &artifactData})
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactViews := make([]pipelinedto.StageArtifactDetail, 0, len(artifacts))
	for _, artifact := range artifacts {
		artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{ArtifactConfig: pipelinedto.ArtifactConfig{Name: artifact.Name, Collector: artifact.Collector, Reference: artifact.Reference, Command: artifact.Command, Format: artifact.Format}})
	}
	node := model.PipelineStageNode{Id: reference.Id, NodeType: model.PipelineStageNodeTypeTemplateReference, PipelineId: reference.PipelineId, Name: reference.Name, Image: reference.Image, Script: reference.Script, Description: reference.Description, DependsOn: reference.DependsOn, SortOrder: reference.SortOrder, SourceTemplateStageId: reference.SourceTemplateStageId, SourceTemplateStageName: reference.SourceTemplateStageName, SourceTemplateStageVersion: reference.SourceTemplateStageVersion, SourceTemplateStageDescription: reference.SourceTemplateStageDescription, Artifacts: &artifactData, CreatedAt: reference.CreatedAt, UpdatedAt: reference.UpdatedAt}
	return applyLatestTemplateStageVersion(pipelinedto.PipelineStageNodeDetail{Node: node, Artifacts: artifactViews, DependsOn: dependsOn}, template), nil
}

func applicationNodeDetailWithTemplate(stage model.PipelineStage, template *model.PipelineStage) (pipelinedto.PipelineStageNodeDetail, error) {
	if stage.PipelineId == nil || stage.SourceTemplateStageId == nil || stage.SourceTemplateStageName == nil || stage.SourceTemplateStageVersion == nil || stage.SourceTemplateStageDescription == nil || stage.DependsOn == nil {
		return pipelinedto.PipelineStageNodeDetail{}, apperror.New(apperror.KindValidation, "application pipeline stage source snapshot is required")
	}
	dependsOn, err := dependsOnFromJSON(*stage.DependsOn)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifacts, err := pipelineStageArtifacts(stage)
	if err != nil {
		return pipelinedto.PipelineStageNodeDetail{}, err
	}
	artifactViews := make([]pipelinedto.StageArtifactDetail, 0, len(artifacts))
	for _, artifact := range artifacts {
		artifactViews = append(artifactViews, pipelinedto.StageArtifactDetail{ArtifactConfig: artifact})
	}
	node := model.PipelineStageNode{Id: stage.Id, NodeType: model.PipelineStageNodeTypeApplication, PipelineId: *stage.PipelineId, Name: stage.Name, Image: stage.Image, Script: stage.Script, Description: stage.Description, DependsOn: *stage.DependsOn, SortOrder: stage.SortOrder, SourceTemplateStageId: *stage.SourceTemplateStageId, SourceTemplateStageName: *stage.SourceTemplateStageName, SourceTemplateStageVersion: *stage.SourceTemplateStageVersion, SourceTemplateStageDescription: *stage.SourceTemplateStageDescription, Artifacts: stage.Artifacts, CreatedAt: stage.CreatedAt, UpdatedAt: stage.UpdatedAt}
	return applyLatestTemplateStageVersion(pipelinedto.PipelineStageNodeDetail{Node: node, Artifacts: artifactViews, DependsOn: dependsOn}, template), nil
}

func applyLatestTemplateStageVersion(node pipelinedto.PipelineStageNodeDetail, template *model.PipelineStage) pipelinedto.PipelineStageNodeDetail {
	if template != nil && template.Version != nil && *template.Version > node.Node.SourceTemplateStageVersion {
		version := *template.Version
		node.LatestTemplateStageVersion = &version
	}
	return node
}

func templateDifferences(node model.PipelineStageNode, template model.PipelineStage) []pipelinedto.PipelineStageTemplateFieldDifference {
	candidates := []pipelinedto.PipelineStageTemplateFieldDifference{
		{Field: "name", Current: node.SourceTemplateStageName, Target: template.Name},
		{Field: "image", Current: node.Image, Target: template.Image},
		{Field: "script", Current: node.Script, Target: template.Script},
		{Field: "description", Current: node.SourceTemplateStageDescription, Target: template.Description},
		{Field: "artifacts", Current: artifactJSON(node.Artifacts), Target: artifactJSON(template.Artifacts)},
	}
	differences := make([]pipelinedto.PipelineStageTemplateFieldDifference, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Current != candidate.Target {
			differences = append(differences, candidate)
		}
	}
	return differences
}

func artifactJSON(value *string) string {
	if value == nil {
		return "[]"
	}
	return *value
}

func applyTemplateReferenceUpdate(references []model.PipelineStageReference, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (bool, bool, error) {
	for index := range references {
		if references[index].Id != stageId {
			continue
		}
		changed := false
		if input.Name != nil {
			name := strings.TrimSpace(*input.Name)
			if name == "" {
				return false, true, apperror.New(apperror.KindValidation, "name is required")
			}
			if references[index].Name != name {
				references[index].Name, changed = name, true
			}
		}
		if input.Description != nil && references[index].Description != *input.Description {
			references[index].Description, changed = *input.Description, true
		}
		if input.DependsOn != nil {
			dependsOn, err := marshalDependsOn(*input.DependsOn)
			if err != nil {
				return false, true, err
			}
			if references[index].DependsOn != dependsOn {
				references[index].DependsOn, changed = dependsOn, true
			}
		}
		if input.SortOrder != nil {
			if *input.SortOrder < 0 {
				return false, true, apperror.New(apperror.KindValidation, "sort_order must not be negative")
			}
			if references[index].SortOrder != *input.SortOrder {
				references[index].SortOrder, changed = *input.SortOrder, true
			}
		}
		return changed, true, nil
	}
	return false, false, nil
}

func applyApplicationStageUpdate(stages []model.PipelineStage, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (bool, bool, error) {
	for index := range stages {
		if stages[index].Id != stageId {
			continue
		}
		changed := false
		if input.ArchiveBindings != nil {
			updated, err := applyArchiveBindings(&stages[index], *input.ArchiveBindings)
			if err != nil {
				return false, true, err
			}
			changed = updated
		}
		if input.Name != nil {
			name := strings.TrimSpace(*input.Name)
			if name == "" {
				return false, true, apperror.New(apperror.KindValidation, "name is required")
			}
			if stages[index].Name != name {
				stages[index].Name, changed = name, true
			}
		}
		if input.Image != nil {
			image := strings.TrimSpace(*input.Image)
			if image == "" {
				return false, true, apperror.New(apperror.KindValidation, "image is required")
			}
			if stages[index].Image != image {
				stages[index].Image, changed = image, true
			}
		}
		if input.Script != nil {
			script := strings.TrimSpace(*input.Script)
			if stages[index].Script != script {
				stages[index].Script, changed = script, true
			}
		}
		if input.Description != nil && stages[index].Description != *input.Description {
			stages[index].Description, changed = *input.Description, true
		}
		if input.DependsOn != nil {
			dependsOn, err := marshalDependsOn(*input.DependsOn)
			if err != nil {
				return false, true, err
			}
			if stages[index].DependsOn == nil || *stages[index].DependsOn != dependsOn {
				stages[index].DependsOn, changed = &dependsOn, true
			}
		}
		if input.SortOrder != nil {
			if *input.SortOrder < 0 {
				return false, true, apperror.New(apperror.KindValidation, "sort_order must not be negative")
			}
			if stages[index].SortOrder != *input.SortOrder {
				stages[index].SortOrder, changed = *input.SortOrder, true
			}
		}
		return changed, true, nil
	}
	return false, false, nil
}

func removeTemplateReference(references []model.PipelineStageReference, stageId string) ([]model.PipelineStageReference, bool) {
	remaining := make([]model.PipelineStageReference, 0, len(references))
	found := false
	for _, reference := range references {
		if reference.Id == stageId {
			found = true
			continue
		}
		remaining = append(remaining, reference)
	}
	return remaining, found
}

func removeApplicationStage(stages []model.PipelineStage, stageId string) ([]model.PipelineStage, bool) {
	remaining := make([]model.PipelineStage, 0, len(stages))
	found := false
	for _, stage := range stages {
		if stage.Id == stageId {
			found = true
			continue
		}
		remaining = append(remaining, stage)
	}
	return remaining, found
}

func clonePipelineStageReferences(references []model.PipelineStageReference, pipelineId, projectId string) ([]model.PipelineStage, map[string]string, error) {
	idMap := make(map[string]string, len(references))
	for _, reference := range references {
		if reference.Id == "" || reference.SourceTemplateStageId == "" || reference.SourceTemplateStageVersion <= 0 {
			return nil, nil, apperror.New(apperror.KindValidation, "template pipeline stage reference source snapshot is required")
		}
		idMap[reference.Id] = idutil.NewId()
	}
	result := make([]model.PipelineStage, 0, len(references))
	for _, reference := range references {
		dependsOn, err := dependsOnFromJSON(reference.DependsOn)
		if err != nil {
			return nil, nil, err
		}
		for index, dependency := range dependsOn {
			mapped, exists := idMap[dependency]
			if !exists {
				return nil, nil, apperror.New(apperror.KindValidation, "Template stage dependency does not exist")
			}
			dependsOn[index] = mapped
		}
		dependsOnData, err := marshalDependsOn(dependsOn)
		if err != nil {
			return nil, nil, err
		}
		id, sourceId, sourceName, sourceDescription := idMap[reference.Id], reference.SourceTemplateStageId, reference.SourceTemplateStageName, reference.SourceTemplateStageDescription
		version, sortOrder := reference.SourceTemplateStageVersion, reference.SortOrder
		artifacts := reference.Artifacts
		if strings.TrimSpace(artifacts) == "" {
			return nil, nil, apperror.New(apperror.KindValidation, "template pipeline stage reference artifacts are required")
		}
		pipelineIdCopy := pipelineId
		result = append(result, model.PipelineStage{Id: id, ProjectId: projectId, Kind: model.PipelineStageKindApplication, PipelineId: &pipelineIdCopy, Name: reference.Name, Image: reference.Image, Script: reference.Script, Description: reference.Description, SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageVersion: &version, SourceTemplateStageDescription: &sourceDescription, Artifacts: &artifacts, DependsOn: &dependsOnData, SortOrder: sortOrder})
	}
	return result, idMap, nil
}
