package pipelinesvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestClonePipelineStageReferencesRemapsDependenciesAndVariableScopes(t *testing.T) {
	t.Parallel()

	sourceArtifacts := `[{"name":"commit","collector":"command","command":"git rev-parse HEAD","format":"git_object_id"}]`
	buildArtifacts := `[{"name":"image","collector":"docker_image","reference":"registry.example/build:latest"}]`
	cloned, stageIdMap, err := clonePipelineStageReferences([]model.PipelineStageReference{
		{Id: "stage-source", SourceTemplateStageId: "template-source", SourceTemplateStageName: "source", SourceTemplateStageVersion: 2, SourceTemplateStageDescription: "source template", Name: "source", Image: "alpine", Script: "source", Description: "local source", Artifacts: sourceArtifacts, DependsOn: "[]", SortOrder: 1},
		{Id: "stage-build", SourceTemplateStageId: "template-build", SourceTemplateStageName: "build", SourceTemplateStageVersion: 3, SourceTemplateStageDescription: "build template", Name: "build", Image: "builder", Script: "build", Description: "local build", Artifacts: buildArtifacts, DependsOn: "[\"stage-source\"]", SortOrder: 2},
	}, "application-pipeline", "project-1")
	if err != nil {
		t.Fatalf("clone stages: %v", err)
	}
	if len(cloned) != 2 {
		t.Fatalf("expected 2 cloned stages, got %d", len(cloned))
	}
	if cloned[0].PipelineId == nil || cloned[1].PipelineId == nil || *cloned[0].PipelineId != "application-pipeline" || *cloned[1].PipelineId != "application-pipeline" {
		t.Fatal("cloned stages must belong to the application pipeline")
	}
	if cloned[0].Id == "stage-source" || cloned[1].Id == "stage-build" || cloned[0].Id == cloned[1].Id {
		t.Fatal("cloned stages must receive distinct new ids")
	}
	if cloned[1].DependsOn == nil {
		t.Fatal("expected cloned dependencies")
	}
	var clonedDependencies []string
	if err := json.Unmarshal([]byte(*cloned[1].DependsOn), &clonedDependencies); err != nil {
		t.Fatalf("decode cloned dependencies: %v", err)
	}
	if len(clonedDependencies) != 1 || clonedDependencies[0] != cloned[0].Id {
		t.Fatalf("expected dependency to be remapped to %q, got %v", cloned[0].Id, clonedDependencies)
	}
	if cloned[1].Kind != model.PipelineStageKindApplication || cloned[1].SourceTemplateStageId == nil || *cloned[1].SourceTemplateStageId != "template-build" || cloned[1].SourceTemplateStageVersion == nil || *cloned[1].SourceTemplateStageVersion != 3 {
		t.Fatalf("source snapshot was not materialized: %#v", cloned[1])
	}
	if cloned[1].Artifacts == nil || *cloned[1].Artifacts != buildArtifacts {
		t.Fatalf("application stage must copy reference artifacts: %#v", cloned[1].Artifacts)
	}
	variables, err := remapPipelineVariableStageIds(`[{"name":"image_name","stage_id":"stage-build","value":"web"}]`, stageIdMap)
	if err != nil {
		t.Fatalf("remap template stage variable: %v", err)
	}
	var remapped []map[string]any
	if err := json.Unmarshal([]byte(variables), &remapped); err != nil {
		t.Fatalf("decode remapped variables: %v", err)
	}
	if len(remapped) != 1 || remapped[0]["stage_id"] != cloned[1].Id {
		t.Fatalf("expected variable scope to be remapped to %q, got %#v", cloned[1].Id, remapped)
	}
}

func TestGetOrCreatePipelineSnapshotSupportsTemplate(t *testing.T) {
	t.Parallel()

	store := &snapshotStoreStub{references: []model.PipelineStageReference{{
		Id: "reference-1", PipelineId: "template-1", SourceTemplateStageId: "stage-template",
		SourceTemplateStageName: "build", SourceTemplateStageVersion: 1, Name: "build", Image: "alpine",
		Script: "echo build", Artifacts: "[]", DependsOn: "[]", SortOrder: 0,
	}}}
	snapshot, err := GetOrCreatePipelineSnapshot(context.Background(), store, "project-1", model.Pipeline{
		Id: "template-1", Kind: model.PipelineKindTemplate, Name: "Build template", VariableDeclarations: "[]", Version: 1,
	}, model.Repository{})
	if err != nil {
		t.Fatalf("create template snapshot: %v", err)
	}
	if snapshot.PipelineId != "template-1" || snapshot.PipelineVersion != 1 || len(store.created) != 1 {
		t.Fatalf("template snapshot = %#v, created=%d", snapshot, len(store.created))
	}
}

type snapshotStoreStub struct {
	references []model.PipelineStageReference
	created    []model.PipelineSnapshot
}

func (s *snapshotStoreStub) LatestPipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return model.PipelineSnapshot{}, repository.ErrNotFound
}

func (s *snapshotStoreStub) PipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return s.created[len(s.created)-1], nil
}

func (s *snapshotStoreStub) CreatePipelineSnapshot(_ context.Context, snapshot model.PipelineSnapshot) error {
	s.created = append(s.created, snapshot)
	return nil
}

func (s *snapshotStoreStub) ApplicationPipelineStages(context.Context, string, string) ([]model.PipelineStage, error) {
	return nil, nil
}

func (s *snapshotStoreStub) TemplatePipelineStageReferences(context.Context, string, string) ([]model.PipelineStageReference, error) {
	return s.references, nil
}

