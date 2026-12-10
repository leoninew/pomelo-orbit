package model

import "time"

type ArtifactRegistry struct {
	Id             string
	Name           string
	Host           string
	Namespace      string
	CredentialId   string
	CredentialName string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
