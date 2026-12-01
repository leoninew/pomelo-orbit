package credentialsvc

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	project      repository.ProjectReader
	credential   repository.CredentialStore
	repositories repository.RepositoryStore
	secretKey    string
}

func New(project repository.ProjectReader, credential repository.CredentialStore, repositories repository.RepositoryStore, secretKey string) Service {
	return Service{project: project, credential: credential, repositories: repositories, secretKey: secretKey}
}

func (s Service) ListCredentials(ctx context.Context, userId string, projectId string, page int, perPage int, search, usage string) (repository.Page[model.Credential], error) {
	if projectId == "" {
		return repository.Page[model.Credential]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[model.Credential]{}, err
	}
	types := model.CredentialTypes(usage)
	if types == nil {
		return repository.Page[model.Credential]{}, apperror.New(apperror.KindValidation, "usage must be git or registry")
	}
	items, err := s.credential.ListCredentials(ctx, page, perPage, search, types)
	if err != nil {
		return repository.Page[model.Credential]{}, apperror.Wrap(apperror.KindInternal, "Failed to list credentials", err)
	}
	return items, nil
}

func (s Service) CreateCredential(ctx context.Context, userId string, input credentialdto.CredentialCreateInput) (model.Credential, error) {
	projectId, name, credentialType, data, err := normalizeCredentialCreateInput(input)
	if err != nil {
		return model.Credential{}, err
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Credential{}, err
	}
	return s.createCredentialRecord(ctx, name, credentialType, data)
}

func (s Service) ImportCredential(ctx context.Context, userId string, input credentialdto.CredentialCreateInput) (model.Credential, error) {
	return s.CreateCredential(ctx, userId, input)
}

func (s Service) CredentialForUser(ctx context.Context, userId string, projectId string, credentialId string) (model.Credential, error) {
	return s.loadCredentialForUser(ctx, userId, projectId, credentialId)
}

func (s Service) CredentialDetailForUser(ctx context.Context, userId string, projectId string, credentialId string) (credentialdto.CredentialDetail, error) {
	credential, err := s.loadCredentialForUser(ctx, userId, projectId, credentialId)
	if err != nil {
		return credentialdto.CredentialDetail{}, err
	}
	decrypted, err := s.decryptCredentialData(credential.EncryptedData)
	if err != nil {
		return credentialdto.CredentialDetail{}, err
	}
	return credentialdto.CredentialDetail{Credential: credential, Data: decrypted}, nil
}

func (s Service) UpdateCredential(ctx context.Context, userId string, projectId string, credentialId string, input credentialdto.CredentialUpdateInput) (model.Credential, error) {
	credential, err := s.loadCredentialForUser(ctx, userId, projectId, credentialId)
	if err != nil {
		return model.Credential{}, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return model.Credential{}, apperror.New(apperror.KindValidation, "Invalid credential fields")
		}
		if err := s.ensureCredentialNameAvailable(ctx, name, credential.Id); err != nil {
			return model.Credential{}, err
		}
		credential.Name = name
	}
	if input.Data != nil {
		if err := validateCredentialData(credential.Type, *input.Data); err != nil {
			return model.Credential{}, err
		}
		encrypted, err := s.encryptCredentialData(*input.Data)
		if err != nil {
			return model.Credential{}, err
		}
		credential.EncryptedData = encrypted
	}
	credential.Revision++
	credential.UpdatedAt = time.Now().UTC()
	if err := s.credential.UpdateCredential(ctx, credential); err != nil {
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to update credential", err)
	}
	updated, err := s.credential.Credential(ctx, credential.Id)
	if err != nil {
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to load credential", err)
	}
	return updated, nil
}

func (s Service) DeleteCredential(ctx context.Context, userId string, projectId string, credentialId string) error {
	credential, err := s.loadCredentialForUser(ctx, userId, projectId, credentialId)
	if err != nil {
		return err
	}
	referenced, err := s.repositories.RepositoryReferencesCredential(ctx, credential.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check credential references", err)
	}
	if referenced {
		return apperror.New(apperror.KindValidation, "Credential is still used by repositories. Remove it from those repositories before deleting it.")
	}
	if err := s.credential.DeleteCredential(ctx, credential.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindConflict, "Credential is still used by repositories. Remove it from those repositories before deleting it.")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete credential", err)
	}
	return nil
}

