package pipelinevariable

import (
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestResolveRuntimeVariablesKeepsAllDeclarationsAndAppliesPersistedPrecedence(t *testing.T) {
	repo := model.Repository{
		Id: "repo-1", Name: "Repo", Code: "repo", RepositoryUrl: "https://example.invalid/repo.git", DefaultBranch: "main",
		VariableOverrides: `[{"name":"IMAGE_TAG","value":"repo"}]`,
	}
	pipeline := model.Pipeline{Id: "pipeline-1", Name: "Pipeline", Version: 3, VariableDeclarations: `[{"name":"IMAGE_TAG","default":"pipeline","value":null},{"name":"UNUSED","default":"kept"}]`}
	stages := []model.StageDefinition{{Name: "build", Script: `echo {{ IMAGE_TAG | default: "stage" }}`}}
	declarations, values, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if values.Global["IMAGE_TAG"] != "repo" || values.Global["UNUSED"] != "kept" || values.Global["repository_ref"] != "main" {
		t.Fatalf("resolved values=%#v", values)
	}
	byScope := make(map[string]model.VariableDeclaration, len(declarations))
	for _, declaration := range declarations {
		key := declaration.Name + "\x00" + declaration.StageId
		if _, exists := byScope[key]; exists {
			t.Fatalf("duplicate declaration %q", key)
		}
		byScope[key] = declaration
	}
	if byScope["IMAGE_TAG\x00"].Source != "repository" || byScope["UNUSED\x00"].Source != "pipeline" || byScope["repository_ref\x00"].Source != "runtime" || !byScope["repository_ref\x00"].Editable || byScope["runtime_datetime\x00"].Editable {
		t.Fatalf("declarations=%#v", byScope)
	}
}

func TestResolveRuntimeVariablesUsesLowerPriorityDeclarationWhenRepositoryHasNoValue(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main", VariableOverrides: `[{"name":"IMAGE_TAG"}]`}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"IMAGE_TAG","value":"pipeline"}]`}
	declarations, values, err := ResolveRuntimeVariables(repo, pipeline, nil, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if values.Global["IMAGE_TAG"] != "pipeline" {
		t.Fatalf("IMAGE_TAG=%#v, want pipeline", values.Global["IMAGE_TAG"])
	}
	for _, declaration := range declarations {
		if declaration.Name == "IMAGE_TAG" && declaration.Source != "repository" {
			t.Fatalf("IMAGE_TAG source=%q, want repository", declaration.Source)
		}
	}
}

func TestResolveRuntimeVariablesRejectsUnknownAndSystemRetryOverrides(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", Name: "Pipeline", Version: 1}
	for _, overrides := range []RuntimeVariableOverrides{{Global: map[string]string{"runtime_datetime": "bad"}}, {Global: map[string]string{"UNKNOWN": "bad"}}} {
		if _, _, err := ResolveRuntimeVariables(repo, pipeline, nil, overrides); err == nil {
			t.Fatalf("overrides %#v should be rejected", overrides)
		}
	}
}

func TestResolveRuntimeVariablesAllowsInternalRetryToPreserveRepositoryRef(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1"}
	_, values, err := ResolveRuntimeVariables(repo, pipeline, nil, RuntimeVariableOverrides{Global: map[string]string{"repository_ref": "release"}})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if values.Global["repository_ref"] != "release" {
		t.Fatalf("repository_ref=%#v, want release", values.Global["repository_ref"])
	}
}

func TestResolveRuntimeVariablesKeepsStageDefaultOutOfGlobalValues(t *testing.T) {
	repo := model.Repository{Id: "repo-1", Name: "Repo", Code: "repo", RepositoryUrl: "https://example.invalid/repo.git", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", Name: "Pipeline", Version: 2, VariableDeclarations: `[{"name":"UNUSED","default":"pipeline-default"}]`}
	stages := []model.StageDefinition{{Id: "stage-build", Name: "build", Script: `echo {{ IMAGE_TAG | default: "latest" }}`}}

	declarations, values, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if _, exists := values.Global["IMAGE_TAG"]; exists {
		t.Fatalf("stage default must not be promoted to global values: %#v", values)
	}
	if values.Global["UNUSED"] != "pipeline-default" || values.Global["repository_ref"] != "main" {
		t.Fatalf("resolved values=%#v", values)
	}
	byName := make(map[string]model.VariableDeclaration, len(declarations))
	for _, declaration := range declarations {
		byName[declaration.Name] = declaration
	}
	if defaults := byName["IMAGE_TAG"].StageDefaults; len(defaults) != 1 || defaults[0].StageName != "build" || defaults[0].Default != "latest" {
		t.Fatalf("stage defaults=%#v", defaults)
	}
	if values.Global["repository_code"] != repo.Code || !HasRuntimeValue(values.Global["runtime_datetime"]) {
		t.Fatalf("system values=%#v", values)
	}
	data, err := MarshalRuntimeVariableSnapshot(values, declarations)
	if err != nil {
		t.Fatalf("marshal runtime snapshot: %v", err)
	}
	snapshot, persisted, err := UnmarshalRuntimeVariableSnapshot(data)
	if err != nil {
		t.Fatalf("unmarshal runtime snapshot: %v", err)
	}
	if _, exists := persisted.Global["IMAGE_TAG"]; exists {
		t.Fatalf("stage default must not be persisted as a global value: %#v", persisted)
	}
	if len(snapshot) != len(declarations) || persisted.Global["repository_ref"] != "main" || persisted.Global["repository_code"] != repo.Code {
		t.Fatalf("persisted runtime snapshot=%#v, values=%#v", snapshot, persisted)
	}
}

func TestResolveRuntimeVariablesRequiresFinalValue(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"IMAGE_TAG"}]`}
	_, _, err := ResolveRuntimeVariables(repo, pipeline, nil, RuntimeVariableOverrides{})
	if err == nil || !strings.Contains(err.Error(), "Missing variable value: IMAGE_TAG") {
		t.Fatalf("expected missing resolved variable error, got %v", err)
	}
}

func TestResolveRuntimeVariablesFromPipelineStageNodesUsesPersistedConfiguration(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"IMAGE_TAG","value":"pipeline"}]`}
	stages := []model.PipelineStageNode{{Name: "build", Script: `echo {{ IMAGE_TAG | default: "stage" }}`}}
	_, values, err := ResolveRuntimeVariablesFromPipelineStageNodes(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables from pipeline stage nodes: %v", err)
	}
	if values.Global["IMAGE_TAG"] != "pipeline" || values.Global["repository_ref"] != "main" {
		t.Fatalf("resolved values=%#v", values)
	}
}

