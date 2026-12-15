package environmentsvc

import (
	"context"
	"errors"
	"strings"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type TargetResolver struct {
	environments           repository.EnvironmentStore
	environmentCredentials repository.EnvironmentCredentialStore
	secretKey              string
	nodeId                 string
}

func NewTargetResolver(environments repository.EnvironmentStore, environmentCredentials repository.EnvironmentCredentialStore, secretKey string, nodeId string) TargetResolver {
	return TargetResolver{
		environments:           environments,
		environmentCredentials: environmentCredentials,
		secretKey:              secretKey,
		nodeId:                 strings.ToLower(strings.TrimSpace(nodeId)),
	}
}

func (r TargetResolver) ResolveProjectTarget(ctx context.Context, projectId string) (environmentport.Target, error) {
	if projectId == "" {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "project_id is required for deployment target")
	}
	environment, err := r.environments.EnvironmentByProject(ctx, projectId)
	if errors.Is(err, repository.ErrNotFound) {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment is not configured")
	}
	if err != nil {
		return environmentport.Target{}, apperror.Wrap(apperror.KindInternal, "Failed to resolve project environment", err)
	}
	if r.nodeId == "" {
		return environmentport.Target{}, apperror.NewWithCode(apperror.KindValidation, "environment_access_not_selected", "No environment access is active on the current Orbit node")
	}
	binding, err := r.environments.EnvironmentNodeAccess(ctx, environment.Id, r.nodeId)
	if errors.Is(err, repository.ErrNotFound) {
		return environmentport.Target{}, apperror.NewWithCode(apperror.KindValidation, "environment_access_not_selected", "No environment access is active on the current Orbit node")
	}
	if err != nil {
		return environmentport.Target{}, apperror.Wrap(apperror.KindInternal, "Failed to resolve active environment access", err)
	}
	access, err := r.environments.EnvironmentAccess(ctx, binding.AccessId)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && access.EnvironmentId != environment.Id) {
		return environmentport.Target{}, apperror.NewWithCode(apperror.KindValidation, "environment_access_not_selected", "Active environment access is no longer available")
	}
	if err != nil {
		return environmentport.Target{}, apperror.Wrap(apperror.KindInternal, "Failed to load active environment access", err)
	}
	return r.buildTarget(ctx, environment, access)
}

func (r TargetResolver) ResolveProjectTargetByAccess(ctx context.Context, projectId string, accessId string) (environmentport.Target, error) {
	if projectId == "" || strings.TrimSpace(accessId) == "" {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "project_id and access_id are required")
	}
	environment, err := r.environments.EnvironmentByProject(ctx, projectId)
	if errors.Is(err, repository.ErrNotFound) {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment is not configured")
	}
	if err != nil {
		return environmentport.Target{}, apperror.Wrap(apperror.KindInternal, "Failed to resolve project environment", err)
	}
	access, err := r.environments.EnvironmentAccess(ctx, strings.TrimSpace(accessId))
	if errors.Is(err, repository.ErrNotFound) || (err == nil && access.EnvironmentId != environment.Id) {
		return environmentport.Target{}, apperror.New(apperror.KindNotFound, "Environment access not found")
	}
	if err != nil {
		return environmentport.Target{}, apperror.Wrap(apperror.KindInternal, "Failed to load environment access", err)
	}
	return r.buildTarget(ctx, environment, access)
}

func (r TargetResolver) buildTarget(ctx context.Context, environment model.Environment, access model.EnvironmentAccess) (environmentport.Target, error) {
	if strings.TrimSpace(environment.WorkspaceRoot) == "" {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment workspace_root must be configured before deployment")
	}
	if !validWorkspaceRoot(environment.Platform, environment.WorkspaceRoot) {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment workspace_root is invalid")
	}
	if access.IsLocal() {
		if r.nodeId == "" || access.LocalNodeId == nil || *access.LocalNodeId != r.nodeId {
			return environmentport.Target{}, apperror.New(apperror.KindValidation, "Local environment access is not bound to the current Orbit node")
		}
		return environmentport.Target{Environment: environment, Access: access}, nil
	}
	if !access.IsSSH() {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment access type is invalid")
	}
	if !access.HasHostKeyFingerprint() {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment SSH host key fingerprint is not pinned")
	}
	if r.environmentCredentials == nil {
		return environmentport.Target{}, apperror.New(apperror.KindInternal, "environment credential store is not configured")
	}
	credential, err := r.environmentCredentials.EnvironmentCredentialByAccess(ctx, access.Id)
	if err != nil || !matchesAccessCredential(access, credential) {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment deployment SSH credential binding is invalid")
	}
	privateKey, err := decryptEnvironmentPrivateKey(r.secretKey, credential)
	if err != nil {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "Project environment deployment SSH credential binding is invalid")
	}
	return environmentport.Target{Environment: environment, Access: access, PrivateKey: &privateKey}, nil
}
