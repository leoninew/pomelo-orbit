package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// CredentialStore persists repository credentials.
type CredentialStore interface {
	ListCredentials(ctx context.Context, page int, perPage int, search string, credentialType string) (Page[model.Credential], error)
	Credential(ctx context.Context, id string) (model.Credential, error)
	GitCredential(ctx context.Context, id string) (model.Credential, error)
	RegistryCredential(ctx context.Context, id string) (model.Credential, error)
	CredentialByName(ctx context.Context, name string) (model.Credential, error)
	GitCredentialName(ctx context.Context, id string) (*string, error)
	CreateCredential(ctx context.Context, credential model.Credential) error
	UpdateCredential(ctx context.Context, credential model.Credential) error
	DeleteCredential(ctx context.Context, id string) error
}
