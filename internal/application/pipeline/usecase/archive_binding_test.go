package pipelinesvc

import (
	"encoding/json"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/model"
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
