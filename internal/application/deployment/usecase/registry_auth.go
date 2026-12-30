package deploymentsvc

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) resolveRegistryAuthTargets(ctx context.Context, plan model.EffectiveServicePlan) ([]deploymentdto.RegistryAuthTarget, error) {
	idSet := make(map[string]struct{})
	for _, component := range plan.Components {
		if component.ArtifactRegistryId == nil {
			continue
		}
		if id := strings.TrimSpace(*component.ArtifactRegistryId); id != "" {
			idSet[id] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return nil, nil
	}
	if s.registries == nil {
		return nil, apperror.New(apperror.KindInternal, "deployment artifact registry reader is not configured")
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	registries, err := s.registries.ArtifactRegistriesByIds(ctx, ids)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load artifact registries", err)
	}

	byHost := make(map[string]deploymentdto.RegistryAuthTarget)
	for _, id := range ids {
		registry, exists := registries[id]
		if !exists {
			return nil, apperror.New(apperror.KindNotFound, fmt.Sprintf("Artifact registry %s not found", id))
		}
		if registry.PullCredentialId == nil || strings.TrimSpace(*registry.PullCredentialId) == "" {
			continue
		}
		credId := strings.TrimSpace(*registry.PullCredentialId)
		host := model.NormalizedRegistryHost(registry.Host)
		if host == "" {
			return nil, apperror.New(apperror.KindValidation, fmt.Sprintf("Artifact registry %s has an invalid host", registry.Name))
		}
		if existing, conflict := byHost[host]; conflict {
			if existing.CredentialId != credId {
				return nil, apperror.New(apperror.KindConflict, fmt.Sprintf("Conflicting pull credentials configured for registry host %s (%s and %s)", host, existing.RegistryName, registry.Name))
			}
			continue
		}
		if s.credentials == nil {
			return nil, apperror.New(apperror.KindInternal, "deployment registry credential reader is not configured")
		}
		cred, err := s.credentials.RegistryCredential(ctx, credId)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, apperror.New(apperror.KindNotFound, fmt.Sprintf("Registry pull credential %s for registry %s not found", credId, registry.Name))
			}
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load registry pull credential", err)
		}
		if _, _, err := decryptRegistryCredential(s.secretKey, cred); err != nil {
			return nil, apperror.New(apperror.KindValidation, fmt.Sprintf("Registry pull credential for registry %s is invalid or corrupted", registry.Name))
		}
		byHost[host] = deploymentdto.RegistryAuthTarget{
			RegistryId:         registry.Id,
			RegistryName:       registry.Name,
			Host:               host,
			CredentialId:       cred.Id,
			CredentialRevision: cred.Revision,
		}
	}
	if len(byHost) == 0 {
		return nil, nil
	}
	hosts := make([]string, 0, len(byHost))
	for host := range byHost {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	targets := make([]deploymentdto.RegistryAuthTarget, 0, len(hosts))
	for _, host := range hosts {
		targets = append(targets, byHost[host])
	}
	return targets, nil
}

func (s ExecutionService) resolveRegistryCredentials(ctx context.Context, targets []deploymentdto.RegistryAuthTarget) ([]deploymentport.RegistryCredential, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	if s.credentials == nil {
		return nil, errors.New("deployment registry credential reader is not configured")
	}
	credentials := make([]deploymentport.RegistryCredential, 0, len(targets))
	for _, target := range targets {
		cred, err := s.credentials.RegistryCredential(ctx, target.CredentialId)
		if err != nil {
			return nil, fmt.Errorf("load registry pull credential for %s (%s): %w", target.RegistryName, target.Host, err)
		}
		username, password, err := decryptRegistryCredential(s.secretKey, cred)
		if err != nil {
			return nil, fmt.Errorf("decrypt registry pull credential for %s (%s): %w", target.RegistryName, target.Host, err)
		}
		credentials = append(credentials, deploymentport.RegistryCredential{
			RegistryId:   target.RegistryId,
			RegistryName: target.RegistryName,
			Host:         target.Host,
			Username:     username,
			Password:     password,
		})
	}
	return credentials, nil
}

func decryptRegistryCredential(secretKey string, cred model.Credential) (string, string, error) {
	if secretKey == "" {
		return "", "", errors.New("credential secret key is not configured")
	}
	data, err := security.DecryptString(secretKey, cred.EncryptedData)
	if err != nil {
		return "", "", errors.New("decrypt registry credential failed")
	}
	username, password, ok := strings.Cut(data, ":")
	username = strings.TrimSpace(username)
	if !ok || username == "" || password == "" {
		return "", "", fmt.Errorf("%s credential must be username:token", model.CredentialTypeRegistry)
	}
	return username, password, nil
}
