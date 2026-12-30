package environmentsvc

import (
	"context"
	"errors"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var hostKeyFingerprintPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]+={0,2}$`)
var windowsWorkspacePattern = regexp.MustCompile(`^[A-Za-z]:\\`)

func (s Service) environmentForProject(ctx context.Context, projectId string) (model.Environment, error) {
	item, err := s.environments.EnvironmentByProject(ctx, projectId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Environment{}, apperror.New(apperror.KindNotFound, "Project environment not found")
	}
	if err != nil {
		return model.Environment{}, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
	}
	return item, nil
}

func (s Service) accessForEnvironment(ctx context.Context, environmentId string, accessId string) (model.EnvironmentAccess, error) {
	accessId = strings.TrimSpace(accessId)
	if accessId == "" {
		return model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "access_id is required")
	}
	item, err := s.environments.EnvironmentAccess(ctx, accessId)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && item.EnvironmentId != environmentId) {
		return model.EnvironmentAccess{}, apperror.New(apperror.KindNotFound, "Environment access not found")
	}
	if err != nil {
		return model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to load environment access", err)
	}
	return item, nil
}

func (s Service) activeAccessForEnvironment(ctx context.Context, environmentId string) (model.EnvironmentAccess, error) {
	nodeId := s.currentNodeId()
	if nodeId == "" {
		return model.EnvironmentAccess{}, apperror.NewWithCode(apperror.KindValidation, "environment_access_not_selected", "No environment access is active on the current Orbit node")
	}
	binding, err := s.environments.EnvironmentNodeAccess(ctx, environmentId, nodeId)
	if errors.Is(err, repository.ErrNotFound) {
		return model.EnvironmentAccess{}, apperror.NewWithCode(apperror.KindValidation, "environment_access_not_selected", "No environment access is active on the current Orbit node")
	}
	if err != nil {
		return model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to load active environment access", err)
	}
	return s.accessForEnvironment(ctx, environmentId, binding.AccessId)
}

func (s Service) findAccessByIdOrName(ctx context.Context, environmentId string, idOrName string) (model.EnvironmentAccess, error) {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "access identifier is required")
	}
	accesses, err := s.environments.ListEnvironmentAccesses(ctx, environmentId)
	if err != nil {
		return model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	for _, access := range accesses {
		if access.Id == idOrName {
			return access, nil
		}
	}
	for _, access := range accesses {
		if access.Name == idOrName {
			return access, nil
		}
	}
	return model.EnvironmentAccess{}, apperror.New(apperror.KindNotFound, "Environment access not found")
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	return projectaccess.EnsureMember(ctx, s.projects, projectId, userId)
}

func validateEnvironment(item model.Environment, allowEmptyWorkspace bool) error {
	if item.ProjectId == "" || item.Code == "" {
		return apperror.New(apperror.KindValidation, "Project environment identity is invalid")
	}
	if item.Platform != model.EnvironmentPlatformLinux && item.Platform != model.EnvironmentPlatformWindows {
		return apperror.New(apperror.KindValidation, "Environment platform must be linux or windows")
	}
	if item.WorkspaceRoot == "" && allowEmptyWorkspace {
		return nil
	}
	if !validWorkspaceRoot(item.Platform, item.WorkspaceRoot) {
		return apperror.New(apperror.KindValidation, "Environment workspace_root is invalid for its platform")
	}
	return nil
}

func validateAccessName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsAny(name, "\r\n") {
		return apperror.New(apperror.KindValidation, "Environment access name must be 1-100 characters without newlines")
	}
	return nil
}

func validateEnvironmentAccess(access model.EnvironmentAccess) error {
	if access.EnvironmentId == "" {
		return apperror.New(apperror.KindValidation, "Environment access identity is invalid")
	}
	if err := validateAccessName(access.Name); err != nil {
		return err
	}
	switch access.TargetType {
	case model.EnvironmentTargetTypeLocal:
		if access.SSH != nil {
			return apperror.New(apperror.KindValidation, "Local access must not include SSH settings")
		}
		if access.LocalNodeId != nil {
			normalized, err := model.NormalizeNodeId(*access.LocalNodeId)
			if err != nil || normalized == "" {
				return apperror.New(apperror.KindValidation, "Environment access local_node_id is invalid")
			}
		}
	case model.EnvironmentTargetTypeSSH:
		if access.SSH == nil {
			return apperror.New(apperror.KindValidation, "SSH access settings are required")
		}
		if access.LocalNodeId != nil {
			return apperror.New(apperror.KindValidation, "SSH access must not include local_node_id")
		}
		if access.SSH.Host == "" || strings.ContainsAny(access.SSH.Host, " \t\r\n") || access.SSH.Port < 1 || access.SSH.Port > 65535 || access.SSH.Username == "" || strings.ContainsAny(access.SSH.Username, "\r\n") {
			return apperror.New(apperror.KindValidation, "Environment SSH access target is invalid")
		}
		if !access.HasSSHCredentialBinding() && (access.SSH.CredentialId != "" || access.SSH.CredentialRevision != 0) {
			return apperror.New(apperror.KindValidation, "Environment SSH credential binding is invalid")
		}
		if access.SSH.HostKeyFingerprint != "" && !hostKeyFingerprintPattern.MatchString(access.SSH.HostKeyFingerprint) {
			return apperror.New(apperror.KindValidation, "Environment host_key_fingerprint must use SHA256 format")
		}
		if access.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyNegotiated && access.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable {
			return apperror.New(apperror.KindValidation, "Environment host_identity_policy must be negotiated or stable")
		}
	default:
		return apperror.New(apperror.KindValidation, "Environment access target_type must be local or ssh")
	}
	return nil
}

func hasLocalAccess(accesses []model.EnvironmentAccess) bool {
	for _, access := range accesses {
		if access.IsLocal() {
			return true
		}
	}
	return false
}

func hasDuplicateAccessName(accesses []model.EnvironmentAccess, name string, excludeId string) bool {
	for _, access := range accesses {
		if access.Id != excludeId && access.Name == name {
			return true
		}
	}
	return false
}

func (s Service) requireCurrentNodeId(action string) (string, error) {
	nodeId := s.currentNodeId()
	if nodeId == "" {
		return "", apperror.New(apperror.KindValidation, "Current Orbit node_id is required to "+action)
	}
	return nodeId, nil
}

func (s Service) validateLocalNodePlatform(platform string) error {
	if s.localDisplay.Platform != "" && platform != s.localDisplay.Platform {
		return apperror.New(apperror.KindValidation, "Local access requires the environment platform to match the current Orbit node platform")
	}
	return nil
}

func (s Service) claimLocalAccess(environmentPlatform string, access *model.EnvironmentAccess, nodeId string, ownershipErrKind apperror.Kind) (bool, error) {
	if access.LocalNodeId != nil {
		if *access.LocalNodeId != nodeId {
			if ownershipErrKind == apperror.KindValidation {
				return false, apperror.New(apperror.KindValidation, "Local access belongs to Orbit node "+*access.LocalNodeId+" and cannot be activated on "+nodeId)
			}
			return false, apperror.New(apperror.KindConflict, "Local access is already bound to another Orbit node")
		}
		return false, nil
	}
	if err := s.validateLocalNodePlatform(environmentPlatform); err != nil {
		return false, err
	}
	access.LocalNodeId = &nodeId
	access.Revision++
	return true, nil
}

func applySSHTargetUpdate(access *model.EnvironmentAccess, input *environmentdto.SSHAccessInput) {
	if input == nil || access.SSH == nil {
		return
	}
	previous := *access
	credentialId, credentialRevision := access.SSH.CredentialId, access.SSH.CredentialRevision
	hostKeyFingerprint, hostIdentityPolicy := access.SSH.HostKeyFingerprint, access.SSH.HostIdentityPolicy
	access.SSH = sshTargetFromInput(input)
	access.SSH.CredentialId, access.SSH.CredentialRevision = credentialId, credentialRevision
	access.SSH.HostKeyFingerprint = hostKeyFingerprint
	if input.HostIdentityPolicy == nil {
		access.SSH.HostIdentityPolicy = hostIdentityPolicy
	}
	if accessIdentityChanged(previous, *access) {
		access.SSH.HostKeyFingerprint = ""
		access.Revision++
	}
}

func defaultAccessName(targetType string, existing []model.EnvironmentAccess) string {
	base := "SSH"
	if targetType == model.EnvironmentTargetTypeLocal {
		base = "Local"
	}
	if !hasDuplicateAccessName(existing, base, "") {
		return base
	}
	for index := 2; ; index++ {
		candidate := base + " " + strconv.Itoa(index)
		if !hasDuplicateAccessName(existing, candidate, "") {
			return candidate
		}
	}
}

func sshTargetFromInput(input *environmentdto.SSHAccessInput) *model.EnvironmentSSHTarget {
	if input == nil {
		return nil
	}
	target := &model.EnvironmentSSHTarget{
		Host:               strings.TrimSpace(input.Host),
		Port:               input.Port,
		Username:           strings.TrimSpace(input.Username),
		HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated,
	}
	if input.HostIdentityPolicy != nil {
		target.HostIdentityPolicy = strings.TrimSpace(*input.HostIdentityPolicy)
	}
	return target
}

func validWorkspaceRoot(platform string, workspaceRoot string) bool {
	if workspaceRoot == "" || strings.ContainsAny(workspaceRoot, "\r\n") {
		return false
	}
	if workspaceRoot == "~" || strings.HasPrefix(workspaceRoot, "~/") {
		return true
	}
	switch platform {
	case model.EnvironmentPlatformLinux:
		return path.IsAbs(workspaceRoot)
	case model.EnvironmentPlatformWindows:
		return windowsWorkspacePattern.MatchString(workspaceRoot)
	default:
		return false
	}
}

func accessIdentityChanged(before, after model.EnvironmentAccess) bool {
	if before.TargetType != after.TargetType {
		return true
	}
	if before.SSH == nil || after.SSH == nil {
		return before.SSH != after.SSH
	}
	return before.SSH.HostIdentityPolicy != after.SSH.HostIdentityPolicy ||
		before.SSH.Host != after.SSH.Host ||
		before.SSH.Port != after.SSH.Port ||
		before.SSH.Username != after.SSH.Username ||
		before.SSH.CredentialId != after.SSH.CredentialId ||
		before.SSH.CredentialRevision != after.SSH.CredentialRevision
}
