package orbit

import (
	"context"
	"strings"
	"sync"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	codeProjectNotSelected = "project_not_selected"
	codeProjectNotReady    = "project_not_ready"
	codeProjectScopeFixed  = "project_scope_fixed"
)

type projectScope struct {
	mu    sync.Mutex
	id    string
	fixed bool
}

func (c *core) isScopeFixed() bool {
	c.scope.mu.Lock()
	defer c.scope.mu.Unlock()
	return c.scope.fixed
}

func (c *core) selectedProjectId() string {
	c.scope.mu.Lock()
	defer c.scope.mu.Unlock()
	return c.scope.id
}

func (c *core) currentProject(ctx context.Context) (model.Project, error) {
	c.scope.mu.Lock()
	id := c.scope.id
	c.scope.mu.Unlock()
	if id == "" {
		return model.Project{}, apperror.NewWithCode(apperror.KindValidation, codeProjectNotSelected, "No Project is selected for this MCP connection")
	}
	return c.deps.Project.LoadForUser(ctx, id, c.actorUserId())
}

func (c *core) currentProjectId(ctx context.Context) (string, error) {
	project, err := c.currentProject(ctx)
	return project.Id, err
}

func (c *core) selectProject(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperror.New(apperror.KindValidation, "project_id is required")
	}
	c.scope.mu.Lock()
	fixedElsewhere := c.scope.fixed && c.scope.id != id
	c.scope.mu.Unlock()
	if fixedElsewhere {
		return nil, apperror.NewWithCode(apperror.KindForbidden, codeProjectScopeFixed, "Project scope cannot be changed for this MCP connection")
	}
	project, err := c.deps.Project.LoadForUser(ctx, id, c.actorUserId())
	if err != nil {
		return nil, err
	}
	summary, err := c.projectSummary(ctx, project)
	if err != nil {
		return nil, err
	}
	c.scope.mu.Lock()
	c.scope.id = id
	c.scope.mu.Unlock()
	return summary, nil
}

func (c *core) currentProjectSummary(ctx context.Context) (map[string]any, error) {
	project, err := c.currentProject(ctx)
	if err != nil {
		return nil, err
	}
	return c.projectSummary(ctx, project)
}

func (c *core) projectSummary(ctx context.Context, project model.Project) (map[string]any, error) {
	summary := map[string]any{"project": projectOutput(project), "environment_ready": false, "gateway_ready": false}
	environment, err := c.deps.Environment.EnvironmentForUser(ctx, c.actorUserId(), project.Id)
	if apperror.IsKind(err, apperror.KindNotFound) {
		return summary, nil
	}
	if err != nil {
		return nil, err
	}
	hasActiveAccess := environment.ActiveAccessId != nil && strings.TrimSpace(*environment.ActiveAccessId) != ""
	summary["environment_ready"] = hasActiveAccess
	summary["current_node_id"] = environment.CurrentNodeId
	summary["active_access_id"] = environment.ActiveAccessId
	summary["environment"] = environmentOutput(environment)
	gateway, err := c.projectGateway(ctx, project.Id)
	if err != nil {
		return nil, err
	}
	if gateway != nil {
		summary["gateway"] = gatewayOutput(*gateway)
		if gateway.Service != nil {
			summary["gateway_ready"] = true
			summary["service"] = serviceSummaryOutput(*gateway.Service)
		}
	}
	return summary, nil
}

func (c *core) projectGateway(ctx context.Context, projectId string) (*gatewaydto.GatewayView, error) {
	page, err := c.deps.Gateway.ListGateways(ctx, c.actorUserId(), projectId, 1, 1, "")
	if err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, nil
	}
	return &page.Items[0], nil
}

func (c *core) requireReadyEnvironment(ctx context.Context) (string, environmentdto.View, error) {
	projectId, err := c.currentProjectId(ctx)
	if err != nil {
		return "", environmentdto.View{}, err
	}
	environment, err := c.deps.Environment.EnvironmentForUser(ctx, c.actorUserId(), projectId)
	if apperror.IsKind(err, apperror.KindNotFound) {
		return "", environmentdto.View{}, apperror.NewWithCode(apperror.KindValidation, codeProjectNotReady, "Project environment is not ready")
	}
	return projectId, environment, err
}

func (c *core) requireReadyGateway(ctx context.Context) (string, gatewaydto.GatewayView, error) {
	projectId, _, err := c.requireReadyEnvironment(ctx)
	if err != nil {
		return "", gatewaydto.GatewayView{}, err
	}
	gateway, err := c.projectGateway(ctx, projectId)
	if err != nil {
		return "", gatewaydto.GatewayView{}, err
	}
	if gateway == nil || gateway.Service == nil {
		return "", gatewaydto.GatewayView{}, apperror.NewWithCode(apperror.KindValidation, codeProjectNotReady, "Project gateway is not ready")
	}
	return projectId, *gateway, nil
}
