package pipelinerunhandler

import (
	"encoding/json"
	"net/url"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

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

func TestArtifactListInputFromQuery(t *testing.T) {
	query := url.Values{
		"project_id":           {"proj-1"},
		"storage_type":         {"local"},
		"artifact_registry_id": {"reg-1"},
		"repository_id":        {"repo-1"},
		"pipeline_id":          {"pipe-1"},
		"image_name":           {"api"},
		"search":               {"dev"},
		"page":                 {"3"},
		"per_page":             {"50"},
	}
	got := artifactListInputFromQuery(query)
	want := pipelinerundto.ArtifactListInput{
		ProjectId:          "proj-1",
		StorageType:        "local",
		ArtifactRegistryId: "reg-1",
		RepositoryId:       "repo-1",
		PipelineId:         "pipe-1",
		ImageName:          "api",
		Search:             "dev",
		Page:               3,
		PerPage:            50,
	}
	if got != want {
		t.Fatalf("artifactListInputFromQuery = %+v, want %+v", got, want)
	}
}

func TestArtifactAndRunOutputResponses(t *testing.T) {
	registryId, digest, commit := "reg-1", "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	artifactResp := artifactResponse(model.RegistryArtifact{
		Id: "art-1", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: &registryId, ArtifactRegistryName: "Builds",
		RegistryHost: "registry.example.test:5000", RegistryNamespace: "team", ImageName: "api", Tag: "run-1",
		ImageRef: "registry.example.test:5000/team/api:run-1", RemoteDigest: &digest, LocalImageSha256: "sha256:local",
		Name: "api-image", PipelineRunId: "run-1", PipelineRunExists: false, PipelineStageId: "stage-1", StageName: "Build",
		SourceCommitSha: &commit,
	})
	if artifactResp.Id != "art-1" || artifactResp.ProjectId != "proj-1" || artifactResp.StorageType != model.ArtifactStorageTypeRegistry ||
		artifactResp.GetArtifactRegistryId() != registryId ||
		artifactResp.ArtifactRegistryName != "Builds" || artifactResp.RegistryHost != "registry.example.test:5000" ||
		artifactResp.RegistryNamespace != "team" || artifactResp.ImageName != "api" || artifactResp.Tag != "run-1" ||
		artifactResp.GetRemoteDigest() != digest || artifactResp.PipelineRunExists {
		t.Fatalf("artifact response = %+v", &artifactResp)
	}
	localResp := artifactResponse(model.RegistryArtifact{
		Id: "art-local", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal,
		ImageName: "local-worker", Tag: "dev", ImageRef: "local-worker:dev", LocalImageSha256: "sha256:local2",
		Name: "worker-image", PipelineRunId: "run-1", PipelineRunExists: true, PipelineStageId: "stage-1", StageName: "Build",
		SourceCommitSha: &commit,
	})
	encoded, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(&localResp)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["storage_type"] != model.ArtifactStorageTypeLocal || localResp.ArtifactRegistryId != nil || localResp.RemoteDigest != nil {
		t.Fatalf("local artifact payload = %s", encoded)
	}
	value, format := commit, "git_object_id"
	outputResp := pipelineRunOutputResponse(model.PipelineRunOutput{
		Id: "out-1", PipelineRunId: "run-1", PipelineStageId: "stage-1", StageName: "Build",
		Collector: "command", Name: "commit", Value: &value, ValueFormat: &format,
	})
	if outputResp.Id != "out-1" || outputResp.Collector != "command" || outputResp.GetValue() != commit || outputResp.GetValueFormat() != format {
		t.Fatalf("output response = %+v", &outputResp)
	}
	for _, removedField := range []string{"image_ref", "local_image_sha256", "source_commit_sha"} {
		if outputResp.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name(removedField)) != nil {
			t.Fatalf("PipelineRunOutputResp still exposes removed field %q", removedField)
		}
	}
}
