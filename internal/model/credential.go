package model

import "time"

const (
	CredentialTypeGit      = "git"
	CredentialTypeRegistry = "registry"

	CredentialSubtypeGitHubToken = "github_token"
	CredentialSubtypeGiteeToken  = "gitee_token"
	CredentialSubtypeGiteaToken  = "gitea_token"
	CredentialSubtypeGitSSH      = "git_ssh"
)

type Credential struct {
	Id            string    `db:"id"`
	Name          string    `db:"name"`
	Type          string    `db:"type"`
	Subtype       string    `db:"subtype"`
	EncryptedData string    `db:"encrypted_data"`
	Revision      int64     `db:"revision"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}