func TestValidatePipelineConfigurationAllowsApplicationPipelineWithoutApplicationBinding(t *testing.T) {
	t.Parallel()

	sourcePipelineId, sourceTemplateName := "template-1", "Build template"
	sourceTemplateVersion := 1
	repositoryId, repositoryName := "repository-1", "source"
	pipeline := model.Pipeline{
		Kind:                  model.PipelineKindApplication,
		SourcePipelineId:      &sourcePipelineId,
		SourceTemplateName:    &sourceTemplateName,
		SourceTemplateVersion: &sourceTemplateVersion,
		RepositoryId:          &repositoryId,
		RepositoryName:        &repositoryName,
	}

	if err := (Service{}).validatePipelineConfiguration(context.Background(), "project-1", pipeline, nil); err != nil {
		t.Fatalf("expected unbound application pipeline to be valid, got %v", err)
	}
}

func TestValidatePipelineConfigurationRejectsComponentMappingWithoutApplicationBinding(t *testing.T) {
	t.Parallel()

	sourcePipelineId, sourceTemplateName := "template-1", "Build template"
	sourceTemplateVersion := 1
	repositoryId, repositoryName := "repository-1", "source"
	componentName := "api"
	artifacts, err := json.Marshal([]model.ArtifactConfig{{
		Name:          "image",
		Collector:     "docker_image",
		Reference:     "registry.example/api:build",
		ComponentName: &componentName,
	}})
	if err != nil {
		t.Fatalf("marshal artifacts: %v", err)
	}
	pipeline := model.Pipeline{
		Kind:                  model.PipelineKindApplication,
		SourcePipelineId:      &sourcePipelineId,
		SourceTemplateName:    &sourceTemplateName,
		SourceTemplateVersion: &sourceTemplateVersion,
		RepositoryId:          &repositoryId,
		RepositoryName:        &repositoryName,
	}
	pipelineId, sourceId, sourceName, sourceDescription, dependsOn := "pipeline-1", "template-stage-1", "build", "template description", "[]"
	sortOrder, sourceVersion := 0, 1
	stages := []model.PipelineStage{{
		Id: "stage-build", ProjectId: "project-1", Kind: model.PipelineStageKindApplication, PipelineId: &pipelineId, Name: "build", Image: "builder", Script: "build", Artifacts: stringPointer(string(artifacts)), DependsOn: &dependsOn, SortOrder: sortOrder, SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageDescription: &sourceDescription, SourceTemplateStageVersion: &sourceVersion,
	}}

	err = (Service{}).validatePipelineConfiguration(context.Background(), "project-1", pipeline, stages)
	if err == nil || !strings.Contains(err.Error(), "require an application binding") {
		t.Fatalf("expected application binding rejection, got %v", err)
	}
}

func TestValidatePipelineConfigurationAllowsUnboundDockerArtifact(t *testing.T) {
	t.Parallel()

	sourcePipelineId, sourceTemplateName := "template-1", "Build template"
	sourceTemplateVersion := 1
	repositoryId, repositoryName := "repository-1", "source"
	artifacts, err := json.Marshal([]model.ArtifactConfig{{
		Name:      "image",
		Collector: "docker_image",
		Reference: "registry.example/api:build",
	}})
	if err != nil {
		t.Fatalf("marshal artifacts: %v", err)
	}
	pipeline := model.Pipeline{
		Kind:                  model.PipelineKindApplication,
		SourcePipelineId:      &sourcePipelineId,
		SourceTemplateName:    &sourceTemplateName,
		SourceTemplateVersion: &sourceTemplateVersion,
		RepositoryId:          &repositoryId,
		RepositoryName:        &repositoryName,
	}
	pipelineId, sourceId, sourceName, sourceDescription, dependsOn := "pipeline-1", "template-stage-1", "build", "template description", "[]"
	sortOrder, sourceVersion := 0, 1
	stages := []model.PipelineStage{{
		Id: "stage-build", ProjectId: "project-1", Kind: model.PipelineStageKindApplication, PipelineId: &pipelineId, Name: "build", Image: "builder", Script: "build", Artifacts: stringPointer(string(artifacts)), DependsOn: &dependsOn, SortOrder: sortOrder, SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageDescription: &sourceDescription, SourceTemplateStageVersion: &sourceVersion,
	}}

	err = (Service{}).validatePipelineConfiguration(context.Background(), "project-1", pipeline, stages)
	if err != nil {
		t.Fatalf("expected unbound Docker artifact to be valid, got %v", err)
	}

	strategy := model.VersionForkStrategyLatest
	pipeline.VersionForkStrategy = &strategy
	err = (Service{}).validatePipelineConfiguration(context.Background(), "project-1", pipeline, stages)
	if err == nil || !strings.Contains(err.Error(), "version strategy requires an application binding") {
		t.Fatalf("expected unbound version strategy rejection, got %v", err)
	}

	applicationId, applicationName := "application-1", "API"
	pipeline.ApplicationId, pipeline.ApplicationName, pipeline.VersionForkStrategy = &applicationId, &applicationName, nil
	err = (Service{}).validatePipelineConfiguration(context.Background(), "project-1", pipeline, stages)
	if err == nil || !strings.Contains(err.Error(), "every Docker image artifact requires a component binding") {
		t.Fatalf("expected component binding rejection, got %v", err)
	}
}

