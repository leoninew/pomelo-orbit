package artifactregistrysvc

import (
	"context"
	"testing"

	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestRegistryLifecycleUsesSharedResources(t *testing.T) {
	ctx := context.Background()
	store := &registryStoreStub{credentialExists: true}
	service := New(projectMembershipStub{}, store)
	created, err := service.Create(ctx, "first-member", "first-project", artifactregistrydto.CreateInput{
		Name: " Private images ", Host: "registry.example.test:5000", Namespace: "team/images", CredentialId: "push-credential",
	})
	if err != nil || created.Id == "" || created.Name != "Private images" || created.Host != "registry.example.test:5000" || created.Namespace != "team/images" {
		t.Fatalf("create registry: %+v, %v", created, err)
	}
	if other, err := service.Get(ctx, "second-member", "second-project", created.Id); err != nil || other != created {
		t.Fatalf("get shared registry: %+v, %v", other, err)
	}
	empty := ""
	updated, err := service.Update(ctx, "second-member", "second-project", created.Id, artifactregistrydto.UpdateInput{Namespace: &empty})
	if err != nil || updated.Namespace != "" || updated.CredentialId != created.CredentialId || updated.Host != created.Host {
		t.Fatalf("clear namespace without changing other fields: %+v, %v", updated, err)
	}
	if err := service.Delete(ctx, "second-member", "second-project", created.Id); err != nil || store.deletedId != created.Id {
		t.Fatalf("delete registry: id=%q, %v", store.deletedId, err)
	}
}

func TestRegistryHostAcceptsExplicitDockerDomains(t *testing.T) {
	for _, host := range []string{"localhost", "registry:5000", "registry.example.test", "127.0.0.1", "[::1]:5000"} {
		if !validHost(host) {
			t.Errorf("expected %q to be accepted as an explicit registry host", host)
		}
	}
}

type projectMembershipStub struct{ repository.ProjectReader }

func (projectMembershipStub) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}

func (projectMembershipStub) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	return userId == "first-member" && projectId == "first-project" || userId == "second-member" && projectId == "second-project", nil
}

type registryStoreStub struct {
	repository.ArtifactRegistryStore
	item             model.ArtifactRegistry
	credentialExists bool
	deletedId        string
}

func (s *registryStoreStub) ArtifactRegistry(context.Context, string) (model.ArtifactRegistry, error) {
	return s.item, nil
}

func (s *registryStoreStub) ArtifactRegistryCredentialExists(context.Context, string) (bool, error) {
	return s.credentialExists, nil
}

func (s *registryStoreStub) CreateArtifactRegistry(_ context.Context, item model.ArtifactRegistry) error {
	s.item = item
	return nil
}

func (s *registryStoreStub) UpdateArtifactRegistry(_ context.Context, item model.ArtifactRegistry) error {
	s.item = item
	return nil
}

func (s *registryStoreStub) DeleteArtifactRegistry(_ context.Context, id string) error {
	s.deletedId = id
	return nil
}
