package handoversvc

import (
	"strings"

	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func encryptPackagePrivateKey(secretKey string, item *handoverdto.Package) error {
	for index := range item.Environment.Accesses {
		credential := item.Environment.Accesses[index].Credential
		if credential == nil || credential.PrivateKey == "" {
			continue
		}
		encryptedPrivateKey, err := security.EncryptString(secretKey, credential.PrivateKey)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to encrypt handover environment SSH private key", err)
		}
		credential.EncryptedPrivateKey = encryptedPrivateKey
		credential.PrivateKey = ""
	}
	return nil
}

func decryptPackagePrivateKey(systemKey string, suppliedKey string, item *handoverdto.Package) error {
	decryptionKey := systemKey
	if trimmed := strings.TrimSpace(suppliedKey); trimmed != "" {
		decryptionKey = trimmed
	}
	for index := range item.Environment.Accesses {
		credential := item.Environment.Accesses[index].Credential
		if credential == nil || credential.EncryptedPrivateKey == "" {
			continue
		}
		privateKey, err := security.DecryptString(decryptionKey, credential.EncryptedPrivateKey)
		if err != nil {
			return apperror.Wrap(apperror.KindValidation, "Failed to decrypt handover environment SSH private key", err)
		}
		credential.PrivateKey = privateKey
		credential.EncryptedPrivateKey = ""
	}
	return nil
}
