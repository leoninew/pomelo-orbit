package credentialsvc

import (
	"context"
	"errors"
	"testing"

	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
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
		{"Gitea", model.CredentialTypeGit, model.CredentialSubtypeGiteaToken, "alice:gitea:token-with-colon"},
		{"Git SSH", model.CredentialTypeGit, model.CredentialSubtypeGitSSH, "-----BEGIN KEY-----\nline1\n-----END KEY-----"},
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
	// CreateCredential returns in-memory model without post-write Credential() reload.
	if serviceStore.credentialReads != len(pairs) {
		t.Fatalf("credentialReads=%d, want %d (only ExportCredential calls)", serviceStore.credentialReads, len(pairs))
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

func TestValidateCredentialDataBoundaries(t *testing.T) {
	cases := []struct {
		name           string
		credentialType string
		subtype        string
		data           string
		wantValid      bool
	}{
		{"empty data", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "", false},
		{"whitespace only", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "   \t  ", false},
		{"github valid", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "ghp_123456", true},
		{"github newline", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "ghp_123\n456", false},
		{"github cr", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "ghp_123\r456", false},
		{"github nul", model.CredentialTypeGit, model.CredentialSubtypeGitHubToken, "ghp_123\x00456", false},
		{"gitee valid", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "alice:tok:extra", true},
		{"gitee missing colon", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "onlytoken", false},
		{"gitee empty user", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "   :tok", false},
		{"gitee empty token", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "alice:   ", false},
		{"gitee newline", model.CredentialTypeGit, model.CredentialSubtypeGiteeToken, "alice:tok\n", false},
		{"gitea valid", model.CredentialTypeGit, model.CredentialSubtypeGiteaToken, "bob:token123", true},
		{"gitea missing colon", model.CredentialTypeGit, model.CredentialSubtypeGiteaToken, "token123", false},
		{"gitea nul", model.CredentialTypeGit, model.CredentialSubtypeGiteaToken, "bob:tok\x00", false},
		{"git ssh multiline", model.CredentialTypeGit, model.CredentialSubtypeGitSSH, "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----", true},
		{"git ssh whitespace only", model.CredentialTypeGit, model.CredentialSubtypeGitSSH, " \n\t ", false},
		{"git ssh nul", model.CredentialTypeGit, model.CredentialSubtypeGitSSH, "key\x00part", false},
		{"registry valid", model.CredentialTypeRegistry, "", "user:pass:word", true},
		{"registry missing colon", model.CredentialTypeRegistry, "", "userpass", false},
		{"registry blank user", model.CredentialTypeRegistry, "", "  :pass", false},
		{"registry empty pass", model.CredentialTypeRegistry, "", "user:", false},
		{"registry newline", model.CredentialTypeRegistry, "", "user:pass\n", false},
		{"registry nul", model.CredentialTypeRegistry, "", "user:pass\x00", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCredentialData(tc.credentialType, tc.subtype, tc.data)
			if tc.wantValid && err != nil {
				t.Fatalf("expected valid, got %v", err)
			}
			if !tc.wantValid && !apperror.IsKind(err, apperror.KindValidation) {
				t.Fatalf("expected KindValidation, got %v", err)
			}
		})
	}
}

func TestCredentialMembershipAuthOrderAndValidation(t *testing.T) {
	ctx := t.Context()

	// Non-member fails with 403 BEFORE payload/version validation on Create and Import.
	nonMemberSvc := New(credentialProjectFacts{notMember: true}, &credentialCreateStore{}, ciTestSecretKey)
	if _, err := nonMemberSvc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "", Type: "bad", Data: "",
	}); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member create err = %v, want KindForbidden", err)
	}
	if _, err := nonMemberSvc.ImportCredential(ctx, ciTestUserId, credentialdto.CredentialImportInput{
		ProjectId: ciTestProjectId, Version: "invalid", Name: "", Type: "bad", Data: "",
	}); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member import err = %v, want KindForbidden", err)
	}

	// Missing project returns 404.
	missingProjectSvc := New(credentialProjectFacts{notFound: true}, &credentialCreateStore{}, ciTestSecretKey)
	if _, err := missingProjectSvc.ListCredentials(ctx, ciTestUserId, ciTestProjectId, 1, 10, "", ""); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("missing project err = %v, want KindNotFound", err)
	}

	// Blank project_id and credential_id rejected with KindValidation.
	svc := New(credentialProjectFacts{}, &credentialCreateStore{}, ciTestSecretKey)
	if _, err := svc.ListCredentials(ctx, ciTestUserId, "   ", 1, 10, "", ""); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank project_id list err = %v, want KindValidation", err)
	}
	if _, err := svc.ListCredentials(ctx, ciTestUserId, ciTestProjectId, 1, 10, "", "invalid"); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("invalid type list err = %v, want KindValidation", err)
	}
	if _, err := svc.CredentialForUser(ctx, ciTestUserId, ciTestProjectId, "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank credential_id err = %v, want KindValidation", err)
	}
	if err := svc.DeleteCredential(ctx, ciTestUserId, ciTestProjectId, "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank credential_id delete err = %v, want KindValidation", err)
	}
	if _, err := svc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "Reg", Type: model.CredentialTypeRegistry, Subtype: "extra", Data: "u:p",
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("registry non-empty subtype err = %v, want KindValidation", err)
	}
	if _, err := svc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "Git", Type: model.CredentialTypeGit, Subtype: "unknown", Data: "tok",
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("git unknown subtype err = %v, want KindValidation", err)
	}
}