func TestResolveRuntimeVariablesPreservesMultipleStageDefaults(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1"}
	stages := []model.StageDefinition{
		{Id: "stage-frontend", Name: "frontend", Script: `cd {{ working_dir | default: "frontend" }}`},
		{Id: "stage-backend", Name: "backend", Script: `cd {{ working_dir | default: "backend" }}`},
	}

	declarations, values, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if _, exists := values.Global["working_dir"]; exists {
		t.Fatalf("stage defaults must not be promoted to global values: %#v", values)
	}
	byScope := make(map[string]model.VariableDeclaration, len(declarations))
	for _, declaration := range declarations {
		byScope[declaration.Name+"\x00"+declaration.StageId] = declaration
	}
	frontend, backend := byScope["working_dir\x00stage-frontend"], byScope["working_dir\x00stage-backend"]
	if len(frontend.StageDefaults) != 1 || frontend.StageDefaults[0].Default != "frontend" || len(backend.StageDefaults) != 1 || backend.StageDefaults[0].Default != "backend" {
		t.Fatalf("working_dir declarations=%#v", byScope)
	}
}

func TestResolveRuntimeVariablesPipelineValueOverridesEveryStageDefault(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"working_dir","value":"shared"}]`}
	stages := []model.StageDefinition{
		{Id: "stage-frontend", Name: "frontend", Script: `cd {{ working_dir | default: "frontend" }}`},
		{Id: "stage-backend", Name: "backend", Script: `cd {{ working_dir | default: "backend" }}`},
	}

	_, values, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if values.Global["working_dir"] != "shared" {
		t.Fatalf("working_dir=%#v, want shared", values.Global["working_dir"])
	}
}

func TestResolveRuntimeVariablesRetryOverridesTakePrecedenceOverRepositoryVariables(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main", VariableOverrides: `[{"name":"working_dir","value":"repository"}]`}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"working_dir","value":"pipeline"},{"name":"working_dir","stage_id":"stage-frontend","value":"stage"}]`}
	stages := []model.StageDefinition{
		{Id: "stage-frontend", Name: "frontend", Script: `cd {{ working_dir | default: "web" }}`},
		{Id: "stage-backend", Name: "backend", Script: `cd {{ working_dir | default: "webapi" }}`},
	}

	_, values, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{
		Global: map[string]string{"working_dir": "retry-global"},
		Stage:  map[string]map[string]string{"stage-frontend": {"working_dir": "retry-stage"}},
	})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if got := values.ValuesForStage(stages[0])["working_dir"]; got != "retry-stage" {
		t.Fatalf("frontend working_dir=%#v, want retry-stage", got)
	}
	if got := values.ValuesForStage(stages[1])["working_dir"]; got != "retry-global" {
		t.Fatalf("backend working_dir=%#v, want retry-global", got)
	}
}

