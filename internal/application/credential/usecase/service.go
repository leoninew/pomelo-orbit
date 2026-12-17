package credentialsvc

import (
	"context"
	"errors"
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
	project    repository.ProjectReader
	credential repository.CredentialStore
	secretKey  string
}

func New(project repository.ProjectReader, credential repository.CredentialStore, secretKey string) Service {
	return Service{project: project, credential: credential, secretKey: secretKey}
}

func (s Service) ListCredentials(ctx context.Context, userId string, projectId string, page int, perPage int, search, credentialType string) (repository.Page[model.Credential], error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[model.Credential]{}, err
	}
	credentialType = strings.TrimSpace(credentialType)
	if credentialType != "" && credentialType != model.CredentialTypeGit && credentialType != model.CredentialTypeRegistry {
		return repository.Page[model.Credential]{}, apperror.New(apperror.KindValidation, "type must be git or registry")
	}
	items, err := s.credential.ListCredentials(ctx, page, perPage, search, credentialType)
	if err != nil {
		return repository.Page[model.Credential]{}, apperror.Wrap(apperror.KindInternal, "Failed to list credentials", err)
	}
	return items, nil
}

func (s Service) CreateCredential(ctx context.Context, userId string, input credentialdto.CredentialCreateInput) (model.Credential, error) {
	input.ProjectId = strings.TrimSpace(input.ProjectId)
	if err := s.ensureProjectMembership(ctx, input.ProjectId, userId); err != nil {
		return model.Credential{}, err
	}
	input, err := normalizeCredentialCreateInput(input)
	if err != nil {
		return model.Credential{}, err
	}
	return s.createCredentialRecord(ctx, input)
}

func (s Service) ImportCredential(ctx context.Context, userId string, input credentialdto.CredentialImportInput) (model.Credential, error) {
	projectId := strings.TrimSpace(input.ProjectId)
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Credential{}, err
	}
	if strings.TrimSpace(input.Version) != credentialdto.CredentialExportVersion {
		return model.Credential{}, apperror.New(apperror.KindValidation, "Unsupported credential import version")
	}
	normalized, err := normalizeCredentialCreateInput(credentialdto.CredentialCreateInput{
		ProjectId: projectId,
		Name:      input.Name,
		Type:      input.Type,
		Subtype:   input.Subtype,
		Data:      input.Data,
	})
	if err != nil {
		return model.Credential{}, err
	}
	return s.createCredentialRecord(ctx, normalized)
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
		if err := validateCredentialData(credential.Type, credential.Subtype, *input.Data); err != nil {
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
		if errors.Is(err, repository.ErrDuplicate) {
			return model.Credential{}, apperror.New(apperror.KindConflict, "Credential name '"+credential.Name+"' already exists")
		}
		if errors.Is(err, repository.ErrNotFound) {
			return model.Credential{}, apperror.New(apperror.KindNotFound, "Credential "+credential.Id+" not found")
		}
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to update credential", err)
	}
	return credential, nil
}

func (s Service) DeleteCredential(ctx context.Context, userId string, projectId string, credentialId string) error {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return err
	}
	credentialId = strings.TrimSpace(credentialId)
	if credentialId == "" {
		return apperror.New(apperror.KindValidation, "credential_id is required")
	}
	if err := s.credential.DeleteCredential(ctx, credentialId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Credential "+credentialId+" not found")
		}
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindConflict, "Credential is still used by repositories or artifact registries. Remove its references before deleting it.")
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
	return credentialdto.CredentialExport{Version: credentialdto.CredentialExportVersion, Name: credential.Name, Type: credential.Type, Subtype: credential.Subtype, Data: decrypted}, nil
}

