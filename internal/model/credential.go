package model

import "time"

type Credential struct {
	Id            string    `db:"id"`
	Name          string    `db:"name"`
	Type          string    `db:"type"`
	EncryptedData string    `db:"encrypted_data"`
	Revision      int64     `db:"revision"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}

func CredentialTypes(usage string) []string {
	git := []string{"git_ssh", "github_token", "gitee_token", "gitea_token"}
	switch usage {
	case "git":
		return git
	case "registry":
		return []string{"registry_token"}
	case "":
		return append(git, "registry_token")
	default:
		return nil
	}
}
