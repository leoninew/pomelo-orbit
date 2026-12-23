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
	if item.DNS != nil && item.DNS.ApiToken != "" {
		encryptedToken, err := security.EncryptString(secretKey, item.DNS.ApiToken)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to encrypt handover DNS API token", err)
		}
		item.DNS.EncryptedApiToken = encryptedToken
		item.DNS.ApiToken = ""
	}
	for index := range item.Routes {
		certKey := item.Routes[index].Route.CertKey
		if certKey == nil || *certKey == "" {
			continue
		}
		encryptedKey, err := security.EncryptString(secretKey, *certKey)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to encrypt handover route certificate key", err)
		}
		item.Routes[index].EncryptedCertKey = encryptedKey
		item.Routes[index].Route.CertKey = nil
	}
	return nil
}

func decryptPackageSecrets(systemKey string, suppliedKey string, item *handoverdto.Package, includeEnvironment bool) error {
	decryptionKey := systemKey
	if trimmed := strings.TrimSpace(suppliedKey); trimmed != "" {
		decryptionKey = trimmed
	}
	if includeEnvironment {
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
	}
	if item.DNS != nil && item.DNS.EncryptedApiToken != "" {
		dnsApiToken, err := security.DecryptString(decryptionKey, item.DNS.EncryptedApiToken)
		if err != nil {
			return apperror.Wrap(apperror.KindValidation, "Failed to decrypt handover DNS API token", err)
		}
		item.DNS.ApiToken = dnsApiToken
		item.DNS.EncryptedApiToken = ""
	}
	for index := range item.Routes {
		if item.Routes[index].EncryptedCertKey == "" {
			continue
		}
		certKey, err := security.DecryptString(decryptionKey, item.Routes[index].EncryptedCertKey)
		if err != nil {
			return apperror.Wrap(apperror.KindValidation, "Failed to decrypt handover route certificate key", err)
		}
		item.Routes[index].Route.CertKey = &certKey
		item.Routes[index].EncryptedCertKey = ""
	}
	return nil
}
