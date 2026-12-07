package pipelinesvc

import (
	"context"
	"encoding/json"
	"testing"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestTemplateUpdatePreservesPrivateArchiveBinding(t *testing.T) {
	existing := `[{"name":"api","collector":"docker_image","reference":"old","component_name":"service","registry_id":"registry","image_name":"api"}]`
	replacement := `[{"name":"api","collector":"docker_image","reference":"new"}]`
	result, err := mergeTemplateStageArtifacts(model.PipelineStage{Artifacts: &replacement}, &existing)
	if err != nil {
		t.Fatal(err)
	}
	var outputs []model.ArtifactConfig
	if err := json.Unmarshal([]byte(*result), &outputs); err != nil {
		t.Fatal(err)
	}
	output := outputs[0]
	if output.Reference != "new" || output.ComponentName == nil || *output.ComponentName != "service" || output.RegistryId == nil || *output.RegistryId != "registry" || output.ImageName == nil || *output.ImageName != "api" {
		t.Fatalf("lost project binding: %+v", output)
	}
}

type pipelineRegistryFacts struct {
	repository.ArtifactRegistryReader
	requested []string
}

func (facts *pipelineRegistryFacts) ArtifactRegistriesByPipeline(_ context.Context, pipelineId string) (map[string]model.ArtifactRegistry, error) {
	facts.requested = append(facts.requested, pipelineId)
	return map[string]model.ArtifactRegistry{
		"team": {Name: "Team registry", Host: "a.example.test", Namespace: "team"},
		"root": {Name: "Root registry", Host: "b.example.test"},
	}, nil
}

func TestStageDetailsResolveBoundRegistriesTogether(t *testing.T) {
	facts := &pipelineRegistryFacts{}
	team, root := "team", "root"
	nodes := []pipelinedto.PipelineStageNodeDetail{
		{Artifacts: []pipelinedto.StageArtifactDetail{{ArtifactConfig: model.ArtifactConfig{RegistryId: &team}}, {}}},
		{Artifacts: []pipelinedto.StageArtifactDetail{{ArtifactConfig: model.ArtifactConfig{RegistryId: &root}}}},
	}
	if err := (Service{registries: facts}).populateArchiveRegistries(t.Context(), "pipeline", nodes); err != nil {
		t.Fatal(err)
	}
	first, unbound, second := nodes[0].Artifacts[0], nodes[0].Artifacts[1], nodes[1].Artifacts[0]
	if len(facts.requested) != 1 || facts.requested[0] != "pipeline" || unbound.RegistryName != nil || unbound.RegistryHost != nil || unbound.RegistryNamespace != nil {
		t.Fatalf("lookups=%v unbound=%+v", facts.requested, unbound)
	}
	if first.RegistryName == nil || *first.RegistryName != "Team registry" || first.RegistryHost == nil || *first.RegistryHost != "a.example.test" || first.RegistryNamespace == nil || *first.RegistryNamespace != "team" ||
		second.RegistryName == nil || *second.RegistryName != "Root registry" || second.RegistryHost == nil || *second.RegistryHost != "b.example.test" || second.RegistryNamespace == nil || *second.RegistryNamespace != "" {
		t.Fatalf("bound outputs: %+v %+v", first, second)
	}
}
