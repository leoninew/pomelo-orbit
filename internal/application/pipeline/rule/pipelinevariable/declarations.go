package pipelinevariable

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strings"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	templatex "github.com/leoninew/pomelo-orbit/internal/common/template"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// StageScopeId returns the stable identifier used for a Stage-scoped value.
func StageScopeId(stage model.StageDefinition) string {
	if stage.Id != "" {
		return stage.Id
	}
	return stage.Name
}

func declarationScopeKey(name, stageId string) string {
	return name + "\x00" + stageId
}

func declarationScopeId(declaration model.VariableDeclaration) string {
	return declaration.StageId
}

// RepositoryVariableDeclarations parses stored Repository variable overrides.
func RepositoryVariableDeclarations(value string) ([]model.VariableDeclaration, error) {
	variables, err := PipelineVariables(value)
	if err != nil {
		return nil, err
	}
	result := make([]model.VariableDeclaration, 0, len(variables))
	for _, raw := range variables {
		name, _ := raw["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" || IsPipelineBuiltinVariable(name) {
			continue
		}
		declaration, err := VariableDeclarationFromMap(raw, "repository")
		if err != nil {
			return nil, err
		}
		result = append(result, declaration)
	}
	return result, nil
}

func extractStageVariableDeclarations(stages []model.StageDefinition) ([]model.VariableDeclaration, error) {
	found := map[string]*model.VariableDeclaration{}
	references, err := ExtractStageVariableReferences(stages)
	if err != nil {
		return nil, err
	}
	for _, reference := range references {
		if IsPipelineBuiltinVariable(reference.Name) {
			continue
		}
		key := declarationScopeKey(reference.Name, reference.StageId)
		declaration, exists := found[key]
		if !exists {
			declaration = &model.VariableDeclaration{Name: reference.Name, Source: "pipeline_stage", Editable: true, StageId: reference.StageId, StageName: reference.StageName}
			found[key] = declaration
		}
		if reference.HasDefault {
			declaration.StageDefaults = append(declaration.StageDefaults, model.StageVariableDefault{StageId: reference.StageId, StageName: reference.StageName, Default: reference.Default})
		}
	}
	result := make([]model.VariableDeclaration, 0, len(found))
	for _, declaration := range found {
		result = append(result, *declaration)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Name != result[j].Name {
			return result[i].Name < result[j].Name
		}
		return result[i].StageId < result[j].StageId
	})
	return result, nil
}

// StageVariableReference identifies one Liquid reference in a Stage field.
type StageVariableReference struct {
	Name          string
	StageId       string
	StageName     string
	Field         string
	ArtifactName  string
	ArtifactIndex *int
	Default       any
	HasDefault    bool
}

// ExtractStageVariableReferences parses references in Scripts and Artifact
// configuration without deciding which value supplies each reference.
func ExtractStageVariableReferences(stages []model.StageDefinition) ([]StageVariableReference, error) {
	result := make([]StageVariableReference, 0)
	for _, stage := range stages {
		references, err := collectStageVariableReferences(stage, stage.Script, "script", "", nil, "script")
		if err != nil {
			return nil, err
		}
		result = append(result, references...)
		for index, artifact := range stage.Artifacts {
			artifactIndex := index
			for _, field := range []struct {
				kind string
				text string
				path string
			}{
				{kind: "artifact_reference", text: artifact.Reference, path: fmt.Sprintf("artifacts[%d].reference", index)},
				{kind: "artifact_name", text: artifact.Name, path: fmt.Sprintf("artifacts[%d].name", index)},
				{kind: "artifact_command", text: artifact.Command, path: fmt.Sprintf("artifacts[%d].command", index)},
			} {
				references, err := collectStageVariableReferences(stage, field.text, field.kind, artifact.Name, &artifactIndex, field.path)
				if err != nil {
					return nil, err
				}
				result = append(result, references...)
			}
		}
	}
	return result, nil
}

func collectStageVariableReferences(stage model.StageDefinition, text, field, artifactName string, artifactIndex *int, errorField string) ([]StageVariableReference, error) {
	references, err := templatex.ExtractVariableReferences(text)
	if err != nil {
		return nil, apperror.New(apperror.KindValidation, fmt.Sprintf("Stage %s %s: %v", stage.Name, errorField, err))
	}
	stageId := StageScopeId(stage)
	result := make([]StageVariableReference, 0, len(references))
	for _, reference := range references {
		result = append(result, StageVariableReference{Name: reference.Name, StageId: stageId, StageName: stage.Name, Field: field, ArtifactName: artifactName, ArtifactIndex: artifactIndex, Default: reference.Default, HasDefault: reference.HasDefault})
	}
	return result, nil
}

// VariableDeclarationFromMap decodes a persisted variable configuration while
// assigning its owning configuration source.
func VariableDeclarationFromMap(raw map[string]any, source string) (model.VariableDeclaration, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return model.VariableDeclaration{}, apperror.Wrap(apperror.KindInternal, "Invalid variable declaration", err)
	}
	var declaration model.VariableDeclaration
	if err := json.Unmarshal(data, &declaration); err != nil {
		return model.VariableDeclaration{}, apperror.Wrap(apperror.KindInternal, "Invalid variable declaration", err)
	}
	declaration.Name = strings.TrimSpace(declaration.Name)
	declaration.StageName = strings.TrimSpace(declaration.StageName)
	declaration.Source = source
	declaration.Editable = true
	declaration.StageDefaults = nil
	return declaration, nil
}