func TestResolveRuntimeVariablesExpandsNestedValuesInEachStageScope(t *testing.T) {
	repo := model.Repository{Id: "repo-1", Code: "k12-ai-publishing-os", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[
		{"name":"IMAGE_BASE","value":"{{ repository_code }}"},
		{"name":"IMAGE_REPOSITORY","stage_id":"stage-frontend","value":"{{ IMAGE_BASE }}-web"},
		{"name":"IMAGE_REPOSITORY","stage_id":"stage-backend","value":"{{ IMAGE_BASE }}-api"},
		{"name":"IMAGE_TAG","default":"20260907"}
	]`}
	stages := []model.StageDefinition{
		{Id: "stage-frontend", Name: "frontend", Script: `echo {{ IMAGE_REPOSITORY }}:{{ IMAGE_TAG }}`},
		{Id: "stage-backend", Name: "backend", Script: `echo {{ IMAGE_REPOSITORY }}:{{ IMAGE_TAG }}`},
	}

	declarations, runtime, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	if got := runtime.Global["IMAGE_BASE"]; got != "k12-ai-publishing-os" {
		t.Fatalf("IMAGE_BASE=%#v", got)
	}
	if got := runtime.ValuesForStage(stages[0])["IMAGE_REPOSITORY"]; got != "k12-ai-publishing-os-web" {
		t.Fatalf("frontend image repository=%#v", got)
	}
	if got := runtime.ValuesForStage(stages[1])["IMAGE_REPOSITORY"]; got != "k12-ai-publishing-os-api" {
		t.Fatalf("backend image repository=%#v", got)
	}
	if got := runtime.ValuesForStage(stages[0])["IMAGE_TAG"]; got != "20260907" {
		t.Fatalf("IMAGE_TAG leaf default=%#v", got)
	}
	snapshot, err := MarshalRuntimeVariableSnapshot(runtime, declarations)
	if err != nil {
		t.Fatalf("marshal runtime snapshot: %v", err)
	}
	if strings.Contains(snapshot, "{{") {
		t.Fatalf("snapshot must contain final values: %s", snapshot)
	}
}

func TestValidateNestedVariableValuesRejectsPrivateAndInvalidReferences(t *testing.T) {
	stages := []model.StageDefinition{{Id: "stage-frontend", Name: "frontend"}, {Id: "stage-backend", Name: "backend"}}
	cases := []struct {
		name      string
		variables string
		contains  string
	}{
		{
			name: "global cannot read stage private value",
			variables: `[
				{"name":"IMAGE","value":"{{ IMAGE_REPOSITORY }}"},
				{"name":"IMAGE_REPOSITORY","stage_id":"stage-frontend","value":"frontend"}
			]`,
			contains: "IMAGE_REPOSITORY",
		},
		{
			name: "stage cannot read another stage private value",
			variables: `[
				{"name":"IMAGE","stage_id":"stage-frontend","value":"{{ IMAGE_REPOSITORY }}"},
				{"name":"IMAGE_REPOSITORY","stage_id":"stage-backend","value":"backend"}
			]`,
			contains: "Stage frontend variables",
		},
		{
			name:      "default must be literal",
			variables: `[{"name":"IMAGE","default":"{{ repository_code }}"}]`,
			contains:  "default",
		},
		{
			name:      "indirect cycle",
			variables: `[{"name":"IMAGE","value":"{{ IMAGE_BASE }}"},{"name":"IMAGE_BASE","value":"{{ IMAGE }}"}]`,
			contains:  "IMAGE -> IMAGE_BASE -> IMAGE",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pipeline := model.Pipeline{Kind: model.PipelineKindApplication, VariableDeclarations: tc.variables}
			err := ValidateNestedVariableValues(nil, pipeline, stages)
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("error = %v, expected %q", err, tc.contains)
			}
		})
	}
}

func TestValidateNestedVariableValuesChecksValuesHiddenByRepositoryOverrides(t *testing.T) {
	repo := &model.Repository{VariableOverrides: `[{"name":"IMAGE","value":"repository"}]`}
	pipeline := model.Pipeline{Kind: model.PipelineKindApplication, VariableDeclarations: `[{"name":"IMAGE","value":"{{ IMAGE_BASE | upcase }}"}]`}
	err := ValidateNestedVariableValues(repo, pipeline, nil)
	if err == nil || !strings.Contains(err.Error(), "Variable IMAGE value") || !strings.Contains(err.Error(), "simple") {
		t.Fatalf("expected hidden invalid value rejection, got %v", err)
	}
}

func TestRuntimeVariableSnapshotRestoresGlobalAndStageScopedValues(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"working_dir","value":"shared"},{"name":"working_dir","stage_id":"stage-frontend","value":"web-dist"}]`}
	stages := []model.StageDefinition{
		{Id: "stage-frontend", Name: "frontend", Script: `cd {{ working_dir | default: "web" }}`},
		{Id: "stage-backend", Name: "backend", Script: `cd {{ working_dir | default: "webapi" }}`},
	}

	declarations, runtime, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err != nil {
		t.Fatalf("resolve runtime variables: %v", err)
	}
	snapshot, err := MarshalRuntimeVariableSnapshot(runtime, declarations)
	if err != nil {
		t.Fatalf("marshal runtime variable snapshot: %v", err)
	}
	_, restored, err := UnmarshalRuntimeVariableSnapshot(snapshot)
	if err != nil {
		t.Fatalf("unmarshal runtime variable snapshot: %v", err)
	}
	if restored.Global["working_dir"] != "shared" {
		t.Fatalf("global values=%#v", restored.Global)
	}
	if got := restored.ValuesForStage(stages[0])["working_dir"]; got != "web-dist" {
		t.Fatalf("frontend working_dir=%#v, want web-dist", got)
	}
	if got := restored.ValuesForStage(stages[1])["working_dir"]; got != "shared" {
		t.Fatalf("backend working_dir=%#v, want shared", got)
	}
}

