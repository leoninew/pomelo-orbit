package orbit

import (
	"context"
	"strings"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerCoreTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_projects", "List Projects visible to the configured Orbit user.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projects, err := c.deps.Project.ListByMember(ctx, c.deps.ActorUserId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(projects))
		for _, project := range projects {
			items = append(items, projectOutput(project))
		}
		return map[string]any{"projects": items}, nil
	})

	addReadTool(reg, "orbit_select_project", "Select a member Project this MCP connection will use. Later project-level tools use this connection scope and do not take project_id.", func(ctx context.Context, input struct {
		ProjectId string `json:"project_id"`
	}) (map[string]any, error) {
		return c.selectProject(ctx, input.ProjectId)
	})

	addReadTool(reg, "orbit_get_current_project", "Return the Project, Environment, and Gateway currently selected for this MCP connection.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		return c.currentProjectSummary(ctx)
	})
}

type environmentSSHAccessToolInput struct {
	Host               string  `json:"host"`
	Port               int     `json:"port"`
	Username           string  `json:"username"`
	HostIdentityPolicy *string `json:"host_identity_policy,omitempty"`
}

func (i *environmentSSHAccessToolInput) toDTO() *environmentdto.SSHAccessInput {
	if i == nil {
		return nil
	}
	return &environmentdto.SSHAccessInput{
		Host:               i.Host,
		Port:               i.Port,
		Username:           i.Username,
		HostIdentityPolicy: i.HostIdentityPolicy,
	}
}

func (c *core) registerEnvironmentTools(reg toolRegistry) {
	addReadTool(reg, "orbit_get_project_environment", "Read the deployment Environment body, current Orbit node status, and all configured local/SSH accesses for the selected Project. Responses never include SSH private keys.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, environment, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"environment": environmentOutput(environment), "project_id": projectId}, nil
	})

	addWriteTool(reg, "orbit_update_project_environment", "Update the physical Environment platform (linux or windows) and workspace_root of the selected Project.", func(ctx context.Context, input struct {
		Platform      string `json:"platform"`
		WorkspaceRoot string `json:"workspace_root"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		environment, err := c.deps.Environment.UpdateEnvironmentForUser(ctx, c.deps.ActorUserId, projectId, environmentdto.UpdateEnvironmentInput{
			Platform:      input.Platform,
			WorkspaceRoot: input.WorkspaceRoot,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_project_environment", map[string]string{"project_id": projectId, "environment_id": environment.Id}, map[string]any{"environment": environmentOutput(environment)}), nil
	})

	addWriteTool(reg, "orbit_create_environment_access", "Create a new local or SSH access path for the selected Project's Environment. At most one local access is allowed per Environment; optionally activate it on the current Orbit node.", func(ctx context.Context, input struct {
		Name       string                         `json:"name"`
		TargetType string                         `json:"target_type"`
		SSH        *environmentSSHAccessToolInput `json:"ssh,omitempty"`
		Activate   *bool                          `json:"activate,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		environment, err := c.deps.Environment.CreateAccessForUser(ctx, c.deps.ActorUserId, projectId, environmentdto.CreateAccessInput{
			Name:       input.Name,
			TargetType: input.TargetType,
			SSH:        input.SSH.toDTO(),
			Activate:   input.Activate,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_environment_access", map[string]string{"project_id": projectId, "environment_id": environment.Id}, map[string]any{"environment": environmentOutput(environment)}), nil
	})

	addWriteTool(reg, "orbit_update_environment_access", "Update an existing Environment access path by access_id (name, SSH connection fields, or binding an unbound local access to the current Orbit node).", func(ctx context.Context, input struct {
		AccessId   string                         `json:"access_id"`
		Name       string                         `json:"name"`
		BindToNode *bool                          `json:"bind_to_node,omitempty"`
		SSH        *environmentSSHAccessToolInput `json:"ssh,omitempty"`
	}) (map[string]any, error) {
		accessId := strings.TrimSpace(input.AccessId)
		if accessId == "" {
			return nil, apperror.New(apperror.KindValidation, "access_id is required")
		}
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		bindToNode := input.BindToNode != nil && *input.BindToNode
		environment, err := c.deps.Environment.UpdateAccessForUser(ctx, c.deps.ActorUserId, projectId, accessId, environmentdto.UpdateAccessInput{
			Name:       input.Name,
			BindToNode: bindToNode,
			SSH:        input.SSH.toDTO(),
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_environment_access", map[string]string{"project_id": projectId, "environment_id": environment.Id, "access_id": accessId}, map[string]any{"environment": environmentOutput(environment)}), nil
	})

	addWriteTool(reg, "orbit_delete_environment_access", "Delete an Environment access path by access_id when no deployments or pipeline runs are active on it.", func(ctx context.Context, input struct {
		AccessId string `json:"access_id"`
	}) (map[string]any, error) {
		accessId := strings.TrimSpace(input.AccessId)
		if accessId == "" {
			return nil, apperror.New(apperror.KindValidation, "access_id is required")
		}
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		environment, err := c.deps.Environment.DeleteAccessForUser(ctx, c.deps.ActorUserId, projectId, accessId)
		if err != nil {
			return nil, err
		}
		return writeResult("delete_environment_access", map[string]string{"project_id": projectId, "environment_id": environment.Id, "access_id": accessId}, map[string]any{"environment": environmentOutput(environment)}), nil
	})

	addWriteTool(reg, "orbit_activate_environment_access", "Activate an Environment access path by access_id on the current Orbit node. Activating an unbound local access claims it for this node.", func(ctx context.Context, input struct {
		AccessId string `json:"access_id"`
	}) (map[string]any, error) {
		accessId := strings.TrimSpace(input.AccessId)
		if accessId == "" {
			return nil, apperror.New(apperror.KindValidation, "access_id is required")
		}
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		environment, err := c.deps.Environment.ActivateAccessForUser(ctx, c.deps.ActorUserId, projectId, accessId)
		if err != nil {
			return nil, err
		}
		return writeResult("activate_environment_access", map[string]string{"project_id": projectId, "environment_id": environment.Id, "access_id": accessId}, map[string]any{"environment": environmentOutput(environment)}), nil
	})

	addExternalWriteTool(reg, "orbit_probe_project_environment", "Probe Docker Compose prerequisites for an Environment access path (defaults to the active access on the current Orbit node when access_id is omitted). SSH also verifies key authentication and host-key pinning.", func(ctx context.Context, input struct {
		AccessId *string `json:"access_id,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		accessId := ""
		if input.AccessId != nil {
			accessId = strings.TrimSpace(*input.AccessId)
		}
		environment, err := c.deps.Environment.ProbeForUser(ctx, c.deps.ActorUserId, projectId, accessId)
		if err != nil {
			return nil, err
		}
		resourceIds := map[string]string{"project_id": projectId, "environment_id": environment.Id}
		if accessId != "" {
			resourceIds["access_id"] = accessId
		}
		return writeResult("probe_project_environment", resourceIds, map[string]any{"environment": environmentOutput(environment)}), nil
	})
}