func sortedStringSet(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func VariableDeclarations(value string) ([]model.VariableDeclaration, error) {
	if strings.TrimSpace(value) == "" {
		return []model.VariableDeclaration{}, nil
	}
	var declarations []model.VariableDeclaration
	if err := json.Unmarshal([]byte(value), &declarations); err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Invalid variable declarations", err)
	}
	return declarations, nil
}

func PipelineVariables(value string) ([]map[string]any, error) {
	if strings.TrimSpace(value) == "" {
		return []map[string]any{}, nil
	}
	var variables []map[string]any
	if err := json.Unmarshal([]byte(value), &variables); err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Invalid pipeline variables", err)
	}
	return variables, nil
}

func NormalizePipelineVariables(variables []map[string]any) ([]map[string]any, error) {
	result := make([]map[string]any, 0, len(variables))
	seen := make(map[string]struct{}, len(variables))
	for _, variable := range variables {
		name, _ := variable["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, apperror.New(apperror.KindValidation, "Pipeline variable name is required")
		}
		if !templatex.IsVariableName(name) {
			return nil, apperror.New(apperror.KindValidation, "Invalid pipeline variable name: "+name)
		}
		if IsPipelineBuiltinVariable(name) {
			return nil, apperror.New(apperror.KindValidation, "Pipeline variable cannot override system context: "+name)
		}
		stageId, exists := variable["stage_id"].(string)
		if _, provided := variable["stage_id"]; provided && !exists {
			return nil, apperror.New(apperror.KindValidation, "Pipeline variable stage_id must be a string")
		}
		key := declarationScopeKey(name, stageId)
		if _, exists := seen[key]; exists {
			return nil, apperror.New(apperror.KindValidation, "Duplicate pipeline variable: "+name+" in scope "+stageId)
		}
		seen[key] = struct{}{}
		source, _ := variable["source"].(string)
		if source == "" {
			source = "pipeline_custom"
		}
		if source != "pipeline_custom" && source != "pipeline_stage" {
			return nil, apperror.New(apperror.KindValidation, "Invalid pipeline variable source: "+source)
		}
		copy := map[string]any{}
		maps.Copy(copy, variable)
		delete(copy, "stage_defaults")
		delete(copy, "stage_name")
		copy["name"], copy["source"], copy["editable"] = name, "pipeline_custom", true
		if stageId == "" {
			delete(copy, "stage_id")
		} else {
			copy["stage_id"] = stageId
		}
		if _, exists := copy["secret"]; !exists {
			copy["secret"] = false
		}
		result = append(result, copy)
	}
	return result, nil
}

// ValidatePipelineVariableScopes ensures every stage-scoped Pipeline variable
// references one of the Pipeline's current stage Ids.
func ValidatePipelineVariableScopes(variables []map[string]any, stages []model.StageDefinition) error {
	stageIds := make(map[string]struct{}, len(stages))
	for _, stage := range stages {
		stageIds[StageScopeId(stage)] = struct{}{}
	}
	for _, variable := range variables {
		stageId, _ := variable["stage_id"].(string)
		if stageId == "" {
			continue
		}
		if _, exists := stageIds[stageId]; !exists {
			return apperror.New(apperror.KindValidation, "Pipeline variable stage_id does not exist: "+stageId)
		}
	}
	return nil
}

// StageDefinitionsFromPipelineStages decodes persisted Artifact configuration
// for use by variable rules and derived read models.
func StageDefinitionsFromPipelineStages(stages []model.PipelineStage) ([]model.StageDefinition, error) {
	definitions := make([]model.StageDefinition, 0, len(stages))
	for _, stage := range stages {
		definition := model.StageDefinition{Id: stage.Id, Name: stage.Name, Script: stage.Script}
		if stage.Artifacts != nil && strings.TrimSpace(*stage.Artifacts) != "" {
			var artifacts []model.ArtifactConfig
			if err := json.Unmarshal([]byte(*stage.Artifacts), &artifacts); err != nil {
				return nil, apperror.New(apperror.KindValidation, "Invalid pipeline stage artifacts")
			}
			definition.Artifacts = artifacts
		}
		definitions = append(definitions, definition)
	}
	return definitions, nil
}

func IsPipelineBuiltinVariable(name string) bool {
	_, ok := PipelineBuiltinVariableSpecs()[name]
	return ok
}

func SortedPipelineBuiltinVariableNames() []string {
	names := make([]string, 0, len(PipelineBuiltinVariableSpecs()))
	for name := range PipelineBuiltinVariableSpecs() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func PipelineBuiltinVariable(name string) map[string]any {
	return map[string]any{"name": name, "description": PipelineBuiltinVariableSpecs()[name], "default": nil, "value": nil, "secret": false, "source": "pipeline", "editable": false}
}

func PipelineBuiltinVariableSpecs() map[string]string {
	return map[string]string{
		"repository_code": "运行时注入: 当前仓库编码", "repository_url": "运行时注入: 当前仓库地址",
		"repository_ref":   "运行时注入: 当前分支",
		"runtime_datetime": "运行时注入: 流水线启动时间 (UTC, 格式 YYYYmmdd-HHmmss)",
	}
}
