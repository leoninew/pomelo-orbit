package environmentsvc

import (
	"context"
	"errors"
	"strings"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	probeFailureDiagnostic           = "SSH connection, host key verification, key authentication, or Docker prerequisites failed."
	probeInitializationDiagnostic    = "Generate and run the SSH initialization command before probing this target."
	probeCredentialFailureDiagnostic = "The deployment SSH credential binding is invalid."
	probeUnavailableDiagnostic       = "SSH environment probing is not configured."
	localProbeFailureDiagnostic      = "Local Docker and Docker Compose prerequisites failed."
	localProbeUnavailableDiagnostic  = "Local environment probing is not configured."
)

type probeDiagnosticError interface {
	ProbeDiagnostic() string
}

// ProbeForUser verifies the specified access (or the current node's active
// access when accessId is empty) outside a request transaction.
func (s Service) ProbeForUser(ctx context.Context, userId string, projectId string, accessId string) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	if strings.TrimSpace(environment.WorkspaceRoot) == "" {
		return environmentdto.View{}, apperror.New(apperror.KindValidation, "Environment workspace_root must be configured before it can be probed")
	}

	var access model.EnvironmentAccess
	if strings.TrimSpace(accessId) == "" {
		access, err = s.activeAccessForEnvironment(ctx, environment.Id)
	} else {
		access, err = s.accessForEnvironment(ctx, environment.Id, accessId)
	}
	if err != nil {
		return environmentdto.View{}, err
	}
	if access.IsLocal() {
		nodeId := s.currentNodeId()
		if nodeId == "" || access.LocalNodeId == nil || *access.LocalNodeId != nodeId {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access must be bound to the current Orbit node before probing")
		}
	}

	statusValue, diagnostic, observedFingerprint := model.EnvironmentProbeStatusFailed, probeInitializationDiagnostic, ""
	if !access.IsSSH() || access.HasSSHCredentialBinding() {
		statusValue, diagnostic, observedFingerprint = s.probeOutcome(ctx, environment, access)
	}
	if access.IsSSH() && statusValue == model.EnvironmentProbeStatusSucceeded && strings.TrimSpace(access.SSH.HostKeyFingerprint) == "" {
		if !hostKeyFingerprintPattern.MatchString(observedFingerprint) {
			statusValue = model.EnvironmentProbeStatusFailed
			diagnostic = probeFailureDiagnostic
		} else {
			if err := s.recordAccessHostKey(ctx, access, observedFingerprint); err != nil {
				return environmentdto.View{}, err
			}
			access.SSH.HostKeyFingerprint = observedFingerprint
		}
	}

	probedAt := time.Now().UTC()
	recorded, err := s.environments.RecordAccessProbe(ctx, access.Id, access.Revision, statusValue, probedAt, diagnostic)
	if err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to record environment probe", err)
	}
	if !recorded {
		return environmentdto.View{}, apperror.New(apperror.KindConflict, "Environment access changed during probe; probe it again")
	}

	return s.viewWithTargetWarnings(ctx, environment)
}

func (s Service) recordAccessHostKey(ctx context.Context, access model.EnvironmentAccess, fingerprint string) error {
	if !access.IsSSH() || !hostKeyFingerprintPattern.MatchString(fingerprint) ||
		(access.SSH.HostKeyFingerprint != "" && access.SSH.HostKeyFingerprint != fingerprint) {
		return apperror.New(apperror.KindValidation, "SSH host key fingerprint mismatch")
	}
	recorded, err := s.environments.RecordAccessHostKey(ctx, access, fingerprint)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to record host key fingerprint", err)
	}
	if !recorded {
		return apperror.New(apperror.KindConflict, "Environment access changed while recording SSH host key")
	}
	return nil
}

func (s Service) probeOutcome(ctx context.Context, environment model.Environment, access model.EnvironmentAccess) (string, string, string) {
	if access.IsLocal() {
		if s.prober == nil {
			return model.EnvironmentProbeStatusFailed, localProbeUnavailableDiagnostic, ""
		}
		if err := s.prober.ProbeLocal(ctx, environment, access); err != nil {
			return model.EnvironmentProbeStatusFailed, localProbeDiagnostic(err), ""
		}
		return model.EnvironmentProbeStatusSucceeded, "Local Docker and Docker Compose prerequisites are ready.", ""
	}
	if !access.IsSSH() {
		return model.EnvironmentProbeStatusFailed, probeUnavailableDiagnostic, ""
	}
	credential, err := s.accessCredential(ctx, access.Id)
	if err != nil || !matchesAccessCredential(access, credential) {
		return model.EnvironmentProbeStatusFailed, probeCredentialFailureDiagnostic, ""
	}
	privateKey, err := decryptEnvironmentPrivateKey(s.secretKey, credential)
	if err != nil {
		return model.EnvironmentProbeStatusFailed, probeCredentialFailureDiagnostic, ""
	}
	if s.prober == nil {
		return model.EnvironmentProbeStatusFailed, probeUnavailableDiagnostic, ""
	}
	observedFingerprint, err := s.prober.Probe(ctx, environment, access, privateKey)
	if err != nil {
		s.logEnvironmentFailure("project environment probe failed", environment, access, err)
		return model.EnvironmentProbeStatusFailed, safeProbeDiagnostic(err), ""
	}
	return model.EnvironmentProbeStatusSucceeded, probeSuccessDiagnostic(environment.Platform), observedFingerprint
}

func localProbeDiagnostic(err error) string {
	if diagnostic, ok := err.(probeDiagnosticError); ok && strings.TrimSpace(diagnostic.ProbeDiagnostic()) != "" {
		return diagnostic.ProbeDiagnostic()
	}
	return localProbeFailureDiagnostic
}

func safeProbeDiagnostic(err error) string {
	var diagnosticError probeDiagnosticError
	if errors.As(err, &diagnosticError) {
		if diagnostic := strings.TrimSpace(diagnosticError.ProbeDiagnostic()); diagnostic != "" {
			return diagnostic
		}
	}
	return probeFailureDiagnostic
}

func probeSuccessDiagnostic(platform string) string {
	switch platform {
	case model.EnvironmentPlatformLinux:
		return "Linux SSH and Docker Compose prerequisites are ready."
	case model.EnvironmentPlatformWindows:
		return "Windows OpenSSH, WSL2, and Docker Desktop prerequisites are ready."
	default:
		return "SSH deployment prerequisites are ready."
	}
}

func (s Service) logEnvironmentFailure(message string, environment model.Environment, access model.EnvironmentAccess, err error, extra ...any) {
	if s.logger == nil {
		return
	}
	attributes := []any{
		"project_id", environment.ProjectId,
		"environment_id", environment.Id,
		"access_id", access.Id,
		"target_type", access.TargetType,
	}
	if access.SSH != nil {
		attributes = append(attributes,
			"ssh_host", access.SSH.Host,
			"ssh_port", access.SSH.Port,
			"ssh_username", access.SSH.Username,
		)
	}
	attributes = append(attributes, extra...)
	attributes = append(attributes, "error", err)
	s.logger.Error(message, attributes...)
}
