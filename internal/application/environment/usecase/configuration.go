package environmentsvc

import (
	"context"
	"errors"
	"strings"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// TargetDefinitionForUser returns the stored Environment and access
// configuration without probing or resolving a deployment target. Local
// node_id bindings are stripped on export.
func (s Service) TargetDefinitionForUser(ctx context.Context, userId string, projectId string) (environmentdto.TargetDefinition, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.TargetDefinition{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.TargetDefinition{}, err
	}
	return s.configurationFromEnvironment(ctx, environment)
}

// SaveTargetDefinitionForUser persists an already-known deployment target. It
// performs model validation but deliberately does not invoke the SSH probe.
func (s Service) SaveTargetDefinitionForUser(ctx context.Context, userId string, projectId string, input environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error) {
	return s.saveTargetDefinitionForUser(ctx, userId, projectId, input)
}

// SaveTargetDefinitionForHandover restores the package value. Imported local
// accesses land unbound (local_node_id = NULL) so the target host claims them explicitly.
func (s Service) SaveTargetDefinitionForHandover(ctx context.Context, userId string, projectId string, input environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error) {
	return s.saveTargetDefinitionForUser(ctx, userId, projectId, input)
}

type preparedAccessDefinition struct {
	access     model.EnvironmentAccess
	credential *model.EnvironmentCredential
}

func (s Service) saveTargetDefinitionForUser(ctx context.Context, userId string, projectId string, input environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.TargetDefinition{}, err
	}
	project, err := s.projects.Project(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return environmentdto.TargetDefinition{}, apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	if input.TargetRevision < 1 {
		return environmentdto.TargetDefinition{}, apperror.New(apperror.KindValidation, "Environment target_revision must be positive")
	}

	existing, err := s.environments.EnvironmentByProject(ctx, project.Id)
	creating := errors.Is(err, repository.ErrNotFound)
	if err != nil && !creating {
		return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
	}
	now := time.Now().UTC()
	environment := model.Environment{
		ProjectId:      project.Id,
		Code:           project.Code,
		Platform:       strings.TrimSpace(input.Platform),
		WorkspaceRoot:  strings.TrimSpace(input.WorkspaceRoot),
		TargetRevision: input.TargetRevision,
		UpdatedAt:      now,
	}
	if creating {
		environment.Id = idutil.NewId()
		environment.CreatedAt = now
	} else {
		environment.Id = existing.Id
		environment.CreatedAt = existing.CreatedAt
		environment.GatewayApplicationId = existing.GatewayApplicationId
	}
	if err := validateEnvironment(environment, false); err != nil {
		return environmentdto.TargetDefinition{}, err
	}

	prepared, err := s.prepareAccessDefinitions(environment.Id, input.Accesses, now)
	if err != nil {
		return environmentdto.TargetDefinition{}, err
	}

	if creating {
		if err := s.environments.CreateEnvironment(ctx, environment); err != nil {
			return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to create project environment", err)
		}
	} else {
		oldAccesses, err := s.environments.ListEnvironmentAccesses(ctx, environment.Id)
		if err != nil {
			return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to list existing environment accesses", err)
		}
		for _, old := range oldAccesses {
			if err := s.environments.DeleteEnvironmentNodeAccessByAccess(ctx, old.Id); err != nil {
				return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to clear environment node bindings", err)
			}
			if old.IsSSH() {
				if err := s.deleteAccessCredential(ctx, old.Id); err != nil {
					return environmentdto.TargetDefinition{}, err
				}
			}
			if err := s.environments.DeleteEnvironmentAccess(ctx, environment.Id, old.Id); err != nil {
				return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to remove existing environment access", err)
			}
		}
		if err := s.environments.UpdateEnvironment(ctx, environment); err != nil {
			return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to update project environment", err)
		}
	}

	for _, item := range prepared {
		if err := s.environments.CreateEnvironmentAccess(ctx, item.access); err != nil {
			return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to create environment access", err)
		}
		if item.credential != nil {
			if err := s.environmentCredentials.CreateEnvironmentCredential(ctx, *item.credential); err != nil {
				return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to create environment credential", err)
			}
		}
	}

	return s.TargetDefinitionForUser(ctx, userId, project.Id)
}

func (s Service) prepareAccessDefinitions(environmentId string, inputs []environmentdto.AccessDefinition, now time.Time) ([]preparedAccessDefinition, error) {
	seenNames := make(map[string]struct{}, len(inputs))
	localCount := 0
	prepared := make([]preparedAccessDefinition, 0, len(inputs))
	for _, input := range inputs {
		if input.Revision < 1 {
			return nil, apperror.New(apperror.KindValidation, "Environment access revision must be positive")
		}
		if err := validateAccessProbeState(input); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(input.Name)
		if err := validateAccessName(name); err != nil {
			return nil, err
		}
		if _, dup := seenNames[name]; dup {
			return nil, apperror.New(apperror.KindValidation, "Environment access names must be unique")
		}
		seenNames[name] = struct{}{}

		targetType := strings.TrimSpace(input.TargetType)
		access := model.EnvironmentAccess{
			Id:                  idutil.NewId(),
			EnvironmentId:       environmentId,
			Name:                name,
			TargetType:          targetType,
			LocalNodeId:         nil, // Always unbound on import/restore.
			Revision:            input.Revision,
			LastProbeRevision:   input.LastProbeRevision,
			LastProbeStatus:     input.LastProbeStatus,
			LastProbeAt:         input.LastProbeAt,
			LastProbeDiagnostic: input.LastProbeDiagnostic,
			CreatedAt:           now,
			UpdatedAt:           now,
		}
		var credential *model.EnvironmentCredential
		switch targetType {
		case model.EnvironmentTargetTypeLocal:
			if input.SSH != nil || input.Credential != nil {
				return nil, apperror.New(apperror.KindValidation, "Local access must not include SSH settings or credentials")
			}
			localCount++
			if localCount > 1 {
				return nil, apperror.New(apperror.KindValidation, "Environment may contain at most one local access")
			}
		case model.EnvironmentTargetTypeSSH:
			if input.SSH == nil {
				return nil, apperror.New(apperror.KindValidation, "SSH access settings are required")
			}
			var err error
			credential, err = s.configurationCredential(access.Id, input)
			if err != nil {
				return nil, err
			}
			policy := strings.TrimSpace(input.SSH.HostIdentityPolicy)
			if policy == "" {
				policy = model.EnvironmentHostIdentityPolicyNegotiated
			}
			sshTarget := &model.EnvironmentSSHTarget{
				Host:               strings.TrimSpace(input.SSH.Host),
				Port:               input.SSH.Port,
				Username:           strings.TrimSpace(input.SSH.Username),
				HostKeyFingerprint: strings.TrimSpace(input.SSH.HostKeyFingerprint),
				HostIdentityPolicy: policy,
			}
			if credential != nil {
				sshTarget.CredentialId = credential.Id
				sshTarget.CredentialRevision = credential.Revision
			}
			access.SSH = sshTarget
		default:
			return nil, apperror.New(apperror.KindValidation, "Environment access target_type must be local or ssh")
		}
		if err := validateEnvironmentAccess(access); err != nil {
			return nil, err
		}
		prepared = append(prepared, preparedAccessDefinition{access: access, credential: credential})
	}
	return prepared, nil
}

func (s Service) configurationFromEnvironment(ctx context.Context, environment model.Environment) (environmentdto.TargetDefinition, error) {
	accesses, err := s.environments.ListEnvironmentAccesses(ctx, environment.Id)
	if err != nil {
		return environmentdto.TargetDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	definitions := make([]environmentdto.AccessDefinition, 0, len(accesses))
	for _, access := range accesses {
		def := environmentdto.AccessDefinition{
			Name:                access.Name,
			TargetType:          access.TargetType,
			Revision:            access.Revision,
			LastProbeRevision:   access.LastProbeRevision,
			LastProbeStatus:     access.LastProbeStatus,
			LastProbeAt:         access.LastProbeAt,
			LastProbeDiagnostic: access.LastProbeDiagnostic,
		}
		if access.IsSSH() {
			def.SSH = &environmentdto.SSHDefinition{
				Host:               access.SSH.Host,
				Port:               access.SSH.Port,
				Username:           access.SSH.Username,
				CredentialRevision: access.SSH.CredentialRevision,
				HostKeyFingerprint: access.SSH.HostKeyFingerprint,
				HostIdentityPolicy: access.SSH.HostIdentityPolicy,
			}
			if access.HasSSHCredentialBinding() {
				credential, err := s.accessCredential(ctx, access.Id)
				if err != nil {
					return environmentdto.TargetDefinition{}, err
				}
				if !matchesAccessCredential(access, credential) {
					return environmentdto.TargetDefinition{}, apperror.New(apperror.KindValidation, "Project environment deployment SSH credential binding is invalid")
				}
				privateKey, err := decryptEnvironmentPrivateKey(s.secretKey, credential)
				if err != nil {
					return environmentdto.TargetDefinition{}, err
				}
				def.Credential = &environmentdto.SSHCredentialDefinition{
					PublicKey:  credential.PublicKey,
					PrivateKey: privateKey.PrivateKey,
					Revision:   credential.Revision,
				}
			}
		}
		definitions = append(definitions, def)
	}
	return environmentdto.TargetDefinition{
		Platform:       environment.Platform,
		WorkspaceRoot:  environment.WorkspaceRoot,
		TargetRevision: environment.TargetRevision,
		Accesses:       definitions,
	}, nil
}

func (s Service) configurationCredential(accessId string, input environmentdto.AccessDefinition) (*model.EnvironmentCredential, error) {
	if input.Credential == nil {
		if input.SSH.CredentialRevision != 0 {
			return nil, apperror.New(apperror.KindValidation, "SSH environment credential is required")
		}
		return nil, nil
	}
	if s.environmentCredentials == nil {
		return nil, apperror.New(apperror.KindInternal, "environment credential store is not configured")
	}
	if input.Credential.Revision < 1 || strings.TrimSpace(input.Credential.PublicKey) == "" || strings.TrimSpace(input.Credential.PrivateKey) == "" {
		return nil, apperror.New(apperror.KindValidation, "Environment SSH credential is invalid")
	}
	if input.SSH.CredentialRevision != input.Credential.Revision {
		return nil, apperror.New(apperror.KindValidation, "Environment SSH credential revision does not match its target binding")
	}
	if strings.TrimSpace(s.secretKey) == "" {
		return nil, apperror.New(apperror.KindInternal, "credential encryption key is not configured")
	}
	encrypted, err := security.EncryptString(s.secretKey, input.Credential.PrivateKey)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to encrypt deployment SSH private key", err)
	}
	return &model.EnvironmentCredential{
		Id:                  idutil.NewId(),
		AccessId:            accessId,
		PublicKey:           input.Credential.PublicKey,
		EncryptedPrivateKey: encrypted,
		Revision:            input.Credential.Revision,
		CreatedAt:           time.Now().UTC(),
	}, nil
}

func validateAccessProbeState(input environmentdto.AccessDefinition) error {
	if input.LastProbeRevision == nil {
		if input.LastProbeStatus != nil || input.LastProbeAt != nil || input.LastProbeDiagnostic != nil {
			return apperror.New(apperror.KindValidation, "Environment probe state is invalid")
		}
		return nil
	}
	if *input.LastProbeRevision < 1 || *input.LastProbeRevision > input.Revision || input.LastProbeStatus == nil || input.LastProbeAt == nil {
		return apperror.New(apperror.KindValidation, "Environment probe state is invalid")
	}
	if *input.LastProbeStatus != model.EnvironmentProbeStatusSucceeded && *input.LastProbeStatus != model.EnvironmentProbeStatusFailed {
		return apperror.New(apperror.KindValidation, "Environment probe status is invalid")
	}
	return nil
}