func TestPipelineStageDefinitionsRejectsInvalidApplicationStageShape(t *testing.T) {
	t.Parallel()

	pipelineId, sourceId, sourceName, sourceDescription, artifacts, dependsOn := "pipeline-1", "template-stage-1", "build", "template description", "[]", "[]"
	sortOrder, sourceVersion := 0, 0
	_, err := pipelineStageDefinitions([]model.PipelineStage{{
		Id: "stage-build", ProjectId: "project-1", Kind: model.PipelineStageKindApplication, PipelineId: &pipelineId,
		Name: "build", Image: "builder", Script: "build", Artifacts: &artifacts, DependsOn: &dependsOn, SortOrder: sortOrder,
		SourceTemplateStageId: &sourceId, SourceTemplateStageName: &sourceName, SourceTemplateStageDescription: &sourceDescription, SourceTemplateStageVersion: &sourceVersion,
	}})
	if err == nil || !strings.Contains(err.Error(), "source snapshot is required") {
		t.Fatalf("expected business validation of application stage source snapshot, got %v", err)
	}
}

func TestValidateTemplatePipelineConfigurationRejectsInvalidReferenceShape(t *testing.T) {
	t.Parallel()

	err := validateTemplatePipelineConfiguration(model.Pipeline{Id: "template-pipeline", Kind: model.PipelineKindTemplate}, []model.PipelineStageReference{{
		Id: "reference-1", PipelineId: "template-pipeline", SourceTemplateStageId: "stage-template", SourceTemplateStageName: "build", SourceTemplateStageVersion: 0,
		Name: "build", Image: "alpine", Script: "true", DependsOn: "{}", SortOrder: -1,
	}})
	if err == nil || !strings.Contains(err.Error(), "invalid template pipeline stage reference") {
		t.Fatalf("expected business validation of template stage reference, got %v", err)
	}
}

func TestTemplateStageDeletionDependencyFindsDependentStage(t *testing.T) {
	t.Parallel()

	target, dependent, err := templateStageDeletionDependency([]model.PipelineStageReference{
		{Id: "source", Name: "source", DependsOn: "[]"},
		{Id: "build", Name: "build", DependsOn: `["source"]`},
	}, "source")
	if err != nil {
		t.Fatal(err)
	}
	if target != "source" || dependent != "build" {
		t.Fatalf("dependency = (%q, %q), want (source, build)", target, dependent)
	}
}

func TestApplicationStageDeletionDependencyFindsDependentStage(t *testing.T) {
	t.Parallel()

	sourceDependencies, buildDependencies := "[]", `["source"]`
	target, dependent, err := applicationStageDeletionDependency([]model.PipelineStage{
		{Id: "source", Name: "source", DependsOn: &sourceDependencies},
		{Id: "build", Name: "build", DependsOn: &buildDependencies},
	}, "source")
	if err != nil {
		t.Fatal(err)
	}
	if target != "source" || dependent != "build" {
		t.Fatalf("dependency = (%q, %q), want (source, build)", target, dependent)
	}
}

func TestValidatePipelineVariableScopesRejectsUnknownTemplateStage(t *testing.T) {
	t.Parallel()

	pipeline := model.Pipeline{Kind: model.PipelineKindTemplate, VariableDeclarations: `[{"name":"working_dir","stage_id":"missing-stage","value":"web"}]`}
	err := validatePipelineVariableScopes(pipeline, []model.StageDefinition{{Id: "stage-build", Name: "build"}})
	if err == nil || !strings.Contains(err.Error(), "stage_id does not exist: missing-stage") {
		t.Fatalf("expected unknown stage scope error, got %v", err)
	}
}

func TestUpdatePipelineRejectsInvalidNestedVariableBeforePersisting(t *testing.T) {
	projectId := "project-1"
	stored := model.Pipeline{
		Id:                   "pipeline-1",
		ProjectId:            &projectId,
		Kind:                 model.PipelineKindTemplate,
		Name:                 "Build template",
		VariableDeclarations: `[{"name":"IMAGE","value":"base"}]`,
		Version:              3,
	}
	pipelineStore := &nestedVariableUpdatePipelineStore{pipeline: stored}
	service := Service{
		project:  nestedVariableUpdateProjectStore{},
		pipeline: pipelineStore,
	}
	variables := []map[string]any{{"name": "IMAGE", "value": "{{ MISSING }}"}}
	_, err := service.UpdatePipeline(context.Background(), "user-1", projectId, stored.Id, pipelinedto.PipelineUpdateInput{VariableDeclarations: &variables})
	if err == nil || !strings.Contains(err.Error(), "MISSING") {
		t.Fatalf("expected unknown nested variable error, got %v", err)
	}
	if pipelineStore.updated {
		t.Fatal("invalid variables must not be persisted")
	}
	if pipelineStore.pipeline.Version != 3 || pipelineStore.pipeline.VariableDeclarations != stored.VariableDeclarations {
		t.Fatalf("stored pipeline changed: %#v", pipelineStore.pipeline)
	}
}

func TestEnsurePipelineNameAvailableScopesConflictsToProject(t *testing.T) {
	projectId := "project-1"
	store := &pipelineNameCheckStore{pipeline: model.Pipeline{Id: "pipeline-1"}}
	service := Service{pipeline: store}

	err := service.ensurePipelineNameAvailable(context.Background(), projectId, model.PipelineKindApplication, "Build", "")
	if err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("duplicate pipeline name error = %v, want conflict", err)
	}
	if store.projectId != projectId || store.kind != model.PipelineKindApplication || store.name != "Build" {
		t.Fatalf("name lookup scope = (%q, %q, %q), want (%q, %q, %q)", store.projectId, store.kind, store.name, projectId, model.PipelineKindApplication, "Build")
	}

	if err := service.ensurePipelineNameAvailable(context.Background(), projectId, model.PipelineKindApplication, "Build", "pipeline-1"); err != nil {
		t.Fatalf("current pipeline name should be available: %v", err)
	}

	store.err = repository.ErrNotFound
	if err := service.ensurePipelineNameAvailable(context.Background(), projectId, model.PipelineKindApplication, "New", ""); err != nil {
		t.Fatalf("unclaimed pipeline name should be available: %v", err)
	}
}

