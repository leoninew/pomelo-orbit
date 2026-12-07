package pipelinerunhandler

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/pipeline_run"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestPipelineRunResponseShowsTargetWithoutCredentials(t *testing.T) {
	environmentId := "environment-1"
	targetType := model.EnvironmentTargetTypeSSH
	credentialId := "credential-1"
	response := pipelineRunResponse(pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{
		Id: "run-1", EnvironmentId: &environmentId, EnvironmentTargetType: &targetType, SSHCredentialId: &credentialId,
	}})
	if response.EnvironmentId == nil || *response.EnvironmentId != environmentId ||
		response.EnvironmentTargetType == nil || *response.EnvironmentTargetType != targetType {
		t.Fatalf("pipeline run target response = %+v", response)
	}
	if response.GetEnvironmentTargetType() != model.EnvironmentTargetTypeSSH {
		t.Fatalf("target type = %q", response.GetEnvironmentTargetType())
	}
	legacy := pipelineRunResponse(pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: "legacy"}})
	if legacy.EnvironmentId != nil || legacy.EnvironmentTargetType != nil {
		t.Fatalf("historical run unexpectedly gained target = %+v", legacy)
	}
}

func TestPipelineRunResponseArchiveTargets(t *testing.T) {
	target := model.RunArchiveTarget{StageId: "build", ArtifactName: "app", RegistryId: "registry", RegistryName: "Builds", Host: "registry.example.test", Namespace: "team", ImageName: "api", Tag: "run-1", CredentialId: "private"}
	response := pipelineRunResponse(pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{ArchiveTargets: []model.RunArchiveTarget{target}}})
	want := &pipelinerunv1.RunArchiveTargetResp{StageId: "build", ArtifactName: "app", RegistryId: "registry", RegistryName: "Builds", Host: "registry.example.test", Namespace: "team", ImageName: "api", Tag: "run-1"}
	if len(response.ArchiveTargets) != 1 || !proto.Equal(response.ArchiveTargets[0], want) || want.ProtoReflect().Descriptor().Fields().ByName("credential_id") != nil {
		t.Fatalf("public archive targets: %v", response.ArchiveTargets)
	}
}