func TestResolveRuntimeVariablesRejectsUnknownStageScopedPipelineVariable(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1", VariableDeclarations: `[{"name":"working_dir","stage_id":"missing-stage","value":"web"}]`}
	stages := []model.StageDefinition{{Id: "stage-build", Name: "build", Script: "echo build"}}

	if _, _, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{}); err == nil || !strings.Contains(err.Error(), "stage_id does not exist: missing-stage") {
		t.Fatalf("expected unknown stage scope error, got %v", err)
	}
}

func TestResolveRuntimeVariablesReportsRequiredVariableStage(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{Id: "pipeline-1"}
	stages := []model.StageDefinition{{Id: "stage-build", Name: "build", Script: `docker build -t {{ IMAGE_TAG }} .`}}

	_, _, err := ResolveRuntimeVariables(repo, pipeline, stages, RuntimeVariableOverrides{})
	if err == nil || !strings.Contains(err.Error(), "Stage build script") || !strings.Contains(err.Error(), "IMAGE_TAG") {
		t.Fatalf("expected stage-specific missing variable error, got %v", err)
	}
}

func TestNormalizePipelineVariablesRejectsInvalidNamesAndDuplicates(t *testing.T) {
	for _, variables := range [][]map[string]any{
		{{"name": "repository_ref"}},
		{{"name": "bad-name"}},
		{{"name": "IMAGE_TAG"}, {"name": "IMAGE_TAG"}},
		{{"name": "IMAGE_TAG", "stage_id": 1}},
	} {
		if _, err := NormalizePipelineVariables(variables); err == nil {
			t.Fatalf("variables %#v should be rejected", variables)
		}
	}
}

func TestNormalizePipelineVariablesDropsDerivedStageDefaults(t *testing.T) {
	variables, err := NormalizePipelineVariables([]map[string]any{{
		"name": "working_dir", "stage_defaults": []model.StageVariableDefault{{StageId: "stage-build", StageName: "build", Default: "backend"}},
	}})
	if err != nil {
		t.Fatalf("normalize pipeline variables: %v", err)
	}
	if _, exists := variables[0]["stage_defaults"]; exists {
		t.Fatalf("derived stage defaults must not be persisted: %#v", variables)
	}
}

func TestRuntimeVariableDeclarationsInheritsGlobalCustomOntoExtractedStageVariable(t *testing.T) {
	repo := model.Repository{Id: "repo-1", DefaultBranch: "main"}
	pipeline := model.Pipeline{VariableDeclarations: `[{"name":"image_name","value":"{{ repository_code }}"}]`}
	stages := []model.StageDefinition{{
		Id:     "stage-build",
		Name:   "docker build",
		Script: "docker build -t {{ image_name }}:{{ runtime_datetime }} .",
		Artifacts: []model.ArtifactConfig{{
			Name: "{{ image_name }}", Collector: "docker_image", Reference: "{{ image_name }}:{{ runtime_datetime }}",
		}},
	}}

	declarations, err := RuntimeVariableDeclarations(repo, pipeline, stages)
	if err != nil {
		t.Fatalf("runtime declarations: %v", err)
	}

	var stageImage *model.VariableDeclaration
	for index := range declarations {
		declaration := declarations[index]
		if declaration.Name == "image_name" && declaration.StageId == "stage-build" {
			stageImage = &declaration
			break
		}
	}
	if stageImage == nil || stageImage.Value != "{{ repository_code }}" || stageImage.Source != "pipeline_stage" {
		t.Fatalf("stage image_name=%#v", stageImage)
	}
}
