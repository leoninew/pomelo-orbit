package environmentsvc

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	environments           repository.EnvironmentStore
	projects               repository.ProjectReader
	environmentCredentials repository.EnvironmentCredentialStore
	secretKey              string
	prober                 environmentport.Prober
	transaction            environmentport.TransactionRunner
	localDisplay           environmentdto.LocalDisplaySnapshot
	logger                 *slog.Logger
}

func New(environments repository.EnvironmentStore, projects repository.ProjectReader, environmentCredentials repository.EnvironmentCredentialStore, secretKey string, prober environmentport.Prober, logger *slog.Logger) Service {
	return Service{
		environments: environments, projects: projects, environmentCredentials: environmentCredentials,
		secretKey: secretKey, prober: prober, logger: logger,
	}
}

func (s Service) WithTransactionRunner(runner environmentport.TransactionRunner) Service {
	s.transaction = runner
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "environment transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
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
	item.UpdatedAt = time.Now().UTC()
	if err := s.environments.UpdateEnvironment(ctx, item); err != nil {
		return environmentdto.View{}, apperror.Wrap(apperror.KindInternal, "Failed to update project environment", err)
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
		boundNodeId, err := s.requireCurrentNodeId("create a local access")
		if err != nil {
			return environmentdto.View{}, err
		}
		if err := s.validateLocalNodePlatform(environment.Platform); err != nil {
			return environmentdto.View{}, err
		}
		access.LocalNodeId = &boundNodeId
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
	activate := true
	if input.Activate != nil {
		activate = *input.Activate
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.environments.CreateEnvironmentAccess(txCtx, access); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to create environment access", err)
		}
		if activate && nodeId != "" {
			if err := s.environments.SetEnvironmentNodeAccess(txCtx, model.EnvironmentNodeAccess{
				EnvironmentId: environment.Id, NodeId: nodeId, AccessId: access.Id, UpdatedAt: now,
			}); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
			}
		}
		return nil
	}); err != nil {
		return environmentdto.View{}, err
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
			nodeId, err := s.requireCurrentNodeId("bind a local access")
			if err != nil {
				return environmentdto.View{}, err
			}
			if _, err := s.claimLocalAccess(environment.Platform, &access, nodeId, apperror.KindConflict); err != nil {
				return environmentdto.View{}, err
			}
		}
	} else if access.IsSSH() {
		applySSHTargetUpdate(&access, input.SSH)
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
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		active, err := s.environments.HasActiveWorkForAccess(txCtx, access.Id)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to check active work for environment access", err)
		}
		if active {
			return apperror.New(apperror.KindConflict, "Cannot delete environment access while deployments or pipeline runs are active")
		}
		if err := s.environments.DeleteEnvironmentNodeAccessByAccess(txCtx, access.Id); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to remove environment node bindings", err)
		}
		if access.IsSSH() {
			if err := s.deleteAccessCredential(txCtx, access.Id); err != nil {
				return err
			}
		}
		if err := s.environments.DeleteEnvironmentAccess(txCtx, environment.Id, access.Id); err != nil {
			if errors.Is(err, repository.ErrReferenced) {
				return apperror.Wrap(apperror.KindConflict, "Cannot delete environment access because it is still referenced by other resources", err)
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to delete environment access", err)
		}
		return nil
	}); err != nil {
		return environmentdto.View{}, err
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
	return s.activateAccess(ctx, environment, access)
}

func (s Service) activateAccess(ctx context.Context, environment model.Environment, access model.EnvironmentAccess) (environmentdto.View, error) {
	nodeId, err := s.requireCurrentNodeId("activate an environment access")
	if err != nil {
		return environmentdto.View{}, err
	}
	var claimed bool
	if access.IsLocal() {
		var claimErr error
		claimed, claimErr = s.claimLocalAccess(environment.Platform, &access, nodeId, apperror.KindValidation)
		if claimErr != nil {
			return environmentdto.View{}, claimErr
		}
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if claimed {
			if err := s.environments.UpdateEnvironmentAccess(txCtx, access); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to bind local environment access", err)
			}
		}
		if err := s.environments.SetEnvironmentNodeAccess(txCtx, model.EnvironmentNodeAccess{
			EnvironmentId: environment.Id, NodeId: nodeId, AccessId: access.Id, UpdatedAt: time.Now().UTC(),
		}); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to activate environment access", err)
		}
		return nil
	}); err != nil {
		return environmentdto.View{}, err
	}
	return s.viewWithTargetWarnings(ctx, environment)
}
