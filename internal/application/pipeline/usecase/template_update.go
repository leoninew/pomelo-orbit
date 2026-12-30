package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	pipelineTemplateUpdateStatusUpdate = "update"
	pipelineTemplateUpdateStatusAdded  = "added"
	pipelineTemplateUpdateStatusKeep   = "keep"
)

func (s Service) PipelineTemplateUpdatePreviewForUser(ctx context.Context, userId, projectId, pipelineId string) (pipelinedto.PipelineTemplateUpdatePreview, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineTemplateUpdatePreview{}, err
	}
	return s.pipelineTemplateUpdatePreview(ctx, projectId, pipeline)
}

func (s Service) ApplyPipelineTemplateUpdate(ctx context.Context, userId, projectId, pipelineId string, input pipelinedto.PipelineTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error) {
	pipeline, err := s.loadPipelineForUser(ctx, userId, projectId, pipelineId)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if pipeline.Kind != model.PipelineKindApplication || pipeline.SourcePipelineId == nil || pipeline.SourceTemplateVersion == nil {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindValidation, "only application pipelines created from a template can be updated")
	}
	if pipeline.Version != input.ExpectedPipelineVersion || *pipeline.SourceTemplateVersion != input.ExpectedSourceTemplateVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "Pipeline changed; reload the template update preview")
	}
	template, err := s.pipeline.Pipeline(ctx, projectId, *pipeline.SourcePipelineId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "source template pipeline no longer exists")
		}
		return pipelinedto.PipelineDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load source template pipeline", err)
	}
	preview, nodes, variables, err := s.buildPipelineTemplateUpdate(ctx, projectId, pipeline, template)
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if !preview.Available || len(preview.Conflicts) != 0 || preview.TargetSourceTemplateVersion != input.TargetSourceTemplateVersion {
		return pipelinedto.PipelineDetail{}, apperror.New(apperror.KindConflict, "template update preview is no longer applicable")
	}
	pipeline.SourceTemplateName = stringPtr(template.Name)
	pipeline.SourceTemplateVersion = intPtr(template.Version)
	pipeline.VariableDeclarations = variables
	pipeline.Version++
	for index := range nodes {
		nodes[index].PipelineId = pipeline.Id
	}
	repo, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, pipeline, nodes, pipelineValidationOptions{})
	if err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if _, err := GetOrCreatePipelineSnapshot(txCtx, s.pipeline, projectId, template, model.Repository{}); err != nil {
			return err
		}
		if err := s.pipeline.UpdateApplicationPipelineWithStageNodesIfVersion(txCtx, projectId, pipeline, nodes, input.ExpectedPipelineVersion); err != nil {
			if errors.Is(err, repository.ErrStateConflict) {
				return apperror.New(apperror.KindConflict, "Pipeline changed; reload the template update preview")
			}
			if errors.Is(err, repository.ErrDuplicate) {
				return apperror.New(apperror.KindConflict, "Pipeline '"+pipeline.Name+"' already exists")
			}
			if errors.Is(err, repository.ErrMissingReference) {
				return apperror.New(apperror.KindValidation, "Archive registry does not exist")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to update application pipeline", err)
		}
		return nil
	}); err != nil {
		return pipelinedto.PipelineDetail{}, err
	}
	return s.pipelineDetailWithOptions(ctx, projectId, pipeline, pipelineDetailOptions{
		repo:     repo,
		nodes:    nodes,
		hasNodes: true,
	})
}

func (s Service) pipelineTemplateUpdatePreview(ctx context.Context, projectId string, pipeline model.Pipeline) (pipelinedto.PipelineTemplateUpdatePreview, error) {
	if pipeline.Kind != model.PipelineKindApplication || pipeline.SourcePipelineId == nil || pipeline.SourceTemplateVersion == nil {
		return pipelinedto.PipelineTemplateUpdatePreview{}, apperror.New(apperror.KindValidation, "only application pipelines created from a template can be updated")
	}
	template, err := s.pipeline.Pipeline(ctx, projectId, *pipeline.SourcePipelineId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return pipelinedto.PipelineTemplateUpdatePreview{Available: false, Conflicts: []string{"source template pipeline no longer exists"}}, nil
		}
		return pipelinedto.PipelineTemplateUpdatePreview{}, apperror.Wrap(apperror.KindInternal, "Failed to load source template pipeline", err)
	}
	preview, _, _, err := s.buildPipelineTemplateUpdate(ctx, projectId, pipeline, template)
	return preview, err
}