type pipelineNameCheckStore struct {
	repository.PipelineStore
	pipeline  model.Pipeline
	err       error
	projectId string
	kind      string
	name      string
}

func (s *pipelineNameCheckStore) PipelineByName(_ context.Context, projectId, kind, name string) (model.Pipeline, error) {
	s.projectId, s.kind, s.name = projectId, kind, name
	return s.pipeline, s.err
}

type nestedVariableUpdateProjectStore struct{}

func (nestedVariableUpdateProjectStore) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project-1"}, nil
}

func (nestedVariableUpdateProjectStore) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type nestedVariableUpdatePipelineStore struct {
	repository.PipelineStore
	pipeline model.Pipeline
	updated  bool
}

func (s *nestedVariableUpdatePipelineStore) Pipeline(context.Context, string, string) (model.Pipeline, error) {
	return s.pipeline, nil
}

func (*nestedVariableUpdatePipelineStore) TemplatePipelineStageReferences(context.Context, string, string) ([]model.PipelineStageReference, error) {
	return []model.PipelineStageReference{}, nil
}

func (s *nestedVariableUpdatePipelineStore) UpdatePipeline(_ context.Context, _ string, pipeline model.Pipeline) error {
	s.updated = true
	s.pipeline = pipeline
	return nil
}

func TestSourceCommitArtifactForStageUsesTransitiveDependency(t *testing.T) {
	t.Parallel()

	componentName := "api"
	artifact, err := sourceCommitArtifactForStage(model.StageDefinition{
		Id:        "build",
		Name:      "build",
		DependsOn: []string{"source"},
		Artifacts: []model.ArtifactConfig{{Name: "image", Collector: "docker_image", ComponentName: &componentName}},
	}, stageDefinitionsById([]model.StageDefinition{
		{Id: "source", Name: "source", Artifacts: []model.ArtifactConfig{{Name: "commit", Collector: "command", Command: "git rev-parse HEAD", Format: "git_object_id"}}},
		{Id: "build", Name: "build", DependsOn: []string{"source"}},
	}))
	if err != nil {
		t.Fatalf("resolve source commit artifact: %v", err)
	}
	if artifact.Name != "commit" {
		t.Fatalf("expected commit artifact, got %q", artifact.Name)
	}
}

func TestTemplateDifferencesOnlyIncludesChangedFields(t *testing.T) {
	t.Parallel()

	differences := templateDifferences(model.PipelineStageNode{
		SourceTemplateStageName:        "Build image",
		Image:                          "docker:26",
		Script:                         "docker build .",
		SourceTemplateStageDescription: "build stage",
		Artifacts:                      stringPointer("[]"),
	}, model.PipelineStage{
		Name:        "Build image",
		Image:       "docker:27",
		Script:      "docker build .",
		Description: "build stage",
		Artifacts:   stringPointer("[]"),
	})
	if len(differences) != 1 || differences[0].Field != "image" {
		t.Fatalf("differences = %#v, want only image", differences)
	}
	if differences[0].Current != "docker:26" || differences[0].Target != "docker:27" {
		t.Fatalf("image difference = %#v", differences[0])
	}
}

func stringPointer(value string) *string { return &value }

type countingProjectStore struct {
	projectCalls    int
	membershipCalls int
}

func (s *countingProjectStore) Project(context.Context, string) (model.Project, error) {
	s.projectCalls++
	return model.Project{Id: "project-1"}, nil
}

func (s *countingProjectStore) IsProjectMember(context.Context, string, string) (bool, error) {
	s.membershipCalls++
	return true, nil
}

type stubRepoStore struct {
	repository.RepositoryStore
	repo  model.Repository
	calls int
}

func (s *stubRepoStore) Repository(context.Context, string) (model.Repository, error) {
	s.calls++
	return s.repo, nil
}

type stubAppStore struct {
	repository.ApplicationStore
	app          model.Application
	version      model.Version
	components   []model.VersionComponent
	versionCalls int
}

func (s *stubAppStore) Application(context.Context, string, string) (model.Application, error) {
	return s.app, nil
}

func (s *stubAppStore) Version(context.Context, string, string) (model.Version, error) {
	s.versionCalls++
	return s.version, nil
}

func (s *stubAppStore) VersionComponentsByVersion(context.Context, string, string) ([]model.VersionComponent, error) {
	return s.components, nil
}

type usecasePipelineStoreStub struct {
	repository.PipelineStore
	pipelines                map[string]model.Pipeline
	listPage                 repository.Page[model.Pipeline]
	referencesByPipeline     map[string][]model.PipelineStageReference
	stagesByPipeline         map[string][]model.PipelineStage
	stageTemplates           map[string]model.PipelineStage
	snapshotsByVersion       map[int]model.PipelineSnapshot
	stageTemplateCalls       int
	applicationStagesCalls   int
	createPipelineErr        error
	updatePipelineErr        error
	deletePipelineErr        error
	createStageTemplateErr   error
	updateStageTemplateErr   error
	deleteStageTemplateErr   error
	createAppPipelineErr     error
	updateAppStagesErr       error
	updateAppIfVersionErr    error
	createSnapshotErr        error
	updateAppIfVersionCalled bool
	createSnapshotCalls      int
	callOrder                []string
}

