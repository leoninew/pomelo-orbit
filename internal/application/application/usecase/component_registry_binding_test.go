package applicationsvc

import (
	"context"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubArtifactRegistryReader struct {
	byId map[string]model.ArtifactRegistry
}

func (s stubArtifactRegistryReader) ArtifactRegistry(_ context.Context, id string) (model.ArtifactRegistry, error) {
	item, ok := s.byId[id]
	if !ok {
		return model.ArtifactRegistry{}, repository.ErrNotFound
	}
	return item, nil
}

type stubRegistryArtifactReader struct {
	projectArtifacts map[string]model.RegistryArtifact
	sharedArtifacts  map[string]model.RegistryArtifact
}

func (s stubRegistryArtifactReader) RegistryArtifact(_ context.Context, projectId, artifactId string) (model.RegistryArtifact, error) {
	item, ok := s.projectArtifacts[projectId+":"+artifactId]
	if !ok {
		return model.RegistryArtifact{}, repository.ErrNotFound
	}
	return item, nil
}

func (s stubRegistryArtifactReader) SharedRegistryArtifact(_ context.Context, userId, artifactId string) (model.RegistryArtifact, error) {
	item, ok := s.sharedArtifacts[userId+":"+artifactId]
	if !ok {
		return model.RegistryArtifact{}, repository.ErrNotFound
	}
	return item, nil
}

func TestResolveComponentImageBinding(t *testing.T) {
	ctx := context.Background()
	regId := "reg-1"
	otherRegId := "reg-2"
	commit := "deadbeef"
	svc := Service{
		artifactRegistries: stubArtifactRegistryReader{
			byId: map[string]model.ArtifactRegistry{
				"reg-1": {Id: "reg-1", Name: "Harbor", Host: "harbor.example.test", Namespace: "team"},
				"reg-2": {Id: "reg-2", Name: "GHCR", Host: "ghcr.io", Namespace: "org"},
			},
		},
		registryArtifacts: stubRegistryArtifactReader{
			projectArtifacts: map[string]model.RegistryArtifact{
				"proj-1:art-local": {
					Id: "art-local", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeLocal,
					Name: "local-api", ImageRef: "local-api:dev", LocalImageSha256: "sha256:local",
				},
			},
			sharedArtifacts: map[string]model.RegistryArtifact{
				"user-1:art-shared": {
					Id: "art-shared", ProjectId: "proj-2", StorageType: model.ArtifactStorageTypeRegistry,
					ArtifactRegistryId: &regId, Name: "api-image", ImageRef: "harbor.example.test/team/api:v1",
					LocalImageSha256: "sha256:reg", SourceCommitSha: &commit,
				},
			},
		},
	}

	// 1. Bind shared registry artifact by artifact_id fills image, registry_id, and artifact snapshot.
	artShared := "art-shared"
	img, rId, aId, art, err := svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "", nil, &artShared)
	if err != nil {
		t.Fatalf("bind shared artifact: %v", err)
	}
	if img != "harbor.example.test/team/api:v1" || rId == nil || *rId != "reg-1" || aId == nil || *aId != "art-shared" || art == nil || art.SourceCommitSha != "deadbeef" {
		t.Fatalf("unexpected bound result: img=%q rId=%v aId=%v art=%+v", img, rId, aId, art)
	}

	// 2. Mismatched artifact_registry_id with artifact_id fails validation.
	if _, _, _, _, err := svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "", &otherRegId, &artShared); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for mismatched registry, got %v", err)
	}

	// 3. Managed registry mode validates image prefix.
	if _, _, _, _, err := svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "ghcr.io/org/api:v1", &regId, nil); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for prefix mismatch, got %v", err)
	}
	img, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "harbor.example.test/team/api:v2", &regId, nil)
	if err != nil || img != "harbor.example.test/team/api:v2" || rId == nil || *rId != "reg-1" || aId != nil || art != nil {
		t.Fatalf("managed registry binding: img=%q rId=%v aId=%v art=%+v err=%v", img, rId, aId, art, err)
	}

	// 4. UpdateBasic keeping same image & registry preserves artifact lineage.
	current := &model.VersionComponent{
		Image: "harbor.example.test/team/api:v1", ArtifactRegistryId: &regId, ArtifactId: &artShared,
		Artifact: &model.VersionComponentArtifact{ArtifactId: "art-shared", ImageRef: "harbor.example.test/team/api:v1"},
	}
	_, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", current, "harbor.example.test/team/api:v1", nil, nil)
	if err != nil || rId == nil || *rId != "reg-1" || aId == nil || *aId != "art-shared" || art == nil {
		t.Fatalf("unchanged update should preserve lineage: rId=%v aId=%v art=%+v err=%v", rId, aId, art, err)
	}

	// 5. UpdateBasic changing image clears stale artifact lineage.
	_, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", current, "harbor.example.test/team/api:v2", nil, nil)
	if err != nil || rId == nil || *rId != "reg-1" || aId != nil || art != nil {
		t.Fatalf("image change should clear lineage: rId=%v aId=%v art=%+v err=%v", rId, aId, art, err)
	}

	// 6. UpdateBasic changing registry clears stale artifact lineage.
	_, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", current, "ghcr.io/org/api:v1", &otherRegId, nil)
	if err != nil || rId == nil || *rId != "reg-2" || aId != nil || art != nil {
		t.Fatalf("registry change should clear lineage: rId=%v aId=%v art=%+v err=%v", rId, aId, art, err)
	}

	// 7. UpdateBasic clearing registry with empty string sets registry to nil and clears lineage.
	empty := ""
	_, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", current, "nginx:latest", &empty, nil)
	if err != nil || rId != nil || aId != nil || art != nil {
		t.Fatalf("clear registry should set nil and clear lineage: rId=%v aId=%v art=%+v err=%v", rId, aId, art, err)
	}

	// 8. Local artifact from same project is accessible; from other project is rejected.
	artLocal := "art-local"
	img, rId, aId, _, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "", nil, &artLocal)
	if err != nil || img != "local-api:dev" || rId != nil || aId == nil || *aId != "art-local" {
		t.Fatalf("same-project local artifact binding: img=%q rId=%v aId=%v err=%v", img, rId, aId, err)
	}
	if _, _, _, _, err := svc.resolveComponentImageBinding(ctx, "user-1", "proj-2", nil, "", nil, &artLocal); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("cross-project local artifact must be rejected, got %v", err)
	}

	// 9. Historical artifact whose registry was deleted clears artifact_registry_id when not explicitly requested,
	// and fails validation when the deleted registry ID is explicitly requested.
	deletedRegId := "reg-deleted"
	artDeletedReg := "art-deleted-reg"
	svc.registryArtifacts = stubRegistryArtifactReader{
		projectArtifacts: map[string]model.RegistryArtifact{
			"proj-1:art-deleted-reg": {
				Id: "art-deleted-reg", ProjectId: "proj-1", StorageType: model.ArtifactStorageTypeRegistry,
				ArtifactRegistryId: &deletedRegId, Name: "legacy-api", ImageRef: "old.example.test/team/api:v1",
				LocalImageSha256: "sha256:old",
			},
		},
	}
	img, rId, aId, art, err = svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "", nil, &artDeletedReg)
	if err != nil || img != "old.example.test/team/api:v1" || rId != nil || aId == nil || *aId != "art-deleted-reg" || art == nil {
		t.Fatalf("historical artifact with deleted registry should drop registry id and keep lineage: img=%q rId=%v aId=%v art=%+v err=%v", img, rId, aId, art, err)
	}
	if _, _, _, _, err := svc.resolveComponentImageBinding(ctx, "user-1", "proj-1", nil, "", &deletedRegId, &artDeletedReg); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("explicit deleted registry on historical artifact must return validation error, got %v", err)
	}
}