func (s Service) buildPipelineTemplateUpdate(ctx context.Context, projectId string, pipeline, template model.Pipeline) (pipelinedto.PipelineTemplateUpdatePreview, []model.PipelineStageNode, string, error) {
	preview := pipelinedto.PipelineTemplateUpdatePreview{
		Available: true, ExpectedPipelineVersion: pipeline.Version, ExpectedSourceTemplateVersion: valueOrZero(pipeline.SourceTemplateVersion),
		TargetSourceTemplateVersion: template.Version, SourceTemplateName: template.Name,
	}
	if template.Kind != model.PipelineKindTemplate {
		preview.Available = false
		preview.Conflicts = []string{"source pipeline is not a template pipeline"}
		return preview, nil, "", nil
	}
	if template.Version == *pipeline.SourceTemplateVersion {
		preview.Available = false
		return preview, nil, "", nil
	}
	if template.Version < *pipeline.SourceTemplateVersion {
		preview.Available = false
		preview.Conflicts = []string{"source template version cannot move backwards"}
		return preview, nil, "", nil
	}
	oldSnapshot, err := s.pipeline.PipelineSnapshotAtVersion(ctx, projectId, template.Id, *pipeline.SourceTemplateVersion)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			preview.Available = false
			preview.Conflicts = []string{"adopted template version snapshot is missing"}
			return preview, nil, "", nil
		}
		return preview, nil, "", apperror.Wrap(apperror.KindInternal, "Failed to load adopted template snapshot", err)
	}
	oldStages, err := snapshotStages(oldSnapshot.StagesSnapshot)
	if err != nil {
		return preview, nil, "", err
	}
	oldVariables, err := snapshotVariables(oldSnapshot.VariablesSnapshot)
	if err != nil {
		return preview, nil, "", err
	}
	templateNodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, template.Id)
	if err != nil {
		return preview, nil, "", apperror.Wrap(apperror.KindInternal, "Failed to load source template stage nodes", err)
	}
	if _, err := s.validatePipelineConfigurationWithOptions(ctx, projectId, template, templateNodes, pipelineValidationOptions{}); err != nil {
		return preview, nil, "", err
	}
	currentNodes, err := s.pipeline.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		return preview, nil, "", apperror.Wrap(apperror.KindInternal, "Failed to load application pipeline stage nodes", err)
	}
	mergedNodes, stageUpdates, conflicts, err := mergeApplicationStages(currentNodes, templateNodes, oldStages)
	if err != nil {
		return preview, nil, "", err
	}
	preview.Stages = stageUpdates
	preview.Conflicts = append(preview.Conflicts, conflicts...)
	variables, variableUpdates, variableConflicts, err := mergeApplicationVariables(pipeline.VariableDeclarations, template.VariableDeclarations, oldVariables, oldStages, templateNodes, mergedNodes)
	if err != nil {
		return preview, nil, "", err
	}
	preview.Variables = variableUpdates
	preview.Conflicts = append(preview.Conflicts, variableConflicts...)
	preview.Available = len(preview.Conflicts) == 0
	return preview, mergedNodes, variables, nil
}

