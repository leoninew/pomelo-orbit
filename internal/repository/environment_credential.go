package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type EnvironmentCredentialStore interface {
	EnvironmentCredentialByAccess(ctx context.Context, accessId string) (model.EnvironmentCredential, error)
	CreateEnvironmentCredential(ctx context.Context, credential model.EnvironmentCredential) error
	DeleteEnvironmentCredential(ctx context.Context, accessId string) error
}
