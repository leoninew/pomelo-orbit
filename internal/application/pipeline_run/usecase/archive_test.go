package pipelinerunsvc

import (
	"context"
	"strings"
	"testing"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type archiveRegistryFacts struct {
	repository.ArtifactRegistryReader
	byId map[string]model.ArtifactRegistry
}

func (facts archiveRegistryFacts) ArtifactRegistry(_ context.Context, id string) (model.ArtifactRegistry, error) {
	return facts.byId[id], nil
}

func TestFreezeArchiveTargetsCapturesRegistryAndRuntimeDatetimeTag(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"private","image_name":"api"}]`
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"private": {Name: "Private", Host: "registry.example.test", Namespace: "team", CredentialId: "push-credential"},
	}}
	targets, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", []model.PipelineStage{{Id: "build", Artifacts: &artifacts}})
	want := model.RunArchiveTarget{
		StageId: "build", ArtifactName: "service", RegistryId: "private", RegistryName: "Private", Host: "registry.example.test",
		Namespace: "team", ImageName: "api", CredentialId: "push-credential", Tag: "20261215-120530",
	}
	if err != nil || len(targets) != 1 || targets[0] != want {
		t.Fatalf("freeze archive targets: %+v, %v", targets, err)
	}
}

func TestFreezeArchiveTargetsUsesCanonicalDockerHubAddress(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"registry","image_name":"api"}]`
	stages := []model.PipelineStage{{Id: "build", Artifacts: &artifacts}}
	for _, host := range []string{"index.docker.io", "docker.io", "INDEX.DOCKER.IO"} {
		t.Run(host, func(t *testing.T) {
			registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{"registry": {Host: host}}}
			targets, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", stages)
			if err != nil || len(targets) != 1 {
				t.Fatalf("freeze archive targets: %+v, %v", targets, err)
			}
			if got, want := ArchiveImageRef(targets[0]), "docker.io/library/api:20261215-120530"; got != want {
				t.Fatalf("image reference = %q, want %q", got, want)
			}
		})
	}
}

func TestFreezeArchiveTargetsRejectsEquivalentDockerHubAddresses(t *testing.T) {
	artifacts := `[
		{"name":"service","collector":"docker_image","registry_id":"alias","image_name":"api"},
		{"name":"worker","collector":"docker_image","registry_id":"canonical","image_name":"api"}
	]`
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"alias":     {Host: "index.docker.io"},
		"canonical": {Host: "docker.io", Namespace: "library"},
	}}
	_, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", []model.PipelineStage{{Id: "build", Artifacts: &artifacts}})
	if err == nil || !strings.Contains(err.Error(), "Duplicate archive image address: docker.io/library/api") {
		t.Fatalf("expected canonical address conflict, got %v", err)
	}
}

type archiveTriggerPipelineStore struct {
	runTargetPipelineStore
	stages []model.PipelineStage
}

func (store *archiveTriggerPipelineStore) ApplicationPipelineStages(context.Context, string, string) ([]model.PipelineStage, error) {
	return store.stages, nil
}

func TestTriggerPipelineFreezesArchiveTargetTagFromRuntimeDatetime(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","reference":"api:{{ runtime_datetime }}","registry_id":"private","image_name":"api"}]`
	environment := &runTargetEnvironmentStore{target: readyLocalTarget()}
	repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: model.RepositoryTypeLocalDirectory, RepositoryUrl: "/srv/source", DefaultBranch: "main"}
	service, _ := targetTestService(environment, repo)
	baseStore := service.store.pipeline.(*runTargetPipelineStore)
	service.store.pipeline = &archiveTriggerPipelineStore{
		runTargetPipelineStore: *baseStore,
		stages:                 []model.PipelineStage{{Id: "stage-1", Name: "build", Script: "echo build", Artifacts: &artifacts}},
	}
	service.registries = archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"private": {Name: "Private", Host: "registry.example.test", Namespace: "team", CredentialId: "push-credential"},
	}}

	created, err := service.TriggerPipeline(t.Context(), "user-1", "project-1", "pipeline-1", "")
	if err != nil {
		t.Fatalf("TriggerPipeline: %v", err)
	}
	_, values, err := pipelinevariable.UnmarshalRuntimeVariableSnapshot(created.Run.VariablesSnapshot)
	if err != nil {
		t.Fatalf("UnmarshalRuntimeVariableSnapshot: %v", err)
	}
	wantTag, _ := values.Global["runtime_datetime"].(string)
	if wantTag == "" || len(created.Run.ArchiveTargets) != 1 || created.Run.ArchiveTargets[0].Tag != wantTag {
		t.Fatalf("archive targets = %+v, runtime_datetime = %q", created.Run.ArchiveTargets, wantTag)
	}
}
