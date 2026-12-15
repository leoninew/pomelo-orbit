package repositoryhandler

import (
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRepositoryListResponseIncludesGitCredentialName(t *testing.T) {
	credentialId := "cred-1"
	credentialName := "Gitea Token"
	resp := repositoryListResponse(model.Repository{
		Id:                "repo-1",
		Name:              "K12",
		Code:              "k12",
		RepositoryType:    model.RepositoryTypeRemoteGit,
		RepositoryUrl:     "https://example.test/k12.git",
		GitCredentialId:   &credentialId,
		GitCredentialName: &credentialName,
		DefaultBranch:     "develop",
	})
	if !resp.HasCredential || resp.GitCredentialId != credentialId {
		t.Fatalf("credential binding = (%v, %q), want (true, %q)", resp.HasCredential, resp.GitCredentialId, credentialId)
	}
	if resp.GitCredentialName == nil || *resp.GitCredentialName != credentialName {
		t.Fatalf("git_credential_name = %v, want %q", resp.GitCredentialName, credentialName)
	}
}
