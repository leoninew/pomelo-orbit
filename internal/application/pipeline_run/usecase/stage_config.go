package pipelinerunsvc

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (e Executor) pipelineStageRunConfig(ctx context.Context, repo model.Repository, runtime pipelinevariable.RuntimeVariables, stage model.StageDefinition) (string, []string, error) {
	script := commandLines(stage.Script)
	environment := envMap(runtime.ValuesForStage(stage))
	if repo.RepositoryType == model.RepositoryTypeLocalDirectory || repo.GitCredentialId == nil || !stageUsesRepositoryUrl(stage.Script, repo.RepositoryUrl) {
		return script, environment, nil
	}
	credential, err := e.credentials.GitCredential(ctx, *repo.GitCredentialId)
	if err != nil {
		return "", nil, fmt.Errorf("load git credential: %w", err)
	}
	authenticatedUrl, err := e.authenticatedRepositoryUrl(repo.RepositoryUrl, credential)
	if err != nil {
		return "", nil, err
	}
	environment = append(environment, gitCredentialEnvironment(repo.RepositoryUrl, authenticatedUrl)...)
	return script, environment, nil
}

func stageUsesRepositoryUrl(script string, repositoryUrl string) bool {
	return strings.TrimSpace(repositoryUrl) != "" && strings.Contains(script, repositoryUrl)
}

func (e Executor) authenticatedRepositoryUrl(repositoryUrl string, credential model.Credential) (string, error) {
	if credential.Type != model.CredentialTypeGit {
		return "", fmt.Errorf("unsupported credential type for git repository: %s", credential.Type)
	}
	credentialData, err := security.DecryptString(e.secretKey, credential.EncryptedData)
	if err != nil {
		return "", fmt.Errorf("decrypt git credential: %w", err)
	}
	switch credential.Subtype {
	case model.CredentialSubtypeGitHubToken:
		return buildAuthenticatedRepositoryUrl(repositoryUrl, credentialData)
	case model.CredentialSubtypeGiteeToken, model.CredentialSubtypeGiteaToken:
		username, token, err := splitUsernameTokenCredential(credential.Subtype, credentialData)
		if err != nil {
			return "", err
		}
		return buildAuthenticatedRepositoryUrl(repositoryUrl, username+":"+token)
	case model.CredentialSubtypeGitSSH:
		return "", fmt.Errorf("git_ssh credentials are not supported by pomelo-orbit pipeline execution")
	default:
		return "", fmt.Errorf("unsupported git credential subtype: %s", credential.Subtype)
	}
}

func splitUsernameTokenCredential(credentialType, value string) (string, string, error) {
	username, token, ok := strings.Cut(value, ":")
	username = strings.TrimSpace(username)
	if !ok || username == "" || token == "" {
		return "", "", fmt.Errorf("%s credential must be username:token", credentialType)
	}
	return username, token, nil
}

func buildAuthenticatedRepositoryUrl(repositoryUrl string, authPart string) (string, error) {
	if strings.TrimSpace(authPart) == "" {
		return "", fmt.Errorf("git credential data is empty")
	}
	parsed, err := url.Parse(repositoryUrl)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", fmt.Errorf("unsupported repository URL format: %s", repositoryUrl)
	}
	if strings.Contains(authPart, ":") {
		username, password, _ := strings.Cut(authPart, ":")
		parsed.User = url.UserPassword(username, password)
	} else {
		parsed.User = url.User(authPart)
	}
	return parsed.String(), nil
}

func gitCredentialEnvironment(repositoryUrl string, authenticatedUrl string) []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url." + authenticatedUrl + ".insteadOf",
		"GIT_CONFIG_VALUE_0=" + repositoryUrl,
	}
}