func mergeApplicationStages(current []model.PipelineStageNode, templateNodes []model.PipelineStageNode, old []model.StageDefinition) ([]model.PipelineStageNode, []pipelinedto.PipelineTemplateStageUpdate, []string, error) {
	currentBySource := make(map[string]model.PipelineStageNode, len(current))
	for _, stage := range current {
		if stage.SourceTemplateStageId != nil && *stage.SourceTemplateStageId != "" {
			if _, exists := currentBySource[*stage.SourceTemplateStageId]; exists {
				continue
			}
			currentBySource[*stage.SourceTemplateStageId] = stage
		}
	}
	templateNodeBySource := make(map[string]model.PipelineStageNode, len(templateNodes))
	conflicts := []string{}
	for _, node := range templateNodes {
		sourceId := stringOrEmpty(node.SourceTemplateStageId)
		nodeVersion := valueOrZero(node.SourceTemplateStageVersion)
		if previous, exists := templateNodeBySource[sourceId]; exists && valueOrZero(previous.SourceTemplateStageVersion) == nodeVersion && !sameStageNodeContent(previous, node) {
			conflicts = append(conflicts, "template contains conflicting references for stage "+sourceId)
			continue
		}
		if previous, exists := templateNodeBySource[sourceId]; !exists || valueOrZero(previous.SourceTemplateStageVersion) < nodeVersion {
			templateNodeBySource[sourceId] = node
		}
	}
	oldBySource := make(map[string]model.StageDefinition, len(old))
	for _, stage := range old {
		if stage.SourceTemplateStageId != "" {
			oldBySource[stage.SourceTemplateStageId] = stage
		}
	}
	updates := make([]pipelinedto.PipelineTemplateStageUpdate, 0, len(current)+len(templateNodes))
	merged := make([]model.PipelineStageNode, 0, len(current)+len(templateNodes))
	seen := make(map[string]struct{}, len(current))
	for _, stage := range current {
		if stage.SourceTemplateStageId == nil || *stage.SourceTemplateStageId == "" {
			conflicts = append(conflicts, "application stage "+stage.Name+" has no template source")
			merged = append(merged, stage)
			continue
		}
		sourceId := *stage.SourceTemplateStageId
		target, exists := templateNodeBySource[sourceId]
		if !exists {
			conflicts = append(conflicts, "template stage removed: "+sourceId)
			merged = append(merged, stage)
			continue
		}
		seen[sourceId] = struct{}{}
		currentVersion := valueOrZero(stage.SourceTemplateStageVersion)
		targetVersion := valueOrZero(target.SourceTemplateStageVersion)
		status := pipelineTemplateUpdateStatusKeep
		contentChangedAtSameVersion := false
		if oldStage, exists := oldBySource[sourceId]; exists && targetVersion == currentVersion {
			contentChangedAtSameVersion = stageNodeDiffersFromSnapshot(target, oldStage)
		}
		if targetVersion > currentVersion || (targetVersion == currentVersion && contentChangedAtSameVersion) {
			stage.Image, stage.Script, stage.Description = target.Image, target.Script, target.Description
			stage.SourceTemplateStageName = stringPtr(stringOrEmpty(target.SourceTemplateStageName))
			stage.SourceTemplateStageDescription = stringPtr(stringOrEmpty(target.SourceTemplateStageDescription))
			stage.SourceTemplateStageVersion = intPtr(targetVersion)
			mergedArtifacts, err := mergeTemplateStageArtifacts(target.Artifacts, stage.Artifacts)
			if apperror.IsKind(err, apperror.KindConflict) {
				conflicts = append(conflicts, err.Error())
				merged = append(merged, currentBySource[sourceId])
				continue
			}
			if err != nil {
				return nil, nil, nil, err
			}
			stage.Artifacts = mergedArtifacts
			status = pipelineTemplateUpdateStatusUpdate
		}
		updates = append(updates, pipelinedto.PipelineTemplateStageUpdate{StageId: stage.Id, SourceTemplateStageId: sourceId, Status: status, CurrentVersion: currentVersion, TargetVersion: targetVersion})
		merged = append(merged, stage)
	}
	stageIdBySource := make(map[string]string, len(currentBySource)+len(templateNodeBySource))
	for sourceId, stage := range currentBySource {
		stageIdBySource[sourceId] = stage.Id
	}
	for sourceId := range templateNodeBySource {
		if _, exists := stageIdBySource[sourceId]; !exists {
			stageIdBySource[sourceId] = idutil.NewId()
		}
	}
	stageIdByTemplateNode := make(map[string]string, len(templateNodes))
	for _, node := range templateNodes {
		stageIdByTemplateNode[node.Id] = stageIdBySource[stringOrEmpty(node.SourceTemplateStageId)]
	}
	for _, node := range templateNodes {
		sourceId := stringOrEmpty(node.SourceTemplateStageId)
		if _, exists := seen[sourceId]; exists {
			continue
		}
		if templateNodeBySource[sourceId].Id != node.Id {
			continue
		}
		id := stageIdBySource[sourceId]
		targetVersion := valueOrZero(node.SourceTemplateStageVersion)
		stage := model.PipelineStageNode{
			Id:                             id,
			Name:                           node.Name,
			Image:                          node.Image,
			Script:                         node.Script,
			Description:                    node.Description,
			SourceTemplateStageId:          stringPtr(sourceId),
			SourceTemplateStageName:        stringPtr(stringOrEmpty(node.SourceTemplateStageName)),
			SourceTemplateStageVersion:     intPtr(targetVersion),
			SourceTemplateStageDescription: stringPtr(stringOrEmpty(node.SourceTemplateStageDescription)),
			Artifacts:                      node.Artifacts,
			SortOrder:                      node.SortOrder,
		}
		dependencies, err := dependsOnFromJSON(node.DependsOn)
		if err != nil {
			conflicts = append(conflicts, "invalid dependencies for template stage "+sourceId)
			continue
		}
		for index, dependency := range dependencies {
			if mapped, exists := stageIdByTemplateNode[dependency]; exists {
				dependencies[index] = mapped
			}
		}
		dependsOnData, err := marshalDependsOn(dependencies)
		if err != nil {
			conflicts = append(conflicts, "invalid dependencies for template stage "+sourceId)
			continue
		}
		stage.DependsOn = dependsOnData
		updates = append(updates, pipelinedto.PipelineTemplateStageUpdate{StageId: id, SourceTemplateStageId: sourceId, Status: pipelineTemplateUpdateStatusAdded, TargetVersion: targetVersion})
		merged = append(merged, stage)
	}
	return merged, updates, conflicts, nil
}

