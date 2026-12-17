package pipelinevariable

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	templatex "github.com/leoninew/pomelo-orbit/internal/common/template"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type RuntimeVariableOverrides struct {
	Global map[string]string
	Stage  map[string]map[string]string
}

type RuntimeVariables struct {
	Global map[string]any
	Stage  map[string]map[string]any
}

func (r RuntimeVariables) ValuesForStage(stage model.StageDefinition) map[string]any {
	values := make(map[string]any, len(r.Global)+len(r.Stage[StageScopeId(stage)]))
	maps.Copy(values, r.Global)
	maps.Copy(values, r.Stage[StageScopeId(stage)])
	return values
}

// RuntimeVariableDeclarations builds the declarations used by a run. Snapshot
// declarations are historical data; callers must provide the current
// repository, pipeline and stage definitions.
func RuntimeVariableDeclarations(repo model.Repository, pipeline model.Pipeline, stages []model.StageDefinition) ([]model.VariableDeclaration, error) {
	repositoryVariables, err := RepositoryVariableDeclarations(repo.VariableOverrides)
	if err != nil {
		return nil, err
	}
	pipelineVariables, err := PipelineVariables(pipeline.VariableDeclarations)
	if err != nil {
		return nil, err
	}
	pipelineVariables, err = NormalizePipelineVariables(pipelineVariables)
	if err != nil {
		return nil, err
	}
	if err := ValidatePipelineVariableScopes(pipelineVariables, stages); err != nil {
		return nil, err
	}
	stageVariables, err := extractStageVariableDeclarations(stages)
	if err != nil {
		return nil, err
	}

	repositoryByName := make(map[string]model.VariableDeclaration, len(repositoryVariables))
	for _, declaration := range repositoryVariables {
		repositoryByName[declaration.Name] = declaration
	}
	pipelineGlobals := make(map[string]model.VariableDeclaration)
	pipelineStages := make(map[string]model.VariableDeclaration)
	for _, raw := range pipelineVariables {
		declaration, err := VariableDeclarationFromMap(raw, "pipeline")
		if err != nil {
			return nil, err
		}
		if declaration.StageId == "" {
			pipelineGlobals[declaration.Name] = declaration
		} else {
			pipelineStages[declarationScopeKey(declaration.Name, declaration.StageId)] = declaration
		}
	}

	result := make([]model.VariableDeclaration, 0, len(repositoryVariables)+len(pipelineVariables)+len(stageVariables)+len(PipelineBuiltinVariableSpecs()))
	globalNames := make(map[string]struct{}, len(repositoryByName)+len(pipelineGlobals))
	for name := range repositoryByName {
		globalNames[name] = struct{}{}
	}
	for name := range pipelineGlobals {
		globalNames[name] = struct{}{}
	}
	for _, name := range sortedStringSet(globalNames) {
		if declaration, ok := repositoryByName[name]; ok {
			result = append(result, declaration)
			continue
		}
		result = append(result, pipelineGlobals[name])
	}
	for _, declaration := range stageVariables {
		if configured, ok := pipelineStages[declarationScopeKey(declaration.Name, declaration.StageId)]; ok {
			configured.StageId, configured.StageName = declaration.StageId, declaration.StageName
			configured.StageDefaults = declaration.StageDefaults
			result = append(result, configured)
			continue
		}
		if inherited, ok := pipelineGlobals[declaration.Name]; ok {
			declaration.Value = inherited.Value
			declaration.Default = inherited.Default
		}
		result = append(result, declaration)
	}
	unmatchedPipelineStages := make([]model.VariableDeclaration, 0)
	for _, declaration := range pipelineStages {
		if !containsStageVariable(stageVariables, declaration.Name, declaration.StageId) {
			unmatchedPipelineStages = append(unmatchedPipelineStages, declaration)
		}
	}
	sort.Slice(unmatchedPipelineStages, func(i, j int) bool {
		if unmatchedPipelineStages[i].Name != unmatchedPipelineStages[j].Name {
			return unmatchedPipelineStages[i].Name < unmatchedPipelineStages[j].Name
		}
		return unmatchedPipelineStages[i].StageId < unmatchedPipelineStages[j].StageId
	})
	result = append(result, unmatchedPipelineStages...)
	result = append(result, model.VariableDeclaration{Name: "repository_ref", Description: PipelineBuiltinVariableSpecs()["repository_ref"], Default: repo.DefaultBranch, Source: "runtime", Editable: true})
	for _, name := range SortedPipelineBuiltinVariableNames() {
		if name == "repository_ref" {
			continue
		}
		result = append(result, model.VariableDeclaration{Name: name, Description: PipelineBuiltinVariableSpecs()[name], Source: "system", Editable: false})
	}
	return result, nil
}

