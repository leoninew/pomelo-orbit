package environmentsvc

import (
	"context"
	"errors"
	"sort"
	"strings"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type AccessService struct {
	environments Service
	projects     environmentport.ProjectAccessReader
	terminal     *TerminalService
}

func NewAccessService(environments Service, projects environmentport.ProjectAccessReader, terminal *TerminalService) *AccessService {
	return &AccessService{environments: environments, projects: projects, terminal: terminal}
}

func (s *AccessService) List(ctx context.Context, actorId string) ([]environmentdto.ProjectSummary, error) {
	projects, err := s.projects.ListProjectsByMember(ctx, actorId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list projects", err)
	}
	nodeId := s.environments.currentNodeId()
	result := make([]environmentdto.ProjectSummary, 0, len(projects))
	for _, p := range projects {
		env, err := s.environments.environments.EnvironmentByProject(ctx, p.Id)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
		}
		if nodeId == "" {
			continue
		}
		binding, err := s.environments.environments.EnvironmentNodeAccess(ctx, env.Id, nodeId)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load active environment access", err)
		}
		access, err := s.environments.environments.EnvironmentAccess(ctx, binding.AccessId)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load environment access", err)
		}
		if !access.IsSSH() {
			continue
		}
		result = append(result, environmentdto.ProjectSummary{
			Id:            p.Id,
			Name:          p.Name,
			Code:          p.Code,
			IsActive:      p.IsActive,
			NodeId:        nodeId,
			EnvironmentId: env.Id,
			AccessId:      access.Id,
			AccessName:    access.Name,
			TargetType:    access.TargetType,
			Platform:      env.Platform,
			Host:          access.SSH.Host,
			Username:      access.SSH.Username,
			Port:          access.SSH.Port,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Code < result[j].Code })
	return result, nil
}

func (s *AccessService) ListAccesses(ctx context.Context, actorId, code string) (environmentdto.View, error) {
	p, err := s.project(ctx, actorId, code)
	if err != nil {
		return environmentdto.View{}, err
	}
	return s.environments.EnvironmentForUser(ctx, actorId, p.Id)
}

func (s *AccessService) ActivateAccess(ctx context.Context, actorId, code, accessIdOrName string) (environmentdto.View, error) {
	p, err := s.project(ctx, actorId, code)
	if err != nil {
		return environmentdto.View{}, err
	}
	env, err := s.environments.environmentForProject(ctx, p.Id)
	if err != nil {
		return environmentdto.View{}, err
	}
	access, err := s.environments.findAccessByIdOrName(ctx, env.Id, accessIdOrName)
	if err != nil {
		return environmentdto.View{}, err
	}
	return s.environments.ActivateAccessForUser(ctx, actorId, p.Id, access.Id)
}

func (s *AccessService) project(ctx context.Context, actorId, code string) (model.Project, error) {
	if code == "" {
		return model.Project{}, apperror.New(apperror.KindValidation, "project_code is required")
	}
	p, err := s.projects.ProjectByCode(ctx, code)
	if errors.Is(err, repository.ErrNotFound) {
		return p, apperror.New(apperror.KindNotFound, "Project not found")
	}
	if err != nil {
		return p, apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.projects.IsProjectMember(ctx, p.Id, actorId)
	if err != nil {
		return p, apperror.Wrap(apperror.KindInternal, "Failed to check project membership", err)
	}
	if !member {
		return p, apperror.New(apperror.KindForbidden, "Not a project member")
	}
	return p, nil
}

func (s *AccessService) target(ctx context.Context, actorId, code, accessIdOrName string) (model.Project, environmentport.Target, error) {
	p, err := s.project(ctx, actorId, code)
	if err != nil {
		return p, environmentport.Target{}, err
	}
	target, err := s.environments.resolveConnectionTarget(ctx, p.Id, accessIdOrName)
	if apperror.IsKind(err, apperror.KindNotFound) && strings.TrimSpace(accessIdOrName) == "" {
		err = apperror.New(apperror.KindValidation, "Project environment is not configured")
	}
	if err == nil && !target.IsSSH() {
		err = apperror.New(apperror.KindValidation, "Project environment access must be SSH")
	}
	return p, target, err
}

func (s *AccessService) AcquireTerminal(ctx context.Context, actorId, code, accessIdOrName string) (TerminalGrant, func(), error) {
	p, _, err := s.target(ctx, actorId, code, accessIdOrName)
	if err != nil {
		return TerminalGrant{}, nil, err
	}
	grant, release, err := s.terminal.AcquireByAccess(ctx, actorId, p.Id, accessIdOrName)
	if err != nil {
		return grant, nil, err
	}
	if !grant.Target.IsSSH() {
		release()
		return TerminalGrant{}, nil, apperror.New(apperror.KindValidation, "Project environment access must be SSH")
	}
	return grant, release, nil
}
