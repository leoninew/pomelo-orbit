package environmentsvc

import (
	"context"
	"errors"
	"strings"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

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
		if err := s.validateLocalNodePlatform(platform); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
		if _, err := s.requireCurrentNodeId("configure a local environment"); err != nil {
			return model.Environment{}, model.EnvironmentAccess{}, err
		}
	case model.EnvironmentTargetTypeSSH:
		if input.SSH == nil {
			return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "SSH target is required when target_type is ssh")
		}
	default:
		return model.Environment{}, model.EnvironmentAccess{}, apperror.New(apperror.KindValidation, "Environment target_type must be local or ssh")
	}

	now := time.Now().UTC()
	var reloadedEnv model.Environment
	var reloadedAccess model.EnvironmentAccess
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		environment, err := s.environments.EnvironmentByProject(txCtx, project.Id)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
		}
		creatingEnv := errors.Is(err, repository.ErrNotFound)
		if creatingEnv {
			environment = model.Environment{
				Id: idutil.NewId(), ProjectId: project.Id, Code: project.Code,
				Platform: platform, WorkspaceRoot: workspaceRoot, TargetRevision: 1,
				CreatedAt: now, UpdatedAt: now,
			}
			if err := validateEnvironment(environment, false); err != nil {
				return err
			}
			if err := s.environments.CreateEnvironment(txCtx, environment); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to create project environment", err)
			}
		} else {
			previousEnv := environment
			environment.Platform = platform
			environment.WorkspaceRoot = workspaceRoot
			if err := validateEnvironment(environment, false); err != nil {
				return err
			}
			if previousEnv.Platform != environment.Platform || previousEnv.WorkspaceRoot != environment.WorkspaceRoot {
				environment.TargetRevision++
			}
			if err := s.environments.UpdateEnvironment(txCtx, environment); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to update project environment", err)
			}
		}

		existingAccesses, err := s.environments.ListEnvironmentAccesses(txCtx, environment.Id)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to list environment accesses", err)
		}
		var activeAccessId string
		if nodeId != "" {
			if binding, err := s.environments.EnvironmentNodeAccess(txCtx, environment.Id, nodeId); err == nil {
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
				return err
			}
			if hasDuplicateAccessName(existingAccesses, accessName, "") {
				return apperror.New(apperror.KindConflict, "Environment access name already exists")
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
				return err
			}
			if err := s.environments.CreateEnvironmentAccess(txCtx, access); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to create environment access", err)
			}
			targetAccess = &access
		} else {
			if accessName != "" {
				if err := validateAccessName(accessName); err != nil {
					return err
				}
				if hasDuplicateAccessName(existingAccesses, accessName, targetAccess.Id) {
					return apperror.New(apperror.KindConflict, "Environment access name already exists")
				}
				targetAccess.Name = accessName
			}
			if targetAccess.IsLocal() {
				if _, err := s.claimLocalAccess(environment.Platform, targetAccess, nodeId, apperror.KindConflict); err != nil {
					return err
				}
			} else {
				applySSHTargetUpdate(targetAccess, input.SSH)
			}
			if err := validateEnvironmentAccess(*targetAccess); err != nil {
				return err
			}
			if err := s.environments.UpdateEnvironmentAccess(txCtx, *targetAccess); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to update environment access", err)
			}
		}

		if nodeId != "" {
			if err := s.environments.SetEnvironmentNodeAccess(txCtx, model.EnvironmentNodeAccess{
				EnvironmentId: environment.Id, NodeId: nodeId, AccessId: targetAccess.Id, UpdatedAt: now,
			}); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
			}
		}
		reloadedEnv, err = s.environmentForProject(txCtx, project.Id)
		if err != nil {
			return err
		}
		reloadedAccess, err = s.accessForEnvironment(txCtx, reloadedEnv.Id, targetAccess.Id)
		return err
	}); err != nil {
		return model.Environment{}, model.EnvironmentAccess{}, err
	}
	return reloadedEnv, reloadedAccess, nil
}
