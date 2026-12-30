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

func stageNodeDeletionDependency(nodes []model.PipelineStageNode, stageId string) (string, string, error) {
	targetName := ""
	for _, node := range nodes {
		if node.Id == stageId {
			targetName = node.Name
			break
		}
	}
	if targetName == "" {
		return "", "", nil
	}
	for _, node := range nodes {
		if node.Id == stageId {
			continue
		}
		dependsOn, err := dependsOnFromJSON(node.DependsOn)
		if err != nil {
			return "", "", err
		}
		for _, dependency := range dependsOn {
			if dependency == stageId {
				return targetName, node.Name, nil
			}
		}
	}
	return targetName, "", nil
}

func importNodeFields(template model.PipelineStageTemplate, input pipelinedto.PipelineStageImportInput) (string, string, string, error) {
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

func applyStageNodeUpdate(nodes []model.PipelineStageNode, stageId string, input pipelinedto.PipelineStageNodeUpdateInput) (bool, bool, error) {
	for index := range nodes {
		if nodes[index].Id != stageId {
			continue
		}
		changed := false
		if input.ArchiveBindings != nil {
			updated, err := applyArchiveBindings(&nodes[index], *input.ArchiveBindings)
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
			if nodes[index].Name != name {
				nodes[index].Name, changed = name, true
			}
		}
		if input.Image != nil {
			image := strings.TrimSpace(*input.Image)
			if image == "" {
				return false, true, apperror.New(apperror.KindValidation, "image is required")
			}
			if nodes[index].Image != image {
				nodes[index].Image, changed = image, true
			}
		}
		if input.Script != nil {
			script := strings.TrimSpace(*input.Script)
			if nodes[index].Script != script {
				nodes[index].Script, changed = script, true
			}
		}
		if input.Description != nil && nodes[index].Description != *input.Description {
			nodes[index].Description, changed = *input.Description, true
		}
		if input.DependsOn != nil {
			dependsOn, err := marshalDependsOn(*input.DependsOn)
			if err != nil {
				return false, true, err
			}
			if nodes[index].DependsOn != dependsOn {
				nodes[index].DependsOn, changed = dependsOn, true
			}
		}
		if input.SortOrder != nil {
			if *input.SortOrder < 0 {
				return false, true, apperror.New(apperror.KindValidation, "sort_order must not be negative")
			}
			if nodes[index].SortOrder != *input.SortOrder {
				nodes[index].SortOrder, changed = *input.SortOrder, true
			}
		}
		return changed, true, nil
	}
	return false, false, nil
}

func removeStageNode(nodes []model.PipelineStageNode, stageId string) ([]model.PipelineStageNode, bool) {
	remaining := make([]model.PipelineStageNode, 0, len(nodes))
	found := false
	for _, node := range nodes {
		if node.Id == stageId {
			found = true
			continue
		}
		remaining = append(remaining, node)
	}
	return remaining, found
}

func clonePipelineStageNodes(templateNodes []model.PipelineStageNode, pipelineId string) ([]model.PipelineStageNode, map[string]string, error) {
	idMap := make(map[string]string, len(templateNodes))
	for _, node := range templateNodes {
		if node.Id == "" || node.SourceTemplateStageId == nil || *node.SourceTemplateStageId == "" || node.SourceTemplateStageVersion == nil || *node.SourceTemplateStageVersion <= 0 {
			return nil, nil, apperror.New(apperror.KindValidation, "template pipeline stage reference source snapshot is required")
		}
		idMap[node.Id] = idutil.NewId()
	}
	result := make([]model.PipelineStageNode, 0, len(templateNodes))
	for _, node := range templateNodes {
		dependsOn, err := dependsOnFromJSON(node.DependsOn)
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
		if strings.TrimSpace(node.Artifacts) == "" {
			return nil, nil, apperror.New(apperror.KindValidation, "template pipeline stage reference artifacts are required")
		}
		sourceId := *node.SourceTemplateStageId
		sourceName := stringOrEmpty(node.SourceTemplateStageName)
		sourceVersion := *node.SourceTemplateStageVersion
		sourceDesc := stringOrEmpty(node.SourceTemplateStageDescription)
		result = append(result, model.PipelineStageNode{
			Id:                             idMap[node.Id],
			PipelineId:                     pipelineId,
			SourceTemplateStageId:          &sourceId,
			SourceTemplateStageName:        &sourceName,
			SourceTemplateStageVersion:     &sourceVersion,
			SourceTemplateStageDescription: &sourceDesc,
			Name:                           node.Name,
			Image:                          node.Image,
			Script:                         node.Script,
			Description:                    node.Description,
			Artifacts:                      node.Artifacts,
			DependsOn:                      dependsOnData,
			SortOrder:                      node.SortOrder,
		})
	}
	return result, idMap, nil
}