func (s Service) createCredentialRecord(ctx context.Context, input credentialdto.CredentialCreateInput) (model.Credential, error) {
	if err := s.ensureCredentialNameAvailable(ctx, input.Name, ""); err != nil {
		return model.Credential{}, err
	}
	encrypted, err := s.encryptCredentialData(input.Data)
	if err != nil {
		return model.Credential{}, err
	}
	now := time.Now().UTC()
	credential := model.Credential{Id: idutil.NewId(), Name: input.Name, Type: input.Type, Subtype: input.Subtype, EncryptedData: encrypted, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.credential.CreateCredential(ctx, credential); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.Credential{}, apperror.New(apperror.KindConflict, "Credential name '"+credential.Name+"' already exists")
		}
		return model.Credential{}, apperror.Wrap(apperror.KindInternal, "Failed to create credential", err)
	}
	return credential, nil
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
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Credential{}, err
	}
	credentialId = strings.TrimSpace(credentialId)
	if credentialId == "" {
		return model.Credential{}, apperror.New(apperror.KindValidation, "credential_id is required")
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

func normalizeCredentialCreateInput(input credentialdto.CredentialCreateInput) (credentialdto.CredentialCreateInput, error) {
	input.ProjectId = strings.TrimSpace(input.ProjectId)
	input.Name = strings.TrimSpace(input.Name)
	input.Type = strings.TrimSpace(input.Type)
	input.Subtype = strings.TrimSpace(input.Subtype)
	if input.ProjectId == "" {
		return credentialdto.CredentialCreateInput{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if input.Name == "" {
		return credentialdto.CredentialCreateInput{}, apperror.New(apperror.KindValidation, "Invalid credential fields")
	}
	if err := validateCredentialKind(input.Type, input.Subtype); err != nil {
		return credentialdto.CredentialCreateInput{}, err
	}
	if err := validateCredentialData(input.Type, input.Subtype, input.Data); err != nil {
		return credentialdto.CredentialCreateInput{}, err
	}
	return input, nil
}

func validateCredentialKind(credentialType, subtype string) error {
	switch credentialType {
	case model.CredentialTypeGit:
		switch subtype {
		case model.CredentialSubtypeGitHubToken, model.CredentialSubtypeGiteeToken, model.CredentialSubtypeGiteaToken, model.CredentialSubtypeGitSSH:
			return nil
		}
		return apperror.New(apperror.KindValidation, "Git credential subtype must be github_token, gitee_token, gitea_token or git_ssh")
	case model.CredentialTypeRegistry:
		if subtype != "" {
			return apperror.New(apperror.KindValidation, "Registry credential subtype must be empty")
		}
		return nil
	default:
		return apperror.New(apperror.KindValidation, "Credential type must be git or registry")
	}
}

func validateCredentialData(credentialType, subtype, data string) error {
	if strings.TrimSpace(data) == "" {
		return apperror.New(apperror.KindValidation, "Invalid credential fields")
	}
	switch credentialType {
	case model.CredentialTypeRegistry:
		username, password, found := strings.Cut(data, ":")
		if !found || strings.TrimSpace(username) == "" || password == "" || strings.ContainsAny(data, "\r\n\x00") {
			return apperror.New(apperror.KindValidation, "Registry credential must use username:password format")
		}
	case model.CredentialTypeGit:
		switch subtype {
		case model.CredentialSubtypeGitHubToken:
			if strings.ContainsAny(data, "\r\n\x00") {
				return apperror.New(apperror.KindValidation, "Git token credential must not contain control characters")
			}
		case model.CredentialSubtypeGiteeToken, model.CredentialSubtypeGiteaToken:
			if strings.ContainsAny(data, "\r\n\x00") {
				return apperror.New(apperror.KindValidation, "Git token credential must not contain control characters")
			}
			username, token, found := strings.Cut(data, ":")
			if !found || strings.TrimSpace(username) == "" || strings.TrimSpace(token) == "" {
				return apperror.New(apperror.KindValidation, "Gitee and Gitea token credentials must use username:token format")
			}
		case model.CredentialSubtypeGitSSH:
			if strings.ContainsRune(data, '\x00') {
				return apperror.New(apperror.KindValidation, "SSH private key must not contain null bytes")
			}
		}
	}
	return nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	projectId = strings.TrimSpace(projectId)
	if projectId == "" {
		return apperror.New(apperror.KindValidation, "project_id is required")
	}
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
