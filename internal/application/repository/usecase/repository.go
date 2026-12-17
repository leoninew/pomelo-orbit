package repositorysvc

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	templatex "github.com/leoninew/pomelo-orbit/internal/common/template"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var (
	repositoryCodePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)
	scpGitUrlPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*@[A-Za-z0-9][A-Za-z0-9.-]*:[^\s]+$`)
)

func (s Service) ListRepositories(ctx context.Context, userId string, projectId string, page, perPage int, search string) (repository.Page[model.Repository], error) {
	if projectId == "" {
		return repository.Page[model.Repository]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[model.Repository]{}, err
	}
	items, err := s.repositories.ListRepositories(ctx, page, perPage, search)
	if err != nil {
		return repository.Page[model.Repository]{}, apperror.Wrap(apperror.KindInternal, "Failed to list repositories", err)
	}
	return items, nil
}

func (s Service) CreateRepository(ctx context.Context, userId string, input repositorydto.RepositoryCreateInput) (repositorydto.RepositoryDetail, error) {
	projectId := input.ProjectId
	if projectId == "" {
		return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	name, code, sourceType, sourceUrl, branch, credentialId, err := normalizeRepositoryCreateInput(input)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	sanitizedVariables, err := sanitizeRepositoryVariables(input.VariableOverrides)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	variables, err := marshalVariableOverrides(sanitizedVariables)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	item := model.Repository{
		Id:                idutil.NewId(),
		Name:              name,
		Code:              code,
		RepositoryType:    sourceType,
		RepositoryUrl:     sourceUrl,
		GitCredentialId:   credentialId,
		VariableOverrides: variables,
		DefaultBranch:     branch,
	}
	if err := s.normalizeRepositorySource(ctx, &item); err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	if err := s.ensureRepositoryCodeAvailable(ctx, item.Code); err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	credentialName, err := s.ensureCredential(ctx, item.GitCredentialId)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	now := time.Now().UTC()
	item.GitCredentialName = credentialName
	item.CreatedAt = now
	item.UpdatedAt = now
	if err := s.repositories.CreateRepository(ctx, item); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindConflict, "Repository code '"+item.Code+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindValidation, "git_credential_id must reference a shared Git credential")
		}
		return repositorydto.RepositoryDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to create repository", err)
	}
	return s.repositoryDetail(item)
}

func (s Service) RepositoryForUser(ctx context.Context, userId string, projectId string, repositoryId string) (repositorydto.RepositoryDetail, error) {
	item, err := s.loadRepositoryForUser(ctx, userId, projectId, repositoryId)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	return s.repositoryDetail(item)
}

func (s Service) UpdateRepository(ctx context.Context, userId string, projectId string, repositoryId string, input repositorydto.RepositoryUpdateInput) (repositorydto.RepositoryDetail, error) {
	item, err := s.loadRepositoryForUser(ctx, userId, projectId, repositoryId)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	if input.Name != nil {
		item.Name = strings.TrimSpace(*input.Name)
	}
	if input.RepositoryType != nil {
		item.RepositoryType = strings.TrimSpace(*input.RepositoryType)
	}
	if input.RepositoryUrl != nil {
		item.RepositoryUrl = strings.TrimSpace(*input.RepositoryUrl)
	}
	if input.GitCredentialId != nil {
		item.GitCredentialId = normalizeOptionalString(input.GitCredentialId)
	}
	if input.VariableOverrides != nil {
		sanitizedVariables, err := sanitizeRepositoryVariables(*input.VariableOverrides)
		if err != nil {
			return repositorydto.RepositoryDetail{}, err
		}
		variables, err := marshalVariableOverrides(sanitizedVariables)
		if err != nil {
			return repositorydto.RepositoryDetail{}, err
		}
		item.VariableOverrides = variables
	}
	if input.DefaultBranch != nil {
		item.DefaultBranch = strings.TrimSpace(*input.DefaultBranch)
	}
	if item.Name == "" {
		return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindValidation, "Invalid repository fields")
	}
	if err := validateDefaultBranch(item.DefaultBranch); err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	if err := s.normalizeRepositorySource(ctx, &item); err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	credentialName, err := s.ensureCredential(ctx, item.GitCredentialId)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	item.GitCredentialName = credentialName
	item.UpdatedAt = time.Now().UTC()
	if err := s.repositories.UpdateRepository(ctx, item); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindNotFound, "Repository "+repositoryId+" not found")
		}
		if errors.Is(err, repository.ErrDuplicate) {
			return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindConflict, "Repository code '"+item.Code+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return repositorydto.RepositoryDetail{}, apperror.New(apperror.KindValidation, "git_credential_id must reference a shared Git credential")
		}
		return repositorydto.RepositoryDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to update repository", err)
	}
	return s.repositoryDetail(item)
}

func (s Service) DeleteRepository(ctx context.Context, userId string, projectId string, repositoryId string) error {
	item, err := s.loadRepositoryForUser(ctx, userId, projectId, repositoryId)
	if err != nil {
		return err
	}
	bound, err := s.repositories.RepositoryHasBoundPipelines(ctx, item.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check repository pipeline bindings", err)
	}
	if bound {
		return apperror.New(apperror.KindValidation, "Repository is bound to pipelines. Delete the bound pipelines before deleting it.")
	}
	if err := s.repositories.DeleteRepository(ctx, item.Id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Repository "+repositoryId+" not found")
		}
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindConflict, "Repository is referenced by other resources and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete repository", err)
	}
	return nil
}

func (s Service) loadRepositoryForUser(ctx context.Context, userId string, projectId string, repositoryId string) (model.Repository, error) {
	if projectId == "" {
		return model.Repository{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Repository{}, err
	}
	item, err := s.repositories.Repository(ctx, repositoryId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Repository{}, apperror.New(apperror.KindNotFound, "Repository "+repositoryId+" not found")
	}
	if err != nil {
		return model.Repository{}, apperror.Wrap(apperror.KindInternal, "Failed to load repository", err)
	}
	return item, nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId, userId string) error {
	if _, err := s.projects.Project(ctx, projectId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.projects.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return nil
}

func (s Service) ensureRepositoryCodeAvailable(ctx context.Context, code string) error {
	existing, err := s.repositories.RepositoryByCode(ctx, code)
	if err == nil {
		return apperror.New(apperror.KindConflict, "Repository code '"+existing.Code+"' already exists")
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check repository code", err)
	}
	return nil
}

func (s Service) ensureCredential(ctx context.Context, credentialId *string) (*string, error) {
	if credentialId == nil {
		return nil, nil
	}
	name, err := s.credentials.GitCredentialName(ctx, *credentialId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to check credential", err)
	}
	if name == nil {
		return nil, apperror.New(apperror.KindValidation, "git_credential_id must reference a shared Git credential")
	}
	return name, nil
}

func (s Service) repositoryDetail(item model.Repository) (repositorydto.RepositoryDetail, error) {
	variables, err := variableview.Repository(item)
	if err != nil {
		return repositorydto.RepositoryDetail{}, err
	}
	return repositorydto.RepositoryDetail{Repository: item, GitCredentialName: item.GitCredentialName, Variables: variables}, nil
}

func normalizeRepositoryCreateInput(input repositorydto.RepositoryCreateInput) (string, string, string, string, string, *string, error) {
	name := strings.TrimSpace(input.Name)
	code := strings.TrimSpace(input.Code)
	sourceUrl := strings.TrimSpace(input.RepositoryUrl)
	sourceType := strings.TrimSpace(input.RepositoryType)
	branch := strings.TrimSpace(input.DefaultBranch)
	if sourceType == "" {
		sourceType = model.RepositoryTypeRemoteGit
	}
	if branch == "" {
		branch = "master"
	}
	credentialId := normalizeOptionalString(input.GitCredentialId)
	if name == "" || code == "" || !repositoryCodePattern.MatchString(code) {
		return "", "", "", "", "", nil, apperror.New(apperror.KindValidation, "Invalid repository fields")
	}
	if err := validateDefaultBranch(branch); err != nil {
		return "", "", "", "", "", nil, err
	}
	return name, code, sourceType, sourceUrl, branch, credentialId, nil
}

func (s Service) normalizeRepositorySource(ctx context.Context, item *model.Repository) error {
	switch item.RepositoryType {
	case model.RepositoryTypeRemoteGit:
		item.RepositoryUrl = strings.TrimSpace(item.RepositoryUrl)
		return validateRemoteGitUrl(item.RepositoryUrl)
	case model.RepositoryTypeLocalDirectory:
		if item.GitCredentialId != nil {
			return apperror.New(apperror.KindValidation, "local directory repositories do not support Git credentials")
		}
		value, err := s.validateLocalSourcePath(ctx, item.RepositoryUrl)
		if err != nil {
			return err
		}
		item.RepositoryUrl = value
		return nil
	default:
		return apperror.New(apperror.KindValidation, "Unsupported repository_type")
	}
}

func validateRemoteGitUrl(raw string) error {
	if raw == "" {
		return apperror.New(apperror.KindValidation, "repository_url is required for remote Git repositories")
	}
	if strings.HasPrefix(raw, "-") {
		return apperror.New(apperror.KindValidation, "Invalid repository_url")
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return apperror.New(apperror.KindValidation, "Invalid repository_url")
		}
	}
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return apperror.New(apperror.KindValidation, "Invalid repository_url")
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "ssh", "git":
		default:
			return apperror.New(apperror.KindValidation, "Unsupported repository_url scheme")
		}
		if strings.TrimSpace(parsed.Host) == "" {
			return apperror.New(apperror.KindValidation, "Invalid repository_url")
		}
		return nil
	}
	if scpGitUrlPattern.MatchString(raw) {
		return nil
	}
	return apperror.New(apperror.KindValidation, "Invalid repository_url")
}

func validateDefaultBranch(branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return apperror.New(apperror.KindValidation, "Invalid default_branch")
	}
	for _, r := range branch {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return apperror.New(apperror.KindValidation, "Invalid default_branch")
		}
	}
	return nil
}

func (s Service) validateLocalSourcePath(ctx context.Context, path string) (string, error) {
	if s.localSource == nil {
		return "", apperror.New(apperror.KindValidation, "Local directory sources are disabled")
	}
	value, err := s.localSource.Validate(ctx, path)
	if err != nil {
		return "", apperror.New(apperror.KindValidation, "Invalid local source path: "+err.Error())
	}
	return value, nil
}

func normalizeOptionalString(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	result := strings.TrimSpace(*value)
	return &result
}

func marshalVariableOverrides(values []map[string]any) (string, error) {
	if values == nil {
		values = []map[string]any{}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "", apperror.Wrap(apperror.KindValidation, "Invalid variable_overrides", err)
	}
	return string(data), nil
}

func sanitizeRepositoryVariables(values []map[string]any) ([]map[string]any, error) {
	result := make([]map[string]any, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		name, _ := value["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, apperror.New(apperror.KindValidation, "Repository variable name is required")
		}
		if !templatex.IsVariableName(name) {
			return nil, apperror.New(apperror.KindValidation, "Invalid repository variable name: "+name)
		}
		if pipelinevariable.IsPipelineBuiltinVariable(name) {
			return nil, apperror.New(apperror.KindValidation, "Repository variable cannot override system context: "+name)
		}
		if _, exists := seen[name]; exists {
			return nil, apperror.New(apperror.KindValidation, "Duplicate repository variable: "+name)
		}
		seen[name] = struct{}{}

		cleaned := map[string]any{
			"name":     name,
			"source":   "repository_custom",
			"editable": true,
			"secret":   false,
		}
		if rawDescription, exists := value["description"]; exists && rawDescription != nil {
			description, ok := rawDescription.(string)
			if !ok {
				return nil, apperror.New(apperror.KindValidation, "Repository variable description must be a string")
			}
			cleaned["description"] = description
		}
		if rawDefault, exists := value["default"]; exists {
			cleaned["default"] = rawDefault
		}
		if rawValue, exists := value["value"]; exists {
			cleaned["value"] = rawValue
		}
		if rawSecret, exists := value["secret"]; exists && rawSecret != nil {
			secret, ok := rawSecret.(bool)
			if !ok {
				return nil, apperror.New(apperror.KindValidation, "Repository variable secret must be a boolean")
			}
			cleaned["secret"] = secret
		}
		result = append(result, cleaned)
	}
	return result, nil
}
