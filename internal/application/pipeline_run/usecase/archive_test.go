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
	pushCred := "push-credential"
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"private","image_name":"api"}]`
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"private": {Name: "Private", Host: "registry.example.test", Namespace: "team", PushCredentialId: &pushCred},
	}}
	targets, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", []model.PipelineStageNode{{Id: "build", Artifacts: artifacts}})
	want := model.RunArchiveTarget{
		StageId: "build", ArtifactName: "service", RegistryId: "private", RegistryName: "Private", Host: "registry.example.test",
		Namespace: "team", ImageName: "api", CredentialId: "push-credential", Tag: "20261215-120530",
	}
	if err != nil || len(targets) != 1 || targets[0] != want {
		t.Fatalf("freeze archive targets: %+v, %v", targets, err)
	}
}

func TestFreezeArchiveTargetsRejectsMissingPushCredential(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"pull-only","image_name":"api"}]`
	pullCred := "pull-credential"
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"pull-only": {Name: "PullOnly", Host: "registry.example.test", Namespace: "team", PullCredentialId: &pullCred},
	}}
	if _, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", []model.PipelineStageNode{{Id: "build", Artifacts: artifacts}}); err == nil || !strings.Contains(err.Error(), "no push credential") {
		t.Fatalf("expected missing push credential error, got %v", err)
	}
}

func TestFreezeArchiveTargetsUsesCanonicalDockerHubAddress(t *testing.T) {
	pushCred := "push-credential"
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"registry","image_name":"api"}]`
	stages := []model.PipelineStageNode{{Id: "build", Artifacts: artifacts}}
	for _, host := range []string{"index.docker.io", "docker.io", "INDEX.DOCKER.IO"} {
		t.Run(host, func(t *testing.T) {
			registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{"registry": {Host: host, PushCredentialId: &pushCred}}}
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
	pushCred := "push-credential"
	artifacts := `[
		{"name":"service","collector":"docker_image","registry_id":"alias","image_name":"api"},
		{"name":"worker","collector":"docker_image","registry_id":"canonical","image_name":"api"}
	]`
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"alias":     {Host: "index.docker.io", PushCredentialId: &pushCred},
		"canonical": {Host: "docker.io", Namespace: "library", PushCredentialId: &pushCred},
	}}
	_, err := freezeArchiveTargets(t.Context(), registries, "20261215-120530", []model.PipelineStageNode{{Id: "build", Artifacts: artifacts}})
	if err == nil || !strings.Contains(err.Error(), "Duplicate archive image address: docker.io/library/api") {
		t.Fatalf("expected canonical address conflict, got %v", err)
	}
}

type archiveTriggerPipelineStore struct {
	runTargetPipelineStore
	stages []model.PipelineStageNode
}

func (store *archiveTriggerPipelineStore) PipelineStageNodes(context.Context, string, string) ([]model.PipelineStageNode, error) {
	return store.stages, nil
}

func TestTriggerPipelineFreezesArchiveTargetTagFromRuntimeDatetime(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","reference":"api:{{ runtime_datetime }}","registry_id":"private","image_name":"api"}]`
	environment := &runTargetEnvironmentStore{target: readyLocalTarget()}
	repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: model.RepositoryTypeLocalDirectory, RepositoryUrl: "/srv/source", DefaultBranch: "main"}
	service, _ := targetTestService(environment, repo)
	baseStore := service.pipelines.(*runTargetPipelineStore)
	service.pipelines = &archiveTriggerPipelineStore{
		runTargetPipelineStore: *baseStore,
		stages:                 []model.PipelineStageNode{{Id: "stage-1", Name: "build", Script: "echo build", Artifacts: artifacts}},
	}
	pushCred := "push-credential"
	service.registries = archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"private": {Name: "Private", Host: "registry.example.test", Namespace: "team", PushCredentialId: &pushCred},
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
