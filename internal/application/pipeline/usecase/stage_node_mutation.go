package pipelinesvc

import (
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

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
