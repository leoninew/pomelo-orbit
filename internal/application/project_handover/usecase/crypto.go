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
	if item.Gateway != nil && item.Gateway.Config.DNSApiToken != "" {
		encryptedToken, err := security.EncryptString(secretKey, item.Gateway.Config.DNSApiToken)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to encrypt handover gateway DNS API token", err)
		}
		item.Gateway.EncryptedDNSApiToken = encryptedToken
		item.Gateway.Config.DNSApiToken = ""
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
	if item.Gateway != nil && item.Gateway.EncryptedDNSApiToken != "" {
		dnsApiToken, err := security.DecryptString(decryptionKey, item.Gateway.EncryptedDNSApiToken)
		if err != nil {
			return apperror.Wrap(apperror.KindValidation, "Failed to decrypt handover gateway DNS API token", err)
		}
		item.Gateway.Config.DNSApiToken = dnsApiToken
		item.Gateway.EncryptedDNSApiToken = ""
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
