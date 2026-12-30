package artifactregistrysvc

import (
	"context"
	"errors"
	"testing"

	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestRegistryLifecycleUsesSharedResources(t *testing.T) {
	ctx := context.Background()
	pushCred := "push-credential"
	pullCred := "pull-credential"
	store := &registryStoreStub{
		credentialExists: true,
		credentialNames: map[string]string{
			"push-credential": "Push Credential",
			"pull-credential": "Pull Credential",
			"new-credential":  "New Credential",
		},
	}
	service := New(projectMembershipStub{}, store)
	created, err := service.Create(ctx, "first-member", "first-project", artifactregistrydto.CreateInput{
		Name: " Private images ", Host: "Registry.Example.Test:5000", Namespace: "team/images", PushCredentialId: &pushCred, PullCredentialId: &pullCred,
	})
	if err != nil || created.Id == "" || created.Name != "Private images" || created.Host != "registry.example.test:5000" || created.Namespace != "team/images" {
		t.Fatalf("create registry: %+v, %v", created, err)
	}
	if created.PushCredentialId == nil || *created.PushCredentialId != pushCred || created.PullCredentialId == nil || *created.PullCredentialId != pullCred {
		t.Fatalf("create registry credentials: %+v", created)
	}
	if other, err := service.Get(ctx, "second-member", "second-project", created.Id); err != nil || other != created {
		t.Fatalf("get shared registry: %+v, %v", other, err)
	}

	// Update without changing credentials skips redundant credential check and post-write reload.
	empty := ""
	beforeCredChecks := store.credCheckCalls
	beforeLoadCalls := store.loadCalls
	updated, err := service.Update(ctx, "second-member", "second-project", created.Id, artifactregistrydto.UpdateInput{Namespace: &empty})
	if err != nil || updated.Namespace != "" || updated.PushCredentialName != "Push Credential" || updated.PullCredentialName != "Pull Credential" {
		t.Fatalf("clear namespace without changing other fields: %+v, %v", updated, err)
	}
	if store.credCheckCalls != beforeCredChecks {
		t.Fatalf("Update with nil credentials should skip credential check, calls=%d", store.credCheckCalls-beforeCredChecks)
	}
	if store.loadCalls-beforeLoadCalls != 1 {
		t.Fatalf("Update without credential change should only load once (initial Get), got %d loads", store.loadCalls-beforeLoadCalls)
	}

	// Update with same PushCredentialId (even with surrounding spaces) also skips check and post-write reload.
	sameCred := "  push-credential  "
	beforeCredChecks = store.credCheckCalls
	beforeLoadCalls = store.loadCalls
	if _, err := service.Update(ctx, "second-member", "second-project", created.Id, artifactregistrydto.UpdateInput{PushCredentialId: &sameCred}); err != nil {
		t.Fatalf("update with unchanged credential: %v", err)
	}
	if store.credCheckCalls != beforeCredChecks || store.loadCalls-beforeLoadCalls != 1 {
		t.Fatalf("unchanged PushCredentialId triggered redundant calls: credChecks=%d loads=%d", store.credCheckCalls-beforeCredChecks, store.loadCalls-beforeLoadCalls)
	}

	// Update with a new PushCredentialId checks credential existence and reloads PushCredentialName.
	newCred := "new-credential"
	beforeCredChecks = store.credCheckCalls
	beforeLoadCalls = store.loadCalls
	rebound, err := service.Update(ctx, "second-member", "second-project", created.Id, artifactregistrydto.UpdateInput{PushCredentialId: &newCred})
	if err != nil || rebound.PushCredentialId == nil || *rebound.PushCredentialId != newCred || rebound.PushCredentialName != "New Credential" {
		t.Fatalf("update with new push credential: %+v, err=%v", rebound, err)
	}
	if store.credCheckCalls-beforeCredChecks != 1 || store.loadCalls-beforeLoadCalls != 2 {
		t.Fatalf("changed PushCredentialId expected 1 cred check and 2 loads, got %d and %d", store.credCheckCalls-beforeCredChecks, store.loadCalls-beforeLoadCalls)
	}

	// Clearing PullCredentialId with empty string clears pointer and name without cred check or reload.
	beforeCredChecks = store.credCheckCalls
	beforeLoadCalls = store.loadCalls
	cleared, err := service.Update(ctx, "second-member", "second-project", created.Id, artifactregistrydto.UpdateInput{PullCredentialId: &empty})
	if err != nil || cleared.PullCredentialId != nil || cleared.PullCredentialName != "" {
		t.Fatalf("clear pull credential: %+v, err=%v", cleared, err)
	}
	if store.credCheckCalls != beforeCredChecks || store.loadCalls-beforeLoadCalls != 1 {
		t.Fatalf("clear pull credential triggered unexpected calls: credChecks=%d loads=%d", store.credCheckCalls-beforeCredChecks, store.loadCalls-beforeLoadCalls)
	}

	// Public registry (no push or pull credential) can be created cleanly.
	publicReg, err := service.Create(ctx, "first-member", "first-project", artifactregistrydto.CreateInput{
		Name: "Docker Hub", Host: "docker.io", Namespace: "",
	})
	if err != nil || publicReg.PushCredentialId != nil || publicReg.PullCredentialId != nil {
		t.Fatalf("create public registry: %+v, %v", publicReg, err)
	}

	if err := service.Delete(ctx, "second-member", "second-project", created.Id); err != nil || store.deletedId != created.Id {
		t.Fatalf("delete registry: id=%q, %v", store.deletedId, err)
	}
}

func TestRegistryListMembershipAndInputValidation(t *testing.T) {
	ctx := context.Background()
	store := &registryStoreStub{
		credentialExists: true,
		page: repository.Page[model.ArtifactRegistry]{
			Items:   []model.ArtifactRegistry{{Id: "reg-1", Name: "Harbor", Host: "harbor.example.test"}},
			Total:   1,
			Page:    1,
			PerPage: 20,
		},
	}
	svc := New(projectMembershipStub{}, store)

	page, err := svc.List(ctx, "first-member", " first-project ", 1, 20, "harbor")
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("List = %+v, err=%v", page, err)
	}
	if _, err := svc.List(ctx, "first-member", "   ", 1, 20, ""); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank project_id err = %v, want validation", err)
	}
	if _, err := svc.Get(ctx, "first-member", "first-project", "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank id Get err = %v, want validation", err)
	}
	if err := svc.Delete(ctx, "first-member", "first-project", "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank id Delete err = %v, want validation", err)
	}
	if _, err := svc.List(ctx, "first-member", "missing-project", 1, 20, ""); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("missing project err = %v, want not found", err)
	}
	if _, err := svc.List(ctx, "stranger", "first-project", 1, 20, ""); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member err = %v, want forbidden", err)
	}
}

