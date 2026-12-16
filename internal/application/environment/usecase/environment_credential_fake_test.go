package environmentsvc

import (
	"context"
	"testing"
	"time"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testCredentialSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

type memoryEnvironmentCredentials struct {
	items []model.EnvironmentCredential
	reads int
}

func (m *memoryEnvironmentCredentials) EnvironmentCredentialByAccess(_ context.Context, accessId string) (model.EnvironmentCredential, error) {
	m.reads++
	for _, item := range m.items {
		if item.AccessId == accessId {
			return item, nil
		}
	}
	return model.EnvironmentCredential{}, repository.ErrNotFound
}

func credentialsForAccess(t *testing.T, access model.EnvironmentAccess, privateKey string) *memoryEnvironmentCredentials {
	t.Helper()
	encrypted, err := security.EncryptString(testCredentialSecret, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	revision := int64(1)
	id := "credential-1"
	if access.SSH != nil {
		id = access.SSH.CredentialId
		revision = access.SSH.CredentialRevision
	}
	return &memoryEnvironmentCredentials{items: []model.EnvironmentCredential{{
		Id: id, AccessId: access.Id, PublicKey: "ssh-ed25519 test",
		EncryptedPrivateKey: encrypted, Revision: revision,
	}}}
}

func (m *memoryEnvironmentCredentials) CreateEnvironmentCredential(_ context.Context, credential model.EnvironmentCredential) error {
	if credential.CreatedAt.IsZero() {
		credential.CreatedAt = time.Now().UTC()
	}
	m.items = append(m.items, credential)
	return nil
}

func (m *memoryEnvironmentCredentials) DeleteEnvironmentCredential(_ context.Context, accessId string) error {
	for index := range m.items {
		if m.items[index].AccessId != accessId {
			continue
		}
		m.items = append(m.items[:index], m.items[index+1:]...)
		return nil
	}
	return nil
}