func containsStageVariable(declarations []model.VariableDeclaration, name, stageId string) bool {
	for _, declaration := range declarations {
		if declaration.Name == name && declaration.StageId == stageId {
			return true
		}
	}
	return false
}

// ResolveRuntimeVariables applies internal retry overrides -> repository ->
// pipeline Stage -> pipeline global -> the current Liquid default.
func ResolveRuntimeVariables(repo model.Repository, pipeline model.Pipeline, stages []model.StageDefinition, overrides RuntimeVariableOverrides) ([]model.VariableDeclaration, RuntimeVariables, error) {
	declarations, err := RuntimeVariableDeclarations(repo, pipeline, stages)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}
	if err := ValidateNestedVariableValues(&repo, pipeline, stages); err != nil {
		return nil, RuntimeVariables{}, err
	}
	knownNames := map[string]struct{}{}
	knownStages := map[string]struct{}{}
	for _, declaration := range declarations {
		knownNames[declaration.Name] = struct{}{}
		if declaration.StageId != "" {
			knownStages[declaration.StageId] = struct{}{}
		}
	}
	for name := range overrides.Global {
		if _, ok := knownNames[name]; !ok {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Unknown variable: "+name)
		}
		if name != "repository_ref" && IsPipelineBuiltinVariable(name) {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "System variable cannot be overridden: "+name)
		}
	}
	for stageId, values := range overrides.Stage {
		if _, ok := knownStages[stageId]; !ok {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Unknown pipeline stage: "+stageId)
		}
		for name := range values {
			if _, ok := knownNames[name]; !ok {
				return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Unknown variable: "+name)
			}
			if IsPipelineBuiltinVariable(name) {
				return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "System variable cannot be overridden: "+name)
			}
		}
	}

	repositoryVariables, err := RepositoryVariableDeclarations(repo.VariableOverrides)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}
	if err := validateNestedVariableDefaults(repositoryVariables); err != nil {
		return nil, RuntimeVariables{}, err
	}
	pipelineVariables, err := PipelineVariables(pipeline.VariableDeclarations)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}
	pipelineVariables, err = NormalizePipelineVariables(pipelineVariables)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}
	if err := ValidatePipelineVariableScopes(pipelineVariables, stages); err != nil {
		return nil, RuntimeVariables{}, err
	}
	repositoryByName := make(map[string]model.VariableDeclaration, len(repositoryVariables))
	for _, declaration := range repositoryVariables {
		repositoryByName[declaration.Name] = declaration
	}
	pipelineGlobalByName := make(map[string]model.VariableDeclaration)
	pipelineStageByKey := make(map[string]model.VariableDeclaration)
	for _, raw := range pipelineVariables {
		declaration, err := VariableDeclarationFromMap(raw, "pipeline")
		if err != nil {
			return nil, RuntimeVariables{}, err
		}
		if err := validateNestedVariableDefault(declaration); err != nil {
			return nil, RuntimeVariables{}, err
		}
		if declaration.StageId == "" {
			pipelineGlobalByName[declaration.Name] = declaration
		} else {
			pipelineStageByKey[declarationScopeKey(declaration.Name, declaration.StageId)] = declaration
		}
	}

	runtime := RuntimeVariables{Global: make(map[string]any), Stage: make(map[string]map[string]any)}
	for name, declaration := range repositoryByName {
		if value, ok := EffectiveVariableValue(declaration); ok {
			runtime.Global[name] = value
		}
	}
	for name, declaration := range pipelineGlobalByName {
		if _, exists := runtime.Global[name]; exists {
			continue
		}
		if value, ok := EffectiveVariableValue(declaration); ok {
			runtime.Global[name] = value
		}
	}
	for name, value := range overrides.Global {
		if HasRuntimeValue(value) {
			runtime.Global[name] = value
		}
	}
	runtime.Global["repository_code"] = SystemVariableValue(repo, "repository_code")
	runtime.Global["repository_url"] = SystemVariableValue(repo, "repository_url")
	runtime.Global["runtime_datetime"] = SystemVariableValue(repo, "runtime_datetime")
	runtime.Global["repository_ref"] = repo.DefaultBranch
	if value, ok := overrides.Global["repository_ref"]; ok && HasRuntimeValue(value) {
		runtime.Global["repository_ref"] = value
	}
	rawGlobal := maps.Clone(runtime.Global)
	systemRoots := runtimeSystemRoots(rawGlobal)
	runtime.Global, err = resolveNestedRuntimeValues(rawGlobal, systemRoots)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}

	for _, stage := range stages {
		stageId := StageScopeId(stage)
		stageValues := make(map[string]any)
		for name, value := range systemRoots {
			stageValues[name] = value
		}
		for name := range knownNames {
			if value, ok := overrides.Stage[stageId][name]; ok && HasRuntimeValue(value) {
				stageValues[name] = value
				continue
			}
			if value, ok := overrides.Global[name]; ok && HasRuntimeValue(value) {
				stageValues[name] = value
				continue
			}
			if repository, ok := repositoryByName[name]; ok {
				if value, ok := EffectiveVariableValue(repository); ok {
					stageValues[name] = value
					continue
				}
			}
			if configured, ok := pipelineStageByKey[declarationScopeKey(name, stageId)]; ok {
				if value, ok := EffectiveVariableValue(configured); ok {
					stageValues[name] = value
					continue
				}
			}
			if _, exists := stageValues[name]; !exists {
				if value, ok := rawGlobal[name]; ok {
					stageValues[name] = value
				}
			}
		}
		resolved, err := resolveNestedRuntimeValues(stageValues, systemRoots)
		if err != nil {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, fmt.Sprintf("Stage %s variables: %v", stage.Name, err))
		}
		runtime.Stage[stageId] = resolved
	}
	if err := validateStageTemplates(stages, runtime); err != nil {
		return nil, RuntimeVariables{}, err
	}
	for _, declaration := range declarations {
		if declaration.Source == "system" || declaration.StageId != "" {
			continue
		}
		if declaration.Name == "repository_ref" {
			continue
		}
		if !HasRuntimeValue(runtime.Global[declaration.Name]) {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Missing variable value: "+declaration.Name)
		}
	}
	return declarations, runtime, nil
}

