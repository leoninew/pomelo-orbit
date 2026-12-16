package environmentsvc

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var hostKeyFingerprintPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]+={0,2}$`)
var windowsWorkspacePattern = regexp.MustCompile(`^[A-Za-z]:\\`)

type environmentAccessTargetReader interface {
	EnvironmentAccessByTarget(ctx context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error)
}

type Service struct {
	environments           repository.EnvironmentStore
	projects               repository.ProjectReader
	environmentCredentials repository.EnvironmentCredentialStore
	secretKey              string
	prober                 environmentport.Prober
	localDisplay           environmentdto.LocalDisplaySnapshot
	logger                 *slog.Logger
}

func New(environments repository.EnvironmentStore, projects repository.ProjectReader, environmentCredentials repository.EnvironmentCredentialStore, secretKey string, prober environmentport.Prober, logger *slog.Logger) Service {
	return Service{
		environments: environments, projects: projects, environmentCredentials: environmentCredentials,
		secretKey: secretKey, prober: prober, logger: logger,
	}
}

func (s Service) WithLocalDisplay(snapshot environmentdto.LocalDisplaySnapshot) Service {
	snapshot.NodeId = strings.ToLower(strings.TrimSpace(snapshot.NodeId))
	s.localDisplay = snapshot
	return s
}

func (s Service) currentNodeId() string {
	return strings.ToLower(strings.TrimSpace(s.localDisplay.NodeId))
}

func (s Service) EnvironmentForUser(ctx context.Context, userId string, projectId string) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	item, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	return s.viewWithTargetWarnings(ctx, item)
}

func (s Service) UpdateEnvironmentForUser(ctx context.Context, userId string, projectId string, input environmentdto.UpdateEnvironmentInput) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	item, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	previous := item
	item.Platform = strings.TrimSpace(input.Platform)
	item.WorkspaceRoot = strings.TrimSpace(input.WorkspaceRoot)
	if err := validateEnvironment(item, false); err != nil {
		return environmentdto.View{}, err
	}
	if previous.Platform != item.Platform || previous.WorkspaceRoot != item.WorkspaceRoot {
		item.TargetRevision++
	}
	if err := s.environments.UpdateEnvironment(ctx, item); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to update project environment", err)
	}
	item, err = s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	return s.viewWithTargetWarnings(ctx, item)
}

func (s Service) CreateAccessForUser(ctx context.Context, userId string, projectId string, input environmentdto.CreateAccessInput) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	existing, err := s.environments.ListEnvironmentAccesses(ctx, environment.Id)
	if err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	name := strings.TrimSpace(input.Name)
	if err := validateAccessName(name); err != nil {
		return environmentdto.View{}, err
	}
	if hasDuplicateAccessName(existing, name, "") {
		return environmentdto.View{}, apperror.New(apperror.KindConflict, "Environment access name already exists")
	}
	now := time.Now().UTC()
	targetType := strings.TrimSpace(input.TargetType)
	access := model.EnvironmentAccess{
		Id:            idutil.NewId(),
		EnvironmentId: environment.Id,
		Name:          name,
		TargetType:    targetType,
		Revision:      1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	nodeId := s.currentNodeId()
	switch targetType {
	case model.EnvironmentTargetTypeLocal:
		if input.SSH != nil {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access must not include SSH settings")
		}
		if hasLocalAccess(existing) {
			return environmentdto.View{}, apperror.New(apperror.KindConflict, "Environment already has a local access")
		}
		if nodeId == "" {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "Current Orbit node_id is required to create a local access")
		}
		if s.localDisplay.Platform != "" && environment.Platform != s.localDisplay.Platform {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access requires the environment platform to match the current Orbit node platform")
		}
		access.LocalNodeId = &nodeId
	case model.EnvironmentTargetTypeSSH:
		if input.SSH == nil {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "SSH settings are required when target_type is ssh")
		}
		access.SSH = sshTargetFromInput(input.SSH)
	default:
		return environmentdto.View{}, apperror.New(apperror.KindValidation, "Environment access target_type must be local or ssh")
	}
	if err := validateEnvironmentAccess(access); err != nil {
		return environmentdto.View{}, err
	}
	if err := s.environments.CreateEnvironmentAccess(ctx, access); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to create environment access", err)
	}
	activate := true
	if input.Activate != nil {
		activate = *input.Activate
	}
	if activate && nodeId != "" {
		if err := s.environments.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{
			EnvironmentId: environment.Id, NodeId: nodeId, AccessId: access.Id, UpdatedAt: now,
		}); err != nil {
			return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
		}
	}
	return s.viewWithTargetWarnings(ctx, environment)
}

func (s Service) UpdateAccessForUser(ctx context.Context, userId string, projectId string, accessId string, input environmentdto.UpdateAccessInput) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	access, err := s.accessForEnvironment(ctx, environment.Id, accessId)
	if err != nil {
		return environmentdto.View{}, err
	}
	existing, err := s.environments.ListEnvironmentAccesses(ctx, environment.Id)
	if err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	previous := access
	name := strings.TrimSpace(input.Name)
	if err := validateAccessName(name); err != nil {
		return environmentdto.View{}, err
	}
	if hasDuplicateAccessName(existing, name, access.Id) {
		return environmentdto.View{}, apperror.New(apperror.KindConflict, "Environment access name already exists")
	}
	access.Name = name
	if access.IsLocal() {
		if input.SSH != nil {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "SSH settings are only valid for an ssh access")
		}
		if input.BindToNode {
			nodeId := s.currentNodeId()
			if nodeId == "" {
				return environmentdto.View{}, apperror.New(apperror.KindValidation, "Current Orbit node_id is required to bind a local access")
			}
			if access.LocalNodeId != nil && *access.LocalNodeId != nodeId {
				return environmentdto.View{}, apperror.New(apperror.KindConflict, "Local access is already bound to another Orbit node")
			}
			if s.localDisplay.Platform != "" && environment.Platform != s.localDisplay.Platform {
				return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access requires the environment platform to match the current Orbit node platform")
			}
			if access.LocalNodeId == nil {
				access.LocalNodeId = &nodeId
				access.Revision++
			}
		}
	} else if access.IsSSH() {
		if input.SSH != nil {
			credentialId, credentialRevision := access.SSH.CredentialId, access.SSH.CredentialRevision
			hostKeyFingerprint, hostIdentityPolicy := access.SSH.HostKeyFingerprint, access.SSH.HostIdentityPolicy
			access.SSH = sshTargetFromInput(input.SSH)
			access.SSH.CredentialId, access.SSH.CredentialRevision = credentialId, credentialRevision
			access.SSH.HostKeyFingerprint = hostKeyFingerprint
			if input.SSH.HostIdentityPolicy == nil {
				access.SSH.HostIdentityPolicy = hostIdentityPolicy
			}
			if accessIdentityChanged(previous, access) {
				access.SSH.HostKeyFingerprint = ""
				access.Revision++
			}
		}
	}
	if err := validateEnvironmentAccess(access); err != nil {
		return environmentdto.View{}, err
	}
	if err := s.environments.UpdateEnvironmentAccess(ctx, access); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to update environment access", err)
	}
	return s.viewWithTargetWarnings(ctx, environment)
}

func (s Service) DeleteAccessForUser(ctx context.Context, userId string, projectId string, accessId string) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	access, err := s.accessForEnvironment(ctx, environment.Id, accessId)
	if err != nil {
		return environmentdto.View{}, err
	}
	active, err := s.environments.HasActiveWorkForAccess(ctx, access.Id)
	if err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to check active work for environment access", err)
	}
	if active {
		return environmentdto.View{}, apperror.New(apperror.KindConflict, "Cannot delete environment access while deployments or pipeline runs are active")
	}
	if err := s.environments.DeleteEnvironmentNodeAccessByAccess(ctx, access.Id); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to remove environment node bindings", err)
	}
	if access.IsSSH() {
		if err := s.deleteAccessCredential(ctx, access.Id); err != nil {
			return environmentdto.View{}, err
		}
	}
	if err := s.environments.DeleteEnvironmentAccess(ctx, environment.Id, access.Id); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to delete environment access", err)
	}
	return s.viewWithTargetWarnings(ctx, environment)
}

func (s Service) ActivateAccessForUser(ctx context.Context, userId string, projectId string, accessId string) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, err := s.environmentForProject(ctx, projectId)
	if err != nil {
		return environmentdto.View{}, err
	}
	access, err := s.accessForEnvironment(ctx, environment.Id, accessId)
	if err != nil {
		return environmentdto.View{}, err
	}
	nodeId := s.currentNodeId()
	if nodeId == "" {
		return environmentdto.View{}, apperror.New(apperror.KindValidation, "Current Orbit node_id is required to activate an environment access")
	}
	if access.IsLocal() {
		if access.LocalNodeId == nil {
			if s.localDisplay.Platform != "" && environment.Platform != s.localDisplay.Platform {
				return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access requires the environment platform to match the current Orbit node platform")
			}
			access.LocalNodeId = &nodeId
			access.Revision++
			if err := s.environments.UpdateEnvironmentAccess(ctx, access); err != nil {
				return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to bind local environment access", err)
			}
		} else if *access.LocalNodeId != nodeId {
			return environmentdto.View{}, apperror.New(apperror.KindValidation, "Local access belongs to Orbit node "+*access.LocalNodeId+" and cannot be activated on "+nodeId)
		}
	}
	if err := s.environments.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{
		EnvironmentId: environment.Id, NodeId: nodeId, AccessId: access.Id, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
	}
	return s.viewWithTargetWarnings(ctx, environment)
}

// SaveInitialization creates or updates the Project Environment and its initial
// access during Wizard initialization, then activates it on the current node.
func (s Service) SaveInitialization(ctx context.Context, userId string, projectId string, input environmentdto.InitializationInput) (environmentdto.View, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return environmentdto.View{}, err
	}
	environment, _, err := s.upsertInitialization(ctx, projectId, input)
	if err != nil {
		return environmentdto.View{}, err
	}
	return s.viewWithTargetWarnings(ctx, environment)
}

func (s Service) upsertInitialization(ctx context.Context, projectId string, input environmentdto.InitializationInput) (model.Environment, model.EnvironmentAccess, error) {
	project, err := s.projects.Project(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	targetType := strings.TrimSpace(input.TargetType)
	platform := strings.TrimSpace(input.Platform)
	workspaceRoot := strings.TrimSpace(input.WorkspaceRoot)
	nodeId := s.currentNodeId()
	switch targetType {
	case model.EnvironmentTargetTypeLocal:
		if input.SSH != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "Local target must not include SSH settings")
		}
		if platform == "" {
			platform = s.localDisplay.Platform
		}
		if s.localDisplay.Platform != "" && platform != s.localDisplay.Platform {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "Environment local platform must match the control-plane platform")
		}
		if nodeId == "" {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "Current Orbit node_id is required for a local environment")
		}
	case model.EnvironmentTargetTypeSSH:
		if input.SSH == nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "SSH target is required when target_type is ssh")
		}
	default:
		return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "Environment target_type must be local or ssh")
	}

	now := time.Now().UTC()
	environment, err := s.environments.EnvironmentByProject(ctx, project.Id)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
	}
	creatingEnv := errors.Is(err, repository.ErrNotFound)
	if creatingEnv {
		environment = model.Environment{
			Id: idutil.NewId(), ProjectId: project.Id, Code: project.Code,
			Platform: platform, WorkspaceRoot: workspaceRoot, TargetRevision: 1,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := validateEnvironment(environment, false); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if err := s.environments.CreateEnvironment(ctx, environment); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to create project environment", err)
		}
	} else {
		previousEnv := environment
		environment.Platform = platform
		environment.WorkspaceRoot = workspaceRoot
		if err := validateEnvironment(environment, false); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if previousEnv.Platform != environment.Platform || previousEnv.WorkspaceRoot != environment.WorkspaceRoot {
			environment.TargetRevision++
		}
		if err := s.environments.UpdateEnvironment(ctx, environment); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to update project environment", err)
		}
	}

	existingAccesses, err := s.environments.ListEnvironmentAccesses(ctx, environment.Id)
	if err != nil {
		return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
	}
	var activeAccessId string
	if nodeId != "" {
		if binding, err := s.environments.EnvironmentNodeAccess(ctx, environment.Id, nodeId); err == nil {
			activeAccessId = binding.AccessId
		}
	}
	var targetAccess *model.EnvironmentAccess
	for index := range existingAccesses {
		if existingAccesses[index].Id == activeAccessId && existingAccesses[index].TargetType == targetType {
			candidate := existingAccesses[index]
			targetAccess = &candidate
			break
		}
	}
	if targetAccess == nil {
		for index := range existingAccesses {
			if existingAccesses[index].TargetType == targetType {
				candidate := existingAccesses[index]
				targetAccess = &candidate
				break
			}
		}
	}

	accessName := strings.TrimSpace(input.AccessName)
	if targetAccess == nil {
		if accessName == "" {
			accessName = defaultAccessName(targetType, existingAccesses)
		}
		if err := validateAccessName(accessName); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if hasDuplicateAccessName(existingAccesses, accessName, "") {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindConflict, "Environment access name already exists")
		}
		access := model.EnvironmentAccess{
			Id:            idutil.NewId(),
			EnvironmentId: environment.Id,
			Name:          accessName,
			TargetType:    targetType,
			Revision:      1,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if targetType == model.EnvironmentTargetTypeLocal {
			access.LocalNodeId = &nodeId
		} else {
			access.SSH = sshTargetFromInput(input.SSH)
		}
		if err := validateEnvironmentAccess(access); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if err := s.environments.CreateEnvironmentAccess(ctx, access); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to create environment access", err)
		}
		targetAccess = &access
	} else {
		previousAccess := *targetAccess
		if accessName != "" {
			if err := validateAccessName(accessName); err != nil {
				return model.Environment{}, model.EnvironmentAccess{}, err
			}
			if hasDuplicateAccessName(existingAccesses, accessName, targetAccess.Id) {
				return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindConflict, "Environment access name already exists")
			}
			targetAccess.Name = accessName
		}
		if targetAccess.IsLocal() {
			if targetAccess.LocalNodeId != nil && *targetAccess.LocalNodeId != nodeId {
				return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindConflict, "Local access is already bound to another Orbit node")
			}
			if targetAccess.LocalNodeId == nil {
				targetAccess.LocalNodeId = &nodeId
				targetAccess.Revision++
			}
		} else {
			credentialId, credentialRevision := targetAccess.SSH.CredentialId, targetAccess.SSH.CredentialRevision
			hostKeyFingerprint, hostIdentityPolicy := targetAccess.SSH.HostKeyFingerprint, targetAccess.SSH.HostIdentityPolicy
			targetAccess.SSH = sshTargetFromInput(input.SSH)
			targetAccess.SSH.CredentialId, targetAccess.SSH.CredentialRevision = credentialId, credentialRevision
			targetAccess.SSH.HostKeyFingerprint = hostKeyFingerprint
			if input.SSH.HostIdentityPolicy == nil {
				targetAccess.SSH.HostIdentityPolicy = hostIdentityPolicy
			}
			if accessIdentityChanged(previousAccess, *targetAccess) {
				targetAccess.SSH.HostKeyFingerprint = ""
				targetAccess.Revision++
			}
		}
		if err := validateEnvironmentAccess(*targetAccess); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if err := s.environments.UpdateEnvironmentAccess(ctx, *targetAccess); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to update environment access", err)
		}
	}

	if nodeId != "" {
		if err := s.environments.SetEnvironmentNodeAccess(ctx, model.EnvironmentNodeAccess{
			EnvironmentId: environment.Id, NodeId: nodeId, AccessId: targetAccess.Id, UpdatedAt: now,
		}); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
		}
	}
	reloadedEnv, err := s.environmentForProject(ctx, project.Id)
	if err != nil {
		return model.Environment{}, model.EnvironmentAccess{}, err
	}
	reloadedAccess, err := s.accessForEnvironment(ctx, reloadedEnv.Id, targetAccess.Id)
	if err != nil {
		return model.Environment{}, model.EnvironmentAccess{}, err
	}
	return reloadedEnv, reloadedAccess, nil
}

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
	if projectId == "" {
		return apperror.New(apperror.KindValidation, "project_id is required")
	}
	if _, err := s.projects.Project(ctx, projectId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.projects.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return nil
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

func defaultAccessName(targetType string, existing []model.EnvironmentAccess) string {
	base := "SSH"
	if targetType == model.EnvironmentTargetTypeLocal {
		base = "Local"
	}
	if !hasDuplicateAccessName(existing, base, "") {
		return base
	}
	for index := 2; ; index++ {
		candidate := base + " " + string(rune('0'+index))
		if index >= 10 {
			candidate = base + "-" + idutil.NewId()[:6]
		}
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
