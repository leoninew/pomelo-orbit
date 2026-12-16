package environmentsvc

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"strings"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"golang.org/x/crypto/ssh"
)

func generateSSHKeypair() (publicKey string, privateKey string, err error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", apperror.Wrap(apperror.KindInternal, "Failed to generate deployment SSH key", err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return "", "", apperror.Wrap(apperror.KindInternal, "Failed to encode deployment SSH private key", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return "", "", apperror.Wrap(apperror.KindInternal, "Failed to derive deployment SSH public key", err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), string(pem.EncodeToMemory(block)), nil
}

func (s Service) createAccessCredential(ctx context.Context, accessId string) (model.EnvironmentCredential, error) {
	if s.environmentCredentials == nil {
		return model.EnvironmentCredential{}, apperror.New(apperror.KindInternal, "environment credential store is not configured")
	}
	if strings.TrimSpace(s.secretKey) == "" {
		return model.EnvironmentCredential{}, apperror.New(apperror.KindInternal, "credential encryption key is not configured")
	}
	publicKey, privateKey, err := generateSSHKeypair()
	if err != nil {
		return model.EnvironmentCredential{}, err
	}
	encrypted, err := security.EncryptString(s.secretKey, privateKey)
	if err != nil {
		return model.EnvironmentCredential{}, apperror.Wrap(apperror.KindInternal, "Failed to encrypt deployment SSH private key", err)
	}
	item := model.EnvironmentCredential{
		Id:                  idutil.NewId(),
		AccessId:            accessId,
		PublicKey:           publicKey,
		EncryptedPrivateKey: encrypted,
		Revision:            1,
		CreatedAt:           time.Now().UTC(),
	}
	if err := s.environmentCredentials.CreateEnvironmentCredential(ctx, item); err != nil {
		return model.EnvironmentCredential{}, apperror.Wrap(apperror.KindInternal, "Failed to create environment credential", err)
	}
	return item, nil
}

func (s Service) accessCredential(ctx context.Context, accessId string) (model.EnvironmentCredential, error) {
	if s.environmentCredentials == nil {
		return model.EnvironmentCredential{}, apperror.New(apperror.KindInternal, "environment credential store is not configured")
	}
	item, err := s.environmentCredentials.EnvironmentCredentialByAccess(ctx, accessId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.EnvironmentCredential{}, apperror.New(apperror.KindNotFound, "Environment credential not found")
		}
		return model.EnvironmentCredential{}, apperror.Wrap(apperror.KindInternal, "Failed to load environment credential", err)
	}
	return item, nil
}

// ensureAccessCredential only serves the explicit SSH initialization command.
// It never selects an unbound credential from another access.
func (s Service) ensureAccessCredential(ctx context.Context, access model.EnvironmentAccess) (model.EnvironmentCredential, error) {
	credential, err := s.accessCredential(ctx, access.Id)
	if err == nil {
		if !matchesAccessCredential(access, credential) {
			return model.EnvironmentCredential{}, apperror.New(apperror.KindConflict, "Environment SSH credential changed during initialization")
		}
		return credential, nil
	}
	if !apperror.IsKind(err, apperror.KindNotFound) {
		return model.EnvironmentCredential{}, err
	}
	if access.HasSSHCredentialBinding() {
		return model.EnvironmentCredential{}, apperror.New(apperror.KindConflict, "Environment SSH credential changed during initialization")
	}
	return s.createAccessCredential(ctx, access.Id)
}

func decryptEnvironmentPrivateKey(secretKey string, item model.EnvironmentCredential) (environmentdto.DeploymentSSHPrivateKey, error) {
	privateKey, err := security.DecryptString(secretKey, item.EncryptedPrivateKey)
	if err != nil {
		return environmentdto.DeploymentSSHPrivateKey{}, apperror.Wrap(apperror.KindInternal, "Failed to decrypt deployment SSH private key", err)
	}
	return environmentdto.DeploymentSSHPrivateKey{
		PrivateKey: privateKey,
		PublicKey:  item.PublicKey,
	}, nil
}

func matchesAccessCredential(access model.EnvironmentAccess, credential model.EnvironmentCredential) bool {
	return access.IsSSH() &&
		credential.Id == access.SSH.CredentialId &&
		credential.AccessId == access.Id &&
		credential.Revision == access.SSH.CredentialRevision
}

func (s Service) deleteAccessCredential(ctx context.Context, accessId string) error {
	if s.environmentCredentials == nil {
		return apperror.New(apperror.KindInternal, "environment credential store is not configured")
	}
	if err := s.environmentCredentials.DeleteEnvironmentCredential(ctx, accessId); err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to remove environment SSH credential", err)
	}
	return nil
}