func ResolveRuntimeVariablesFromPipelineStages(repo model.Repository, pipeline model.Pipeline, stages []model.PipelineStage, overrides RuntimeVariableOverrides) ([]model.VariableDeclaration, RuntimeVariables, error) {
	definitions := make([]model.StageDefinition, 0, len(stages))
	for _, stage := range stages {
		definition := model.StageDefinition{Id: stage.Id, Name: stage.Name, Image: stage.Image, Script: stage.Script, Description: stage.Description}
		if stage.Artifacts != nil && strings.TrimSpace(*stage.Artifacts) != "" {
			if err := json.Unmarshal([]byte(*stage.Artifacts), &definition.Artifacts); err != nil {
				return nil, RuntimeVariables{}, apperror.Wrap(apperror.KindInternal, "Invalid pipeline stage artifacts", err)
			}
		}
		if stage.DependsOn != nil && strings.TrimSpace(*stage.DependsOn) != "" {
			if err := json.Unmarshal([]byte(*stage.DependsOn), &definition.DependsOn); err != nil {
				return nil, RuntimeVariables{}, apperror.Wrap(apperror.KindInternal, "Invalid pipeline stage dependencies", err)
			}
		}
		definition.SortOrder = stage.SortOrder
		definitions = append(definitions, definition)
	}
	return ResolveRuntimeVariables(repo, pipeline, definitions, overrides)
}

