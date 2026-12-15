package environmentsvc

import (
	"context"
	"strings"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// PrepareSSHAccessForUser creates or reuses the managed SSH deployment key for
// one SSH access. It performs no remote I/O and runs inside the write UoW.
func (s Service) PrepareSSHAccessForUser(ctx context.Context, userId string, projectId string, accessId string) (environmentdto.SSHCommandView, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	access, err := s.accessForEnvironment(ctx, environment.Id, accessId)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	if !access.IsSSH() {
		return environmentdto.SSHCommandView{}, apperror.New(apperror.KindValidation, "SSH initialization command is only available for SSH accesses")
	}
	if err := validateEnvironmentAccess(access); err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	if !access.HasSSHCredentialBinding() {
		access.SSH.HostKeyFingerprint = ""
		access.Revision++
		if err := s.environments.UpdateEnvironmentAccess(ctx, access); err != nil {
			return environmentdto.SSHCommandView{}, apperror.Wrap(apperror.KindInternal, "Failed to update environment access", err)
		}
	}
	credential, err := s.ensureAccessCredential(ctx, access)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	view, err := s.viewWithTargetWarnings(ctx, environment)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	accessView := findAccessView(view, access.Id)
	return environmentdto.SSHCommandView{
		Environment:  view,
		Access:       accessView,
		PublicKey:    strings.TrimSpace(credential.PublicKey),
		KeyCreatedAt: credential.CreatedAt,
		SourceHost:   s.localDisplay.Host,
	}, nil
}

// PrepareSSHInitialization persists the submitted SSH initialization target and
// creates or reuses its SSH deployment key. Runs inside the HTTP write UoW.
func (s Service) PrepareSSHInitialization(ctx context.Context, userId string, projectId string, input environmentdto.InitializationInput) (environmentdto.SSHCommandView, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	if strings.TrimSpace(input.TargetType) != model.EnvironmentTargetTypeSSH || input.SSH == nil {
		return environmentdto.SSHCommandView{}, apperror.New(apperror.KindValidation, "SSH initialization command requires a complete SSH target")
	}
	environment, access, err := s.upsertInitialization(ctx, projectId, input)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	if !access.HasSSHCredentialBinding() {
		access.SSH.HostKeyFingerprint = ""
		access.Revision++
		if err := s.environments.UpdateEnvironmentAccess(ctx, access); err != nil {
			return environmentdto.SSHCommandView{}, apperror.Wrap(apperror.KindInternal, "Failed to update environment access", err)
		}
	}
	credential, err := s.ensureAccessCredential(ctx, access)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	view, err := s.viewWithTargetWarnings(ctx, environment)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	return environmentdto.SSHCommandView{
		Environment:  view,
		Access:       findAccessView(view, access.Id),
		PublicKey:    strings.TrimSpace(credential.PublicKey),
		KeyCreatedAt: credential.CreatedAt,
		SourceHost:   s.localDisplay.Host,
	}, nil
}

func findAccessView(view environmentdto.View, accessId string) environmentdto.AccessView {
	for _, access := range view.Accesses {
		if access.Id == accessId {
			return access
		}
	}
	return environmentdto.AccessView{}
}
