package credentialsvc

import (
	"context"
	"testing"

	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	ciTestUserId    = "01KKX2YNPF6VJ9N7QYCWG61KVK"
	ciTestProjectId = "01KRRKK0K3T519ZQZES3M4QA9Z"
	ciTestSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
)

func TestCreateCredentialAcceptsSupportedTypeSubtypePairs(t *testing.T) {
	serviceStore := &credentialCreateStore{}
	service := New(credentialProjectFacts{}, serviceStore, ciTestSecretKey)
	pairs := []struct {
		name, credentialType, subtype, data string
	}{
		{"GitHub", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "github-access-token"},
		{"Gitee", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "alice:gitee-access-token"},
		{"Gitea", model.CredentialTypeGit, model.CredentialSubtypeGiteaToken, "alice:gitea-access-token"},
		{"Git SSH", model.CredentialTypeGit, model.CredentialSubtypeGitSSH, "private-key"},
		{"Registry", model.CredentialTypeRegistry, "", "alice:registry-password:with-colons"},
	}
	for _, pair := range pairs {
		t.Run(pair.name, func(t *testing.T) {
			created, err := service.CreateCredential(context.Background(), ciTestUserId, credentialdto.CredentialCreateInput{
				ProjectId: ciTestProjectId, Name: pair.name, Type: pair.credentialType, Subtype: pair.subtype, Data: pair.data,
			})
			if err != nil {
				t.Fatal(err)
			}
			if created.Type != pair.credentialType || created.Subtype != pair.subtype {
				t.Fatalf("created credential type=%q subtype=%q", created.Type, created.Subtype)
			}
			exported, err := service.ExportCredential(context.Background(), ciTestUserId, ciTestProjectId, created.Id)
			if err != nil {
				t.Fatal(err)
			}
			if exported.Version != "2.0" || exported.Type != pair.credentialType || exported.Subtype != pair.subtype || exported.Data != pair.data {
				t.Fatalf("exported credential=%+v", exported)
			}
		})
	}
	if len(serviceStore.saved) != len(pairs) {
		t.Fatalf("saved credentials=%d, want %d", len(serviceStore.saved), len(pairs))
	}
}

func TestRegistryCredentialRotatesAndRoundTrips(t *testing.T) {
	store := &credentialCreateStore{}
	service := New(credentialProjectFacts{}, store, ciTestSecretKey)
	ctx := t.Context()
	input := credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "Registry", Type: model.CredentialTypeRegistry, Data: "user:password:suffix",
	}
	created, err := service.CreateCredential(ctx, ciTestUserId, input)
	if err != nil || created.EncryptedData == "" || created.EncryptedData == input.Data || created.Type != model.CredentialTypeRegistry || created.Subtype != "" {
		t.Fatalf("expected registry credential to be encrypted: %v", err)
	}
	rotated := "user:replacement"
	if _, err := service.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, created.Id, credentialdto.CredentialUpdateInput{Data: &rotated}); err != nil {
		t.Fatal(err)
	}
	exported, err := service.ExportCredential(ctx, ciTestUserId, ciTestProjectId, created.Id)
	if err != nil || exported.Version != "2.0" || exported.Type != model.CredentialTypeRegistry || exported.Subtype != "" || exported.Data != rotated {
		t.Fatalf("expected the updated credential to decrypt: %v", err)
	}
	imported, err := service.ImportCredential(ctx, ciTestUserId, credentialdto.CredentialImportInput{
		ProjectId: ciTestProjectId, Version: exported.Version, Name: "Registry copy",
		Type: exported.Type, Subtype: exported.Subtype, Data: exported.Data,
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := service.CredentialDetailForUser(ctx, ciTestUserId, ciTestProjectId, imported.Id)
	if err != nil || detail.Credential.Name != "Registry copy" || detail.Credential.Type != exported.Type || detail.Credential.Subtype != exported.Subtype || detail.Data != exported.Data {
		t.Fatalf("expected the imported credential to match the export: %v", err)
	}
}

type credentialProjectFacts struct{ repository.ProjectReader }

func (credentialProjectFacts) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}
func (credentialProjectFacts) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type credentialCreateStore struct {
	repository.CredentialStore
	saved []model.Credential
}

func (*credentialCreateStore) CredentialByName(context.Context, string) (model.Credential, error) {
	return model.Credential{}, repository.ErrNotFound
}
func (s *credentialCreateStore) CreateCredential(_ context.Context, credential model.Credential) error {
	s.saved = append(s.saved, credential)
	return nil
}
func (s *credentialCreateStore) Credential(_ context.Context, id string) (model.Credential, error) {
	for _, credential := range s.saved {
		if credential.Id == id {
			return credential, nil
		}
	}
	return model.Credential{}, repository.ErrNotFound
}

func (s *credentialCreateStore) UpdateCredential(_ context.Context, item model.Credential) error {
	for index, credential := range s.saved {
		if credential.Id == item.Id {
			s.saved[index] = item
			return nil
		}
	}
	return repository.ErrNotFound
}