func UnmarshalRuntimeVariableSnapshot(value string) ([]model.VariableDeclaration, RuntimeVariables, error) {
	declarations, err := VariableDeclarations(value)
	if err != nil {
		return nil, RuntimeVariables{}, err
	}
	runtime := RuntimeVariables{Global: make(map[string]any), Stage: make(map[string]map[string]any)}
	seen := make(map[string]struct{}, len(declarations))
	for _, declaration := range declarations {
		if declaration.Name == "" || declaration.Source == "" {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Invalid pipeline run variable declaration")
		}
		key := declarationScopeKey(declaration.Name, declarationScopeId(declaration))
		if _, exists := seen[key]; exists {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Duplicate pipeline run variable: "+key)
		}
		seen[key] = struct{}{}
		if declaration.StageId != "" {
			if HasRuntimeValue(declaration.Value) {
				if runtime.Stage[declaration.StageId] == nil {
					runtime.Stage[declaration.StageId] = make(map[string]any)
				}
				runtime.Stage[declaration.StageId][declaration.Name] = declaration.Value
			}
			if !HasRuntimeValue(declaration.Value) && len(declaration.StageDefaults) == 0 {
				return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Missing pipeline run variable: "+declaration.Name+" in stage "+declaration.StageName)
			}
			continue
		}
		if !HasRuntimeValue(declaration.Value) && declaration.Source != "system" && declaration.Name != "repository_ref" {
			return nil, RuntimeVariables{}, apperror.New(apperror.KindValidation, "Missing pipeline run variable: "+declaration.Name)
		}
		if HasRuntimeValue(declaration.Value) {
			runtime.Global[declaration.Name] = declaration.Value
		}
	}
	return declarations, runtime, nil
}

func MarshalRuntimeVariableSnapshot(runtime RuntimeVariables, declarations []model.VariableDeclaration) (string, error) {
	snapshot := make([]model.VariableDeclaration, 0, len(declarations))
	for _, declaration := range declarations {
		declaration.Value = nil
		if declaration.StageId != "" {
			declaration.Value = runtime.Stage[declaration.StageId][declaration.Name]
		} else {
			declaration.Value = runtime.Global[declaration.Name]
		}
		snapshot = append(snapshot, declaration)
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return "", apperror.Wrap(apperror.KindValidation, "Invalid variables", err)
	}
	return string(data), nil
}

func validateStageTemplates(stages []model.StageDefinition, runtime RuntimeVariables) error {
	for _, stage := range stages {
		values := runtime.ValuesForStage(stage)
		if err := validateStageTemplateField(stage, "script", stage.Script, values); err != nil {
			return err
		}
		for index, artifact := range stage.Artifacts {
			for _, field := range []struct{ name, text string }{
				{name: fmt.Sprintf("artifacts[%d].reference", index), text: artifact.Reference},
				{name: fmt.Sprintf("artifacts[%d].name", index), text: artifact.Name},
				{name: fmt.Sprintf("artifacts[%d].command", index), text: artifact.Command},
			} {
				if err := validateStageTemplateField(stage, field.name, field.text, values); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateStageTemplateField(stage model.StageDefinition, field, text string, values map[string]any) error {
	if err := templatex.ValidateVariableExpressions(text); err != nil {
		return apperror.New(apperror.KindValidation, fmt.Sprintf("Stage %s %s: %v", stage.Name, field, err))
	}
	if _, err := templatex.Render(text, values); err != nil {
		return apperror.New(apperror.KindValidation, fmt.Sprintf("Stage %s %s: %v", stage.Name, field, err))
	}
	return nil
}

// SystemVariableValue returns a non-overridable value supplied at Run time.
func SystemVariableValue(repo model.Repository, name string) any {
	switch name {
	case "repository_code":
		return repo.Code
	case "repository_url":
		return repo.RepositoryUrl
	case "runtime_datetime":
		return time.Now().UTC().Format("20060102-150405")
	default:
		return nil
	}
}

func EffectiveVariableValue(declaration model.VariableDeclaration) (any, bool) {
	if HasRuntimeValue(declaration.Value) {
		return declaration.Value, true
	}
	if HasRuntimeValue(declaration.Default) {
		return declaration.Default, true
	}
	return nil, false
}

func HasRuntimeValue(value any) bool {
	if value == nil {
		return false
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text) != ""
	}
	return true
}