func mergeApplicationVariables(currentJSON, targetJSON string, old []model.VariableDeclaration, oldStages []model.StageDefinition, templateNodes []model.PipelineStageNode, stages []model.PipelineStageNode) (string, []pipelinedto.PipelineTemplateVariableUpdate, []string, error) {
	current, err := pipelinevariable.VariableDeclarations(currentJSON)
	if err != nil {
		return "", nil, nil, err
	}
	target, err := pipelinevariable.VariableDeclarations(targetJSON)
	if err != nil {
		return "", nil, nil, err
	}
	oldByKey := variableBySourceKey(old, oldStages, templateNodes)
	currentByKey := make(map[string]model.VariableDeclaration, len(current))
	for _, item := range current {
		currentByKey[variableKey(item.Name, item.StageId)] = item
	}
	stageIdBySource := make(map[string]string, len(stages))
	sourceByTemplateNode := make(map[string]string, len(templateNodes))
	for _, stage := range stages {
		if stage.SourceTemplateStageId != nil {
			stageIdBySource[*stage.SourceTemplateStageId] = stage.Id
		}
	}
	for _, node := range templateNodes {
		sourceByTemplateNode[node.Id] = stringOrEmpty(node.SourceTemplateStageId)
	}
	oldSourceByTemplateNode := make(map[string]string, len(oldStages))
	for _, stage := range oldStages {
		if stage.SourceTemplateStageId != "" {
			oldSourceByTemplateNode[stage.Id] = stage.SourceTemplateStageId
		}
	}
	result := append([]model.VariableDeclaration(nil), current...)
	updates := []pipelinedto.PipelineTemplateVariableUpdate{}
	conflicts := []string{}
	seen := make(map[string]struct{}, len(target))
	for _, item := range target {
		sourceStageId := item.StageId
		appStageId := item.StageId
		if item.StageId != "" {
			sourceStageId = sourceByTemplateNode[item.StageId]
			appStageId = stageIdBySource[sourceStageId]
			if appStageId == "" {
				conflicts = append(conflicts, "template variable stage is not present: "+item.StageId)
				continue
			}
		}
		item.StageId = appStageId
		key := variableKey(item.Name, appStageId)
		seen[key] = struct{}{}
		oldItem, hadOld := oldByKey[variableKey(item.Name, sourceStageId)]
		currentItem, hadCurrent := currentByKey[key]
		status := pipelineTemplateUpdateStatusAdded
		if hadCurrent {
			status = pipelineTemplateUpdateStatusKeep
			if hadOld && reflect.DeepEqual(currentItem.Value, oldItem.Value) {
				replaceVariable(result, key, item)
				status = pipelineTemplateUpdateStatusUpdate
			}
		} else {
			result = append(result, item)
		}
		updates = append(updates, pipelinedto.PipelineTemplateVariableUpdate{Name: item.Name, StageId: item.StageId, Status: status, Current: fmt.Sprint(currentItem.Value), Target: fmt.Sprint(item.Value)})
	}
	for _, item := range old {
		stageId := item.StageId
		if sourceId := oldSourceByTemplateNode[item.StageId]; sourceId != "" {
			stageId = stageIdBySource[sourceId]
		}
		key := variableKey(item.Name, stageId)
		if _, exists := seen[key]; exists {
			continue
		}
		if _, exists := currentByKey[key]; exists {
			conflicts = append(conflicts, "template variable removed: "+item.Name)
		}
	}
	data, err := json.Marshal(result)
	if err != nil {
		return "", nil, nil, apperror.Wrap(apperror.KindInternal, "Invalid merged pipeline variables", err)
	}
	return string(data), updates, conflicts, nil
}