func TestCredentialUpdatePreservesEncryptedDataAndMapsStoreErrors(t *testing.T) {
	ctx := t.Context()
	store := &credentialCreateStore{}
	svc := New(credentialProjectFacts{}, store, ciTestSecretKey)

	created, err := svc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: " " + ciTestProjectId + " ",
		Name:      "Gitee Primary",
		Type:      model.CredentialTypeGit,
		Subtype:   model.CredentialSubtypeGiteeToken,
		Data:      "alice:secret-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	originalCipher := created.EncryptedData

	// Partial update (name only) preserves encrypted data without post-write Credential() reload.
	readsBefore := store.credentialReads
	renamed := "  Gitee Renamed  "
	updated, err := svc.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, " "+created.Id+" ", credentialdto.CredentialUpdateInput{Name: &renamed})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Gitee Renamed" || updated.EncryptedData != originalCipher || updated.Revision != 2 {
		t.Fatalf("unexpected partial update result: %+v", updated)
	}
	if store.credentialReads != readsBefore+1 {
		t.Fatalf("expected exactly 1 read (load) during UpdateCredential, got %d", store.credentialReads-readsBefore)
	}

	// Updating data on gitee_token enforces subtype format.
	badGitee := "no-colon-token"
	if _, err := svc.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, created.Id, credentialdto.CredentialUpdateInput{Data: &badGitee}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("bad gitee update data err = %v, want KindValidation", err)
	}

	// Concurrent ErrDuplicate on create/update maps to KindConflict.
	store.createErr = repository.ErrDuplicate
	if _, err := svc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "Race", Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGitHubToken, Data: "tok",
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("create ErrDuplicate err = %v, want KindConflict", err)
	}
	store.createErr = nil

	store.updateErr = repository.ErrDuplicate
	if _, err := svc.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, created.Id, credentialdto.CredentialUpdateInput{Name: &renamed}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("update ErrDuplicate err = %v, want KindConflict", err)
	}
	store.updateErr = repository.ErrNotFound
	if _, err := svc.UpdateCredential(ctx, ciTestUserId, ciTestProjectId, created.Id, credentialdto.CredentialUpdateInput{Name: &renamed}); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("update ErrNotFound err = %v, want KindNotFound", err)
	}
	store.updateErr = nil

	// DeleteCredential skips pre-SELECT and maps ErrNotFound / ErrReferenced.
	readsBeforeDelete := store.credentialReads
	store.deleteErr = repository.ErrReferenced
	if err := svc.DeleteCredential(ctx, ciTestUserId, ciTestProjectId, created.Id); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("delete ErrReferenced err = %v, want KindConflict", err)
	}
	store.deleteErr = repository.ErrNotFound
	if err := svc.DeleteCredential(ctx, ciTestUserId, ciTestProjectId, created.Id); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("delete ErrNotFound err = %v, want KindNotFound", err)
	}
	store.deleteErr = nil
	if err := svc.DeleteCredential(ctx, ciTestUserId, ciTestProjectId, " "+created.Id+" "); err != nil {
		t.Fatalf("delete existing err = %v", err)
	}
	if store.credentialReads != readsBeforeDelete {
		t.Fatalf("DeleteCredential should not pre-read credential: reads delta = %d", store.credentialReads-readsBeforeDelete)
	}
}

