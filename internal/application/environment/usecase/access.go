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
	if nodeId == "" || len(projects) == 0 {
		return []environmentdto.ProjectSummary{}, nil
	}
	projectIds := make([]string, 0, len(projects))
	projectsById := make(map[string]model.Project, len(projects))
	for _, p := range projects {
		projectIds = append(projectIds, p.Id)
		projectsById[p.Id] = p
	}
	activeAccesses, err := s.environments.environments.ListActiveSSHEnvironmentAccessesByNodeAndProjects(ctx, nodeId, projectIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load active environment accesses", err)
	}
	result := make([]environmentdto.ProjectSummary, 0, len(activeAccesses))
	for _, item := range activeAccesses {
		p, ok := projectsById[item.ProjectId]
		if !ok {
			continue
		}
		result = append(result, environmentdto.ProjectSummary{
			Id:            p.Id,
			Name:          p.Name,
			Code:          p.Code,
			IsActive:      p.IsActive,
			NodeId:        nodeId,
			EnvironmentId: item.EnvironmentId,
			AccessId:      item.AccessId,
			AccessName:    item.AccessName,
			TargetType:    item.TargetType,
			Platform:      item.Platform,
			Host:          item.Host,
			Username:      item.Username,
			Port:          item.Port,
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
	return s.environments.activateAccess(ctx, env, access)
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
	p, target, err := s.target(ctx, actorId, code, accessIdOrName)
	if err != nil {
		return TerminalGrant{}, nil, err
	}
	return s.terminal.acquire(actorId, p.Id, target, strings.TrimSpace(accessIdOrName) == "")
}