func variableBySourceKey(items []model.VariableDeclaration, oldStages []model.StageDefinition, templateNodes []model.PipelineStageNode) map[string]model.VariableDeclaration {
	refSourceById := make(map[string]string, len(templateNodes))
	for _, node := range templateNodes {
		refSourceById[node.Id] = stringOrEmpty(node.SourceTemplateStageId)
	}
	for _, stage := range oldStages {
		if stage.SourceTemplateStageId != "" {
			refSourceById[stage.Id] = stage.SourceTemplateStageId
		}
	}
	result := make(map[string]model.VariableDeclaration, len(items))
	for _, item := range items {
		stageId := item.StageId
		if sourceId, exists := refSourceById[stageId]; exists {
			stageId = sourceId
		}
		result[variableKey(item.Name, stageId)] = item
	}
	return result
}

func variableKey(name, stageId string) string { return strings.TrimSpace(name) + "\x00" + stageId }

func replaceVariable(items []model.VariableDeclaration, key string, replacement model.VariableDeclaration) {
	for index := range items {
		if variableKey(items[index].Name, items[index].StageId) == key {
			items[index] = replacement
			return
		}
	}
}

func sameStageNodeContent(left, right model.PipelineStageNode) bool {
	return left.Name == right.Name && left.Image == right.Image && left.Script == right.Script && left.Description == right.Description && left.Artifacts == right.Artifacts && left.DependsOn == right.DependsOn && left.SortOrder == right.SortOrder
}

func stageNodeDiffersFromSnapshot(node model.PipelineStageNode, snapshot model.StageDefinition) bool {
	targetArtifacts, err := templateStageArtifacts(node.Artifacts)
	if err != nil {
		return true
	}
	targetDependsOn, err := dependsOnFromJSON(node.DependsOn)
	if err != nil {
		return true
	}
	return node.Name != snapshot.Name || node.Image != snapshot.Image || node.Script != snapshot.Script || stringOrEmpty(node.SourceTemplateStageName) != snapshot.SourceTemplateStageName || valueOrZero(node.SourceTemplateStageVersion) != snapshot.SourceTemplateStageVersion || stringOrEmpty(node.SourceTemplateStageDescription) != snapshot.SourceTemplateStageDescription || node.Description != snapshot.Description || node.SortOrder != snapshot.SortOrder || !reflect.DeepEqual(targetArtifacts, snapshot.Artifacts) || !reflect.DeepEqual(targetDependsOn, snapshot.DependsOn)
}

func valueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func stringPtr(value string) *string { return &value }

func intPtr(value int) *int { return &value }