func (s Service) ExportCredential(ctx context.Context, userId string, projectId string, credentialId string) (credentialdto.CredentialExport, error) {
	credential, err := s.loadCredentialForUser(ctx, userId, projectId, credentialId)
	if err != nil {
		return credentialdto.CredentialExport{}, err
	}
	decrypted, err := s.decryptCredentialData(credential.EncryptedData)
	if err != nil {
		return credentialdto.CredentialExport{}, err
	}
	return credentialdto.CredentialExport{Version: credentialdto.CredentialExportVersion, Name: credential.Name, Type: credential.Type, Data: decrypted}, nil
}

func (s Service) createCredentialRecord(ctx context.Context, name string, credentialType string, data string) (model.Credential, error) {
	if err := s.ensureCredentialNameAvailable(ctx, name, ""); err != nil {
		return model.Credential{}, err
	}
	encrypted, err := s.encryptCredentialData(data)
	if err != nil {
		return model.Credential{}, err
	}
	now := time.Now().UTC()
	credential := model.Credential{Id: idutil.NewId(), Name: name, Type: credentialType, EncryptedData: encrypted, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.credential.CreateCredential(ctx, credential); err != nil {
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to create credential", err)
	}
	created, err := s.credential.Credential(ctx, credential.Id)
	if err != nil {
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to load credential", err)
	}
	return created, nil
}

func (s Service) encryptCredentialData(data string) (string, error) {
	encrypted, err := security.EncryptString(s.secretKey, data)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to encrypt credential", err)
	}
	return encrypted, nil
}

func (s Service) decryptCredentialData(data string) (string, error) {
	decrypted, err := security.DecryptString(s.secretKey, data)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to decrypt credential", err)
	}
	return decrypted, nil
}

func (s Service) loadCredentialForUser(ctx context.Context, userId string, projectId string, credentialId string) (model.Credential, error) {
	if projectId == "" {
		return model.Credential{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Credential{}, err
	}
	credential, err := s.credential.Credential(ctx, credentialId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Credential{}, apperror.New(apperror.KindNotFound, "Credential "+credentialId+" not found")
		}
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to load credential", err)
	}
	return credential, nil
}

func (s Service) ensureCredentialNameAvailable(ctx context.Context, name string, excludeId string) error {
	if name == "" {
		return apperror.New(apperror.KindValidation, "Invalid credential fields")
	}
	existing, err := s.credential.CredentialByName(ctx, name)
	if err == nil {
		if existing.Id != excludeId {
			return apperror.New(apperror.KindConflict, "Credential name '"+name+"' already exists")
		}
		return nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check credential name", err)
	}
	return nil
}

func normalizeCredentialCreateInput(input credentialdto.CredentialCreateInput) (string, string, string, string, error) {
	projectId := input.ProjectId
	name := strings.TrimSpace(input.Name)
	credentialType := strings.TrimSpace(input.Type)
	if projectId == "" {
		return "", "", "", "", apperror.New(apperror.KindValidation, "project_id is required")
	}
	if name == "" || !slices.Contains(model.CredentialTypes(""), credentialType) {
		return "", "", "", "", apperror.New(apperror.KindValidation, "Invalid credential fields")
	}
	if err := validateCredentialData(credentialType, input.Data); err != nil {
		return "", "", "", "", err
	}
	return projectId, name, credentialType, input.Data, nil
}

func validateCredentialData(credentialType, data string) error {
	if credentialType == "registry_token" {
		username, password, found := strings.Cut(data, ":")
		if !found || strings.TrimSpace(username) == "" || password == "" || strings.ContainsAny(data, "\r\n\x00") {
			return apperror.New(apperror.KindValidation, "Registry credential must use username:password format")
		}
	}
	if data == "" {
		return apperror.New(apperror.KindValidation, "Invalid credential fields")
	}
	return nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	if _, err := s.project.Project(ctx, projectId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.project.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return nil
}