func TestCredentialCryptoFailures(t *testing.T) {
	ctx := t.Context()
	store := &credentialCreateStore{}

	badEncryptSvc := New(credentialProjectFacts{}, store, "not-valid-base64")
	if _, err := badEncryptSvc.CreateCredential(ctx, ciTestUserId, credentialdto.CredentialCreateInput{
		ProjectId: ciTestProjectId, Name: "EncFail", Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGitHubToken, Data: "tok",
	}); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("bad encrypt key err = %v, want KindInternal", err)
	}

	store.saved = append(store.saved, model.Credential{
		Id:            "corrupt-1",
		Name:          "Corrupt",
		Type:          model.CredentialTypeGit,
		Subtype:       model.CredentialSubtypeGitHubToken,
		EncryptedData: "not-a-ciphertext",
	})
	svc := New(credentialProjectFacts{}, store, ciTestSecretKey)
	if _, err := svc.CredentialDetailForUser(ctx, ciTestUserId, ciTestProjectId, "corrupt-1"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("decrypt detail err = %v, want KindInternal", err)
	}
	if _, err := svc.ExportCredential(ctx, ciTestUserId, ciTestProjectId, "corrupt-1"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("decrypt export err = %v, want KindInternal", err)
	}
}

type credentialProjectFacts struct {
	repository.ProjectReader
	notFound  bool
	notMember bool
	memberErr error
}

func (f credentialProjectFacts) Project(_ context.Context, id string) (model.Project, error) {
	if f.notFound {
		return model.Project{}, repository.ErrNotFound
	}
	return model.Project{Id: id}, nil
}

func (f credentialProjectFacts) IsProjectMember(context.Context, string, string) (bool, error) {
	if f.memberErr != nil {
		return false, f.memberErr
	}
	return !f.notMember, nil
}

type credentialCreateStore struct {
	repository.CredentialStore
	saved           []model.Credential
	credentialReads int
	createErr       error
	updateErr       error
	deleteErr       error
}

func (s *credentialCreateStore) CredentialByName(_ context.Context, name string) (model.Credential, error) {
	for _, credential := range s.saved {
		if credential.Name == name {
			return credential, nil
		}
	}
	return model.Credential{}, repository.ErrNotFound
}

func (s *credentialCreateStore) CreateCredential(_ context.Context, credential model.Credential) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.saved = append(s.saved, credential)
	return nil
}

func (s *credentialCreateStore) Credential(_ context.Context, id string) (model.Credential, error) {
	s.credentialReads++
	for _, credential := range s.saved {
		if credential.Id == id {
			return credential, nil
		}
	}
	return model.Credential{}, repository.ErrNotFound
}

func (s *credentialCreateStore) UpdateCredential(_ context.Context, item model.Credential) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	for index, credential := range s.saved {
		if credential.Id == item.Id {
			s.saved[index] = item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (s *credentialCreateStore) DeleteCredential(_ context.Context, id string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	for index, credential := range s.saved {
		if credential.Id == id {
			s.saved = append(s.saved[:index], s.saved[index+1:]...)
			return nil
		}
	}
	return errors.Join(repository.ErrNotFound, errors.New("not found"))
}