func TestVersionWriteErrorMapsMissingReferenceToValidation(t *testing.T) {
	err := versionWriteError("Failed to create version", "v1", repository.ErrMissingReference)
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for ErrMissingReference, got %v", err)
	}
}

type stubCreateComponentAppStore struct {
	repository.ApplicationStore
	version model.Version
	err     error
}

func (s stubCreateComponentAppStore) Version(context.Context, string, string) (model.Version, error) {
	return s.version, nil
}

func (s stubCreateComponentAppStore) VersionComponentsByVersion(context.Context, string, string) ([]model.VersionComponent, error) {
	return nil, nil
}

func (s stubCreateComponentAppStore) CreateVersionComponent(context.Context, string, model.VersionComponent) error {
	return s.err
}

type stubApplicationProjectReader struct{ repository.ProjectReader }

func (stubApplicationProjectReader) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "proj-1"}, nil
}

func (stubApplicationProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func TestCreateVersionComponentMapsMissingReferenceToValidation(t *testing.T) {
	svc := Service{
		project: stubApplicationProjectReader{},
		application: stubCreateComponentAppStore{
			version: model.Version{Id: "ver-1", ApplicationId: "app-1", Status: status.VersionStatusUnpublished},
			err:     repository.ErrMissingReference,
		},
	}
	_, err := svc.CreateVersionComponent(context.Background(), "user-1", "proj-1", "ver-1", applicationdto.VersionComponentInput{
		Name: "api", Image: "nginx:latest", PullPolicy: "missing",
	})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for ErrMissingReference, got %v", err)
	}
}

func TestPlanDefinitionVersionsKeepsRegistryIdAndClearsArtifact(t *testing.T) {
	regId := "reg-1"
	artId := "art-1"
	plan, err := planDefinitionVersions("app-new", []applicationdto.VersionDefinition{
		{
			Version: model.Version{Id: "ver-src", Label: "v1", Status: status.VersionStatusUnpublished},
			Components: []model.VersionComponent{
				{
					Name: "api", Image: "harbor.example.test/team/api:v1", PullPolicy: "missing",
					ArtifactRegistryId: &regId,
					ArtifactId:         &artId,
					Artifact:           &model.VersionComponentArtifact{ArtifactId: artId, ImageRef: "harbor.example.test/team/api:v1"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("planDefinitionVersions: %v", err)
	}
	component := plan.ordered[0].Components[0]
	if component.ArtifactRegistryId == nil || *component.ArtifactRegistryId != regId {
		t.Fatalf("expected ArtifactRegistryId preserved, got %v", component.ArtifactRegistryId)
	}
	if component.ArtifactId != nil || component.Artifact != nil {
		t.Fatalf("expected ArtifactId and Artifact cleared, got id=%v art=%+v", component.ArtifactId, component.Artifact)
	}
}
