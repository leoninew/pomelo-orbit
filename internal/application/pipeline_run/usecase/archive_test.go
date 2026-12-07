package pipelinerunsvc

import (
	"context"
	"strings"
	"testing"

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

func TestFreezeArchiveTargetsCapturesRegistryAndRunTag(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"private","image_name":"api"}]`
	registries := archiveRegistryFacts{byId: map[string]model.ArtifactRegistry{
		"private": {Name: "Private", Host: "registry.example.test", Namespace: "team", CredentialId: "push-credential"},
	}}
	targets, err := freezeArchiveTargets(t.Context(), registries, "run-id", []model.PipelineStage{{Id: "build", Artifacts: &artifacts}})
	want := model.RunArchiveTarget{
		StageId: "build", ArtifactName: "service", RegistryId: "private", RegistryName: "Private", Host: "registry.example.test",
		Namespace: "team", ImageName: "api", CredentialId: "push-credential", Tag: "run-run-id",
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
			targets, err := freezeArchiveTargets(t.Context(), registries, "42", stages)
			if err != nil || len(targets) != 1 {
				t.Fatalf("freeze archive targets: %+v, %v", targets, err)
			}
			if got, want := ArchiveImageRef(targets[0]), "docker.io/library/api:run-42"; got != want {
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
	_, err := freezeArchiveTargets(t.Context(), registries, "42", []model.PipelineStage{{Id: "build", Artifacts: &artifacts}})
	if err == nil || !strings.Contains(err.Error(), "Duplicate archive image address: docker.io/library/api") {
		t.Fatalf("expected canonical address conflict, got %v", err)
	}
}
