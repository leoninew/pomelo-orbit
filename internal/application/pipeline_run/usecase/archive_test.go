package pipelinerunsvc

import (
	"context"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type archiveRegistryFacts map[string]model.ArtifactRegistry

func (facts archiveRegistryFacts) ArtifactRegistry(_ context.Context, id string) (model.ArtifactRegistry, error) {
	return facts[id], nil
}

func TestFreezeArchiveTargetsCapturesRegistryAndRunTag(t *testing.T) {
	artifacts := `[{"name":"service","collector":"docker_image","registry_id":"private","image_name":"api"}]`
	registries := archiveRegistryFacts{
		"private": {Host: "registry.example.test", Namespace: "team", CredentialId: "push-credential"},
	}
	targets, err := freezeArchiveTargets(t.Context(), registries, "run-id", []model.PipelineStage{{Id: "build", Artifacts: &artifacts}})
	want := model.RunArchiveTarget{
		StageId: "build", ArtifactName: "service", RegistryId: "private", Host: "registry.example.test",
		Namespace: "team", ImageName: "api", CredentialId: "push-credential", Tag: "run-run-id",
	}
	if err != nil || len(targets) != 1 || targets[0] != want {
		t.Fatalf("freeze archive targets: %+v, %v", targets, err)
	}
}