func TestRegistryHostPortAndNamespaceValidation(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST", "LocalHost:5000", "registry:5000", "registry.example.test", "Registry.Example.Test:8443", "127.0.0.1", "127.0.0.1:5000", "[::1]:5000"} {
		if !validHost(host) {
			t.Errorf("expected %q to be accepted as an explicit registry host", host)
		}
	}
	for _, host := range []string{
		"",
		"registry",
		"999.999.999.999",
		"127.0.0.999:5000",
		"1.2.3",
		"12345:5000",
		"registry:0",
		"registry:05000",
		"registry:00080",
		"registry:65536",
		"https://registry.example.test",
		"registry.example.test/team",
		"[::1]:05000",
	} {
		if validHost(host) {
			t.Errorf("expected %q to be rejected as an invalid registry host", host)
		}
	}

	item := model.ArtifactRegistry{}
	mixedHost := "LOCALHOST:5000"
	if err := applyFields(&item, artifactregistrydto.UpdateInput{Host: &mixedHost}); err != nil {
		t.Fatalf("applyFields(LOCALHOST:5000) err = %v", err)
	}
	if item.Host != "localhost:5000" {
		t.Fatalf("Host not lowercased: got %q, want %q", item.Host, "localhost:5000")
	}

	for _, badNamespace := range []string{"/leading", "trailing/", "UpperCase", "bad//double"} {
		ns := badNamespace
		if err := applyFields(&item, artifactregistrydto.UpdateInput{Namespace: &ns}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("namespace %q err = %v, want validation", badNamespace, err)
		}
	}
}

func TestWriteErrorMapsAllRepositoryErrors(t *testing.T) {
	cases := []struct {
		err  error
		kind apperror.Kind
	}{
		{repository.ErrNotFound, apperror.KindNotFound},
		{repository.ErrDuplicate, apperror.KindConflict},
		{repository.ErrMissingReference, apperror.KindValidation},
		{repository.ErrReferenced, apperror.KindConflict},
		{errors.New("db down"), apperror.KindInternal},
	}
	for _, tc := range cases {
		if got := writeError("op failed", tc.err); !apperror.IsKind(got, tc.kind) {
			t.Fatalf("writeError(%v) = %v, want kind %s", tc.err, got, tc.kind)
		}
	}
}

type projectMembershipStub struct{ repository.ProjectReader }

func (projectMembershipStub) Project(_ context.Context, id string) (model.Project, error) {
	if id == "missing-project" {
		return model.Project{}, repository.ErrNotFound
	}
	return model.Project{Id: id}, nil
}

func (projectMembershipStub) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	return userId == "first-member" && projectId == "first-project" || userId == "second-member" && projectId == "second-project", nil
}

type registryStoreStub struct {
	repository.ArtifactRegistryStore
	page             repository.Page[model.ArtifactRegistry]
	item             model.ArtifactRegistry
	credentialExists bool
	credentialNames  map[string]string
	deletedId        string
	credCheckCalls   int
	loadCalls        int
}

func (s *registryStoreStub) ListArtifactRegistries(context.Context, int, int, string) (repository.Page[model.ArtifactRegistry], error) {
	return s.page, nil
}

func (s *registryStoreStub) ArtifactRegistry(context.Context, string) (model.ArtifactRegistry, error) {
	s.loadCalls++
	item := s.item
	if item.PushCredentialId != nil {
		item.PushCredentialName = s.credentialNames[*item.PushCredentialId]
	}
	if item.PullCredentialId != nil {
		item.PullCredentialName = s.credentialNames[*item.PullCredentialId]
	}
	return item, nil
}

func (s *registryStoreStub) ArtifactRegistryCredentialExists(context.Context, string) (bool, error) {
	s.credCheckCalls++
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