func (s *usecasePipelineStoreStub) Pipeline(_ context.Context, _ string, id string) (model.Pipeline, error) {
	if item, ok := s.pipelines[id]; ok {
		return item, nil
	}
	return model.Pipeline{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) PipelineByName(context.Context, string, string, string) (model.Pipeline, error) {
	return model.Pipeline{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) ListPipelines(context.Context, string, string, int, int, string) (repository.Page[model.Pipeline], error) {
	return s.listPage, nil
}

func (s *usecasePipelineStoreStub) CreatePipeline(_ context.Context, item model.Pipeline) error {
	if s.createPipelineErr != nil {
		return s.createPipelineErr
	}
	if s.pipelines == nil {
		s.pipelines = map[string]model.Pipeline{}
	}
	s.pipelines[item.Id] = item
	return nil
}

func (s *usecasePipelineStoreStub) UpdatePipeline(_ context.Context, _ string, item model.Pipeline) error {
	if s.updatePipelineErr != nil {
		return s.updatePipelineErr
	}
	if s.pipelines == nil {
		s.pipelines = map[string]model.Pipeline{}
	}
	s.pipelines[item.Id] = item
	return nil
}

func (s *usecasePipelineStoreStub) DeletePipeline(context.Context, string, string) error {
	return s.deletePipelineErr
}

func (s *usecasePipelineStoreStub) PipelineStageTemplate(_ context.Context, _ string, id string) (model.PipelineStage, error) {
	s.stageTemplateCalls++
	if item, ok := s.stageTemplates[id]; ok {
		return item, nil
	}
	return model.PipelineStage{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) PipelineStageTemplateByName(context.Context, string, string) (model.PipelineStage, error) {
	return model.PipelineStage{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) CreatePipelineStageTemplate(context.Context, model.PipelineStage) error {
	return s.createStageTemplateErr
}

func (s *usecasePipelineStoreStub) UpdatePipelineStageTemplate(context.Context, string, model.PipelineStage) error {
	return s.updateStageTemplateErr
}

func (s *usecasePipelineStoreStub) DeletePipelineStageTemplate(context.Context, string, string) error {
	return s.deleteStageTemplateErr
}

func (s *usecasePipelineStoreStub) TemplatePipelineStageReferences(_ context.Context, _ string, pipelineId string) ([]model.PipelineStageReference, error) {
	return append([]model.PipelineStageReference(nil), s.referencesByPipeline[pipelineId]...), nil
}

func (s *usecasePipelineStoreStub) ApplicationPipelineStages(_ context.Context, _ string, pipelineId string) ([]model.PipelineStage, error) {
	s.applicationStagesCalls++
	return append([]model.PipelineStage(nil), s.stagesByPipeline[pipelineId]...), nil
}

func (s *usecasePipelineStoreStub) UpdateTemplatePipelineWithReferences(_ context.Context, _ string, pipeline model.Pipeline, references []model.PipelineStageReference) error {
	if s.referencesByPipeline == nil {
		s.referencesByPipeline = map[string][]model.PipelineStageReference{}
	}
	s.referencesByPipeline[pipeline.Id] = references
	return nil
}

func (s *usecasePipelineStoreStub) CreateApplicationPipelineWithStages(context.Context, model.Pipeline, []model.PipelineStage) error {
	return s.createAppPipelineErr
}

func (s *usecasePipelineStoreStub) UpdateApplicationPipelineWithStages(context.Context, string, model.Pipeline, []model.PipelineStage) error {
	return s.updateAppStagesErr
}

func (s *usecasePipelineStoreStub) UpdateApplicationPipelineWithStagesIfVersion(context.Context, string, model.Pipeline, []model.PipelineStage, int) error {
	s.updateAppIfVersionCalled = true
	s.callOrder = append(s.callOrder, "update_app_if_version")
	return s.updateAppIfVersionErr
}

func (s *usecasePipelineStoreStub) PipelineSnapshotAtVersion(_ context.Context, _ string, _ string, version int) (model.PipelineSnapshot, error) {
	if snap, ok := s.snapshotsByVersion[version]; ok {
		return snap, nil
	}
	return model.PipelineSnapshot{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) LatestPipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return model.PipelineSnapshot{}, repository.ErrNotFound
}

func (s *usecasePipelineStoreStub) CreatePipelineSnapshot(_ context.Context, snapshot model.PipelineSnapshot) error {
	s.createSnapshotCalls++
	s.callOrder = append(s.callOrder, "create_snapshot")
	if s.createSnapshotErr != nil {
		return s.createSnapshotErr
	}
	if s.snapshotsByVersion == nil {
		s.snapshotsByVersion = map[int]model.PipelineSnapshot{}
	}
	s.snapshotsByVersion[snapshot.PipelineVersion] = snapshot
	return nil
}

func (s *usecasePipelineStoreStub) PipelineSnapshot(_ context.Context, _ string, _ string) (model.PipelineSnapshot, error) {
	for _, snap := range s.snapshotsByVersion {
		return snap, nil
	}
	return model.PipelineSnapshot{}, repository.ErrNotFound
}

func TestImportPipelineStageAuthenticatesProjectMembershipOnce(t *testing.T) {
	t.Parallel()

	version := 1
	projectStore := &countingProjectStore{}
	pipelineStore := &usecasePipelineStoreStub{
		pipelines: map[string]model.Pipeline{
			"template-1": {Id: "template-1", Kind: model.PipelineKindTemplate, Name: "Template", VariableDeclarations: "[]", Version: 1},
		},
		stageTemplates: map[string]model.PipelineStage{
			"stage-tpl-1": {Id: "stage-tpl-1", Kind: model.PipelineStageKindTemplate, Name: "Build", Image: "docker:27", Script: "echo ok", Version: &version},
		},
	}
	service := Service{project: projectStore, pipeline: pipelineStore}

	detail, err := service.ImportPipelineStage(context.Background(), "user-1", "project-1", "template-1", pipelinedto.PipelineStageImportInput{
		SourceTemplateStageId: "stage-tpl-1",
		SortOrder:             0,
	})
	if err != nil {
		t.Fatalf("import pipeline stage: %v", err)
	}
	if len(detail.StageNodes) != 1 {
		t.Fatalf("stage nodes = %+v", detail.StageNodes)
	}
	if projectStore.projectCalls != 1 || projectStore.membershipCalls != 1 {
		t.Fatalf("auth calls = (project:%d, member:%d), want (1, 1)", projectStore.projectCalls, projectStore.membershipCalls)
	}
	if pipelineStore.stageTemplateCalls != 1 {
		t.Fatalf("stageTemplateCalls = %d, want 1", pipelineStore.stageTemplateCalls)
	}
}

func TestListPipelinesSharesStageTemplateCacheAcrossPipelinesAndStages(t *testing.T) {
	t.Parallel()

	version := 3
	projectStore := &countingProjectStore{}
	pipelineStore := &usecasePipelineStoreStub{
		listPage: repository.Page[model.Pipeline]{
			Items: []model.Pipeline{
				{Id: "tpl-1", Kind: model.PipelineKindTemplate, Name: "T1", VariableDeclarations: "[]", Version: 1},
				{Id: "tpl-2", Kind: model.PipelineKindTemplate, Name: "T2", VariableDeclarations: "[]", Version: 1},
			},
			Total: 2, Page: 1, PerPage: 20,
		},
		referencesByPipeline: map[string][]model.PipelineStageReference{
			"tpl-1": {
				{Id: "ref-1", PipelineId: "tpl-1", SourceTemplateStageId: "shared-tpl", SourceTemplateStageName: "Build", SourceTemplateStageVersion: 1, Name: "Build A", Image: "alpine", Script: "echo a", Artifacts: "[]", DependsOn: "[]", SortOrder: 0},
				{Id: "ref-2", PipelineId: "tpl-1", SourceTemplateStageId: "shared-tpl", SourceTemplateStageName: "Build", SourceTemplateStageVersion: 2, Name: "Build B", Image: "alpine", Script: "echo b", Artifacts: "[]", DependsOn: "[]", SortOrder: 1},
			},
			"tpl-2": {
				{Id: "ref-3", PipelineId: "tpl-2", SourceTemplateStageId: "shared-tpl", SourceTemplateStageName: "Build", SourceTemplateStageVersion: 1, Name: "Build C", Image: "alpine", Script: "echo c", Artifacts: "[]", DependsOn: "[]", SortOrder: 0},
			},
		},
		stageTemplates: map[string]model.PipelineStage{
			"shared-tpl": {Id: "shared-tpl", Kind: model.PipelineStageKindTemplate, Name: "Build", Image: "alpine", Script: "echo", Version: &version},
		},
	}
	service := Service{project: projectStore, pipeline: pipelineStore}

	page, err := service.ListPipelines(context.Background(), "user-1", "project-1", model.PipelineKindTemplate, 1, 20, "")
	if err != nil {
		t.Fatalf("list pipelines: %v", err)
	}
	if len(page.Items) != 2 || len(page.Items[0].StageNodes) != 2 || len(page.Items[1].StageNodes) != 1 {
		t.Fatalf("unexpected page items: %+v", page.Items)
	}
	if pipelineStore.stageTemplateCalls != 1 {
		t.Fatalf("stageTemplateCalls = %d, want 1 (shared across all stages and pipelines)", pipelineStore.stageTemplateCalls)
	}
	if got := page.Items[1].StageNodes[0].LatestTemplateStageVersion; got == nil || *got != 3 {
		t.Fatalf("latest template version = %v, want 3", got)
	}
}

func TestApplyPipelineStageTemplateUpdateMapsMissingReferenceAndAvoidsRedundantLoads(t *testing.T) {
	t.Parallel()

	projectId, pipelineId, sourcePipelineId, sourceTemplateName, repoId, repoName := "project-1", "app-1", "tpl-1", "Template", "repo-1", "Repo"
	sourcePipelineVersion, currentStageVersion, latestStageVersion := 1, 1, 2
	stageTplId, stageTplName, stageTplDesc := "stage-tpl-1", "Build", "desc"
	artifacts, dependsOn := "[]", "[]"
	pipelineStore := &usecasePipelineStoreStub{
		pipelines: map[string]model.Pipeline{
			pipelineId: {
				Id: pipelineId, ProjectId: &projectId, Kind: model.PipelineKindApplication,
				SourcePipelineId: &sourcePipelineId, SourceTemplateName: &sourceTemplateName, SourceTemplateVersion: &sourcePipelineVersion,
				RepositoryId: &repoId, RepositoryName: &repoName, Name: "App", VariableDeclarations: "[]", Version: 1,
			},
		},
		stagesByPipeline: map[string][]model.PipelineStage{
			pipelineId: {{
				Id: "stage-1", ProjectId: projectId, Kind: model.PipelineStageKindApplication, PipelineId: &pipelineId,
				Name: "Build", Image: "docker:26", Script: "echo old", Artifacts: &artifacts, DependsOn: &dependsOn,
				SourceTemplateStageId: &stageTplId, SourceTemplateStageName: &stageTplName,
				SourceTemplateStageVersion: &currentStageVersion, SourceTemplateStageDescription: &stageTplDesc,
			}},
		},
		stageTemplates: map[string]model.PipelineStage{
			stageTplId: {
				Id: stageTplId, Kind: model.PipelineStageKindTemplate, Name: stageTplName, Image: "docker:27",
				Script: "echo new", Description: stageTplDesc, Artifacts: &artifacts, Version: &latestStageVersion,
			},
		},
		updateAppStagesErr: repository.ErrMissingReference,
	}
	service := Service{
		project:     &countingProjectStore{},
		pipeline:    pipelineStore,
		repository:  &stubRepoStore{repo: model.Repository{Id: repoId, Name: repoName}},
		transaction: pipelineTestTxRunner{},
	}

	_, err := service.ApplyPipelineStageTemplateUpdate(context.Background(), "user-1", projectId, pipelineId, "stage-1", pipelinedto.PipelineStageTemplateApplyUpdateInput{
		ExpectedSourceTemplateStageVersion: 1,
		TargetTemplateStageVersion:         2,
	})
	if err == nil || !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "Archive registry does not exist") {
		t.Fatalf("error = %v, want KindValidation archive registry message", err)
	}
	if pipelineStore.stageTemplateCalls != 1 || pipelineStore.applicationStagesCalls != 1 {
		t.Fatalf("calls = (template:%d, stages:%d), want (1, 1)", pipelineStore.stageTemplateCalls, pipelineStore.applicationStagesCalls)
	}
}

type pipelineTestTxRunner struct{}

func (pipelineTestTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestApplyPipelineTemplateUpdateCreatesSnapshotBeforeUpdatingPipeline(t *testing.T) {
	t.Parallel()

	projectId, pipelineId, sourcePipelineId, sourceTemplateName, repoId, repoName := "project-1", "app-1", "tpl-1", "Template", "repo-1", "Repo"
	sourcePipelineVersion := 1
	pipelineStore := &usecasePipelineStoreStub{
		pipelines: map[string]model.Pipeline{
			pipelineId: {
				Id: pipelineId, ProjectId: &projectId, Kind: model.PipelineKindApplication,
				SourcePipelineId: &sourcePipelineId, SourceTemplateName: &sourceTemplateName, SourceTemplateVersion: &sourcePipelineVersion,
				RepositoryId: &repoId, RepositoryName: &repoName, Name: "App", VariableDeclarations: "[]", Version: 1,
			},
			sourcePipelineId: {
				Id: sourcePipelineId, Kind: model.PipelineKindTemplate, Name: sourceTemplateName,
				VariableDeclarations: "[]", Version: 2,
			},
		},
		snapshotsByVersion: map[int]model.PipelineSnapshot{
			1: {Id: "snap-1", PipelineId: sourcePipelineId, PipelineVersion: 1, StagesSnapshot: "[]", VariablesSnapshot: "[]"},
		},
		createSnapshotErr: errors.New("snapshot write failed"),
	}
	service := Service{
		project:     &countingProjectStore{},
		pipeline:    pipelineStore,
		repository:  &stubRepoStore{repo: model.Repository{Id: repoId, Name: repoName}},
		transaction: pipelineTestTxRunner{},
	}

	_, err := service.ApplyPipelineTemplateUpdate(context.Background(), "user-1", projectId, pipelineId, pipelinedto.PipelineTemplateApplyUpdateInput{
		ExpectedPipelineVersion:       1,
		ExpectedSourceTemplateVersion: 1,
		TargetSourceTemplateVersion:   2,
	})
	if err == nil {
		t.Fatal("expected snapshot creation failure")
	}
	if pipelineStore.updateAppIfVersionCalled {
		t.Fatal("UpdateApplicationPipelineWithStagesIfVersion must not run before template snapshot succeeds")
	}
	if pipelineStore.createSnapshotCalls != 1 {
		t.Fatalf("createSnapshotCalls = %d, want 1", pipelineStore.createSnapshotCalls)
	}
}

func TestWriteAndDeletePathsMapDuplicateAndReferencedRepositoryErrors(t *testing.T) {
	t.Parallel()

	projectId := "project-1"
	version := 1
	templatePipeline := model.Pipeline{Id: "tpl-1", Kind: model.PipelineKindTemplate, Name: "Template", VariableDeclarations: "[]", Version: 1}
	stageTemplate := model.PipelineStage{Id: "stage-1", Kind: model.PipelineStageKindTemplate, Name: "Build", Image: "alpine", Script: "echo ok", Version: &version}

	store := &usecasePipelineStoreStub{
		pipelines:              map[string]model.Pipeline{templatePipeline.Id: templatePipeline},
		stageTemplates:         map[string]model.PipelineStage{stageTemplate.Id: stageTemplate},
		createPipelineErr:      repository.ErrDuplicate,
		updatePipelineErr:      repository.ErrDuplicate,
		deletePipelineErr:      repository.ErrReferenced,
		createStageTemplateErr: repository.ErrDuplicate,
		updateStageTemplateErr: repository.ErrDuplicate,
		deleteStageTemplateErr: repository.ErrReferenced,
		createAppPipelineErr:   repository.ErrDuplicate,
	}
	service := Service{
		project:     &countingProjectStore{},
		pipeline:    store,
		repository:  &stubRepoStore{repo: model.Repository{Id: "repo-1", Name: "Repo"}},
		transaction: pipelineTestTxRunner{},
	}

	if _, err := service.CreatePipeline(context.Background(), "user-1", pipelinedto.PipelineCreateInput{
		ProjectId: projectId, Kind: model.PipelineKindTemplate, Name: "New Template",
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("CreatePipeline ErrDuplicate = %v, want KindConflict", err)
	}
	updatedName := "Renamed Template"
	if _, err := service.UpdatePipeline(context.Background(), "user-1", projectId, templatePipeline.Id, pipelinedto.PipelineUpdateInput{
		Name: &updatedName,
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("UpdatePipeline ErrDuplicate = %v, want KindConflict", err)
	}
	if _, err := service.InstantiatePipeline(context.Background(), "user-1", projectId, templatePipeline.Id, pipelinedto.PipelineInstantiateInput{
		Name: "App Pipeline", RepositoryId: "repo-1",
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("InstantiatePipeline ErrDuplicate = %v, want KindConflict", err)
	}
	if err := service.DeletePipeline(context.Background(), "user-1", projectId, templatePipeline.Id); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("DeletePipeline ErrReferenced = %v, want KindValidation", err)
	}
	if _, err := service.CreatePipelineStageTemplate(context.Background(), "user-1", pipelinedto.PipelineStageTemplateCreateInput{
		ProjectId: projectId, Name: "New Stage", Image: "alpine", Script: "echo ok",
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("CreatePipelineStageTemplate ErrDuplicate = %v, want KindConflict", err)
	}
	updatedStageName := "Renamed Stage"
	if _, err := service.UpdatePipelineStageTemplate(context.Background(), "user-1", projectId, stageTemplate.Id, pipelinedto.PipelineStageTemplateUpdateInput{
		Name: &updatedStageName,
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("UpdatePipelineStageTemplate ErrDuplicate = %v, want KindConflict", err)
	}
	if err := service.DeletePipelineStageTemplate(context.Background(), "user-1", projectId, stageTemplate.Id); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("DeletePipelineStageTemplate ErrReferenced = %v, want KindValidation", err)
	}
}

func TestInstantiatePipelineReusesLoadedRepositoryVersionAndStages(t *testing.T) {
	t.Parallel()

	projectId, appId, versionId, repoId := "project-1", "app-1", "ver-1", "repo-1"
	template := model.Pipeline{Id: "tpl-1", Kind: model.PipelineKindTemplate, Name: "Template", VariableDeclarations: "[]", Version: 1}
	stageTplVersion := 1
	pipelineStore := &usecasePipelineStoreStub{
		pipelines: map[string]model.Pipeline{template.Id: template},
		referencesByPipeline: map[string][]model.PipelineStageReference{
			template.Id: {
				{
					Id: "ref-src", PipelineId: template.Id, SourceTemplateStageId: "tpl-src", SourceTemplateStageName: "Source", SourceTemplateStageVersion: 1,
					Name: "source", Image: "alpine", Script: "git rev-parse HEAD",
					Artifacts: `[{"name":"commit","collector":"command","command":"git rev-parse HEAD","format":"git_object_id"}]`,
					DependsOn: "[]", SortOrder: 0,
				},
				{
					Id: "ref-build", PipelineId: template.Id, SourceTemplateStageId: "tpl-build", SourceTemplateStageName: "Build", SourceTemplateStageVersion: 1,
					Name: "build", Image: "docker:27", Script: "docker build .",
					Artifacts: `[{"name":"image","collector":"docker_image","reference":"registry.example/app:latest"}]`,
					DependsOn: `["ref-src"]`, SortOrder: 1,
				},
			},
		},
		stageTemplates: map[string]model.PipelineStage{
			"tpl-src":   {Id: "tpl-src", Kind: model.PipelineStageKindTemplate, Name: "Source", Image: "alpine", Version: &stageTplVersion},
			"tpl-build": {Id: "tpl-build", Kind: model.PipelineStageKindTemplate, Name: "Build", Image: "docker:27", Version: &stageTplVersion},
		},
	}
	repoStore := &stubRepoStore{repo: model.Repository{Id: repoId, Name: "Repo", DefaultBranch: "main"}}
	appStore := &stubAppStore{
		app:        model.Application{Id: appId, Name: "App"},
		version:    model.Version{Id: versionId, ApplicationId: appId, Label: "v1.0.0"},
		components: []model.VersionComponent{{Name: "api"}},
	}
	service := Service{
		project:     &countingProjectStore{},
		pipeline:    pipelineStore,
		application: appStore,
		repository:  repoStore,
		transaction: pipelineTestTxRunner{},
	}

	strategy := model.VersionForkStrategyFixed
	detail, err := service.InstantiatePipeline(context.Background(), "user-1", projectId, template.Id, pipelinedto.PipelineInstantiateInput{
		Name:                "App Build",
		RepositoryId:        repoId,
		ApplicationId:       &appId,
		VersionForkStrategy: &strategy,
		FixedVersionId:      &versionId,
		ArtifactBindings:    []pipelinedto.PipelineArtifactBinding{{StageId: "ref-build", ArtifactName: "image", ComponentName: "api"}},
	})
	if err != nil {
		t.Fatalf("instantiate pipeline: %v", err)
	}
	if len(detail.StageNodes) != 2 {
		t.Fatalf("stage nodes = %d, want 2", len(detail.StageNodes))
	}
	if repoStore.calls != 1 {
		t.Fatalf("repository lookups = %d, want 1", repoStore.calls)
	}
	if appStore.versionCalls != 1 {
		t.Fatalf("fixed version lookups = %d, want 1", appStore.versionCalls)
	}
	if pipelineStore.applicationStagesCalls != 0 {
		t.Fatalf("applicationStagesCalls = %d, want 0 (reused materialized stages)", pipelineStore.applicationStagesCalls)
	}
}
