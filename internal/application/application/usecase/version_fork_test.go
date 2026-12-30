package applicationsvc

import (
	"context"
	"testing"
	"time"

	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestForkVersionForBuildUsesForkTimeForVersionAndComponents(t *testing.T) {
	sourceTime := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	store := &buildVersionForkStoreStub{
		source: model.Version{
			Id: "version-source", ApplicationId: "application-1", Label: "release-1",
			CreatedAt: sourceTime, UpdatedAt: sourceTime.Add(time.Hour),
		},
		components: []model.VersionComponent{
			{
				Id: "component-api", VersionId: "version-source", Name: "api", Image: "example/api:1",
				CreatedAt: sourceTime, UpdatedAt: sourceTime.Add(time.Hour),
			},
			{
				Id: "component-worker", VersionId: "version-source", Name: "worker", Image: "example/worker:1",
				CreatedAt: sourceTime.Add(2 * time.Hour), UpdatedAt: sourceTime.Add(3 * time.Hour),
			},
		},
	}
	regId := "reg-1"
	before := time.Now().UTC()
	version, err := forkVersionForBuild(context.Background(), store, applicationport.BuildVersionForkInput{
		ProjectId: "project-1", SourceVersionId: "version-source", Label: "build-1",
		Components: []applicationport.BuildVersionComponentUpdate{
			{
				ComponentName: "api", Image: "example/api:build", ArtifactRegistryId: &regId, ArtifactId: "artifact-1", ArtifactName: "image",
				LocalImageSha256: "sha256:abc", SourceCommitSha: "0123456789012345678901234567890123456789",
			},
			{
				ComponentName: "worker", Image: "local-worker:dev", ArtifactId: "artifact-local", ArtifactName: "worker-image",
				LocalImageSha256: "sha256:def", SourceCommitSha: "0123456789012345678901234567890123456789",
			},
		},
	})
	after := time.Now().UTC()
	if err != nil {
		t.Fatal(err)
	}
	if version.CreatedAt.Before(before) || version.CreatedAt.After(after) {
		t.Fatalf("version created at %v, want fork time between %v and %v", version.CreatedAt, before, after)
	}
	if !version.UpdatedAt.Equal(version.CreatedAt) {
		t.Fatalf("version updated at %v, want creation time %v", version.UpdatedAt, version.CreatedAt)
	}
	if store.createdVersion.CreatedAt.Before(before) || store.createdVersion.CreatedAt.After(after) {
		t.Fatalf("stored version created at %v, want fork time between %v and %v", store.createdVersion.CreatedAt, before, after)
	}
	if !store.createdVersion.UpdatedAt.Equal(store.createdVersion.CreatedAt) {
		t.Fatalf("stored version updated at %v, want creation time %v", store.createdVersion.UpdatedAt, store.createdVersion.CreatedAt)
	}
	if len(store.createdComponents) != 2 {
		t.Fatalf("created components = %d, want 2", len(store.createdComponents))
	}
	for _, component := range store.createdComponents {
		if component.CreatedAt.Before(before) || component.CreatedAt.After(after) {
			t.Fatalf("component %s created at %v, want fork time between %v and %v", component.Name, component.CreatedAt, before, after)
		}
		if !component.UpdatedAt.Equal(component.CreatedAt) {
			t.Fatalf("component %s updated at %v, want creation time %v", component.Name, component.UpdatedAt, component.CreatedAt)
		}
		if component.CreatedAt.Equal(sourceTime) || component.UpdatedAt.Equal(sourceTime) {
			t.Fatalf("component %s retained source timestamps", component.Name)
		}
	}
	if store.components[0].CreatedAt != sourceTime || store.components[1].CreatedAt != sourceTime.Add(2*time.Hour) {
		t.Fatal("source component timestamps were mutated")
	}
	if store.createdComponents[0].ArtifactRegistryId == nil || *store.createdComponents[0].ArtifactRegistryId != "reg-1" ||
		store.createdComponents[0].ArtifactId == nil || *store.createdComponents[0].ArtifactId != "artifact-1" ||
		store.createdComponents[0].Artifact == nil || store.createdComponents[0].Artifact.ArtifactId != "artifact-1" {
		t.Fatalf("registry-backed component artifact = %+v", store.createdComponents[0])
	}
	if store.createdComponents[1].ArtifactRegistryId != nil ||
		store.createdComponents[1].ArtifactId == nil || *store.createdComponents[1].ArtifactId != "artifact-local" ||
		store.createdComponents[1].Artifact == nil || store.createdComponents[1].Artifact.ArtifactId != "artifact-local" ||
		store.createdComponents[1].Artifact.ArtifactName != "worker-image" ||
		store.createdComponents[1].Artifact.ImageRef != "local-worker:dev" || store.createdComponents[1].Artifact.LocalImageSha256 != "sha256:def" {
		t.Fatalf("local-image component artifact = %+v", store.createdComponents[1])
	}
}

func TestForkVersionForBuildRejectsEmptyArtifactId(t *testing.T) {
	store := &buildVersionForkStoreStub{
		source: model.Version{Id: "version-source", ApplicationId: "application-1", Label: "release-1"},
		components: []model.VersionComponent{
			{Id: "component-api", VersionId: "version-source", Name: "api", Image: "example/api:1"},
		},
	}
	_, err := forkVersionForBuild(context.Background(), store, applicationport.BuildVersionForkInput{
		ProjectId: "project-1", SourceVersionId: "version-source", Label: "build-1",
		Components: []applicationport.BuildVersionComponentUpdate{
			{ComponentName: "api", Image: "example/api:build", ArtifactId: "   ", ArtifactName: "image"},
		},
	})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("empty artifact_id err = %v, want KindValidation", err)
	}
}

type buildVersionForkStoreStub struct {
	source            model.Version
	components        []model.VersionComponent
	createdVersion    model.Version
	createdComponents []model.VersionComponent
}

func (s *buildVersionForkStoreStub) Version(context.Context, string, string) (model.Version, error) {
	return s.source, nil
}

func (s *buildVersionForkStoreStub) VersionComponentsByVersion(context.Context, string, string) ([]model.VersionComponent, error) {
	return append([]model.VersionComponent(nil), s.components...), nil
}

func (s *buildVersionForkStoreStub) CreateVersionWithVersionComponents(_ context.Context, _ string, version model.Version, components []model.VersionComponent) error {
	s.createdVersion = version
	s.createdComponents = append([]model.VersionComponent(nil), components...)
	return nil
}
