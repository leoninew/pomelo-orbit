package orbit

import (
	"context"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (c *core) registerVersionComponentTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_delete_version_component", "Remove a Component from a draft Version.", func(ctx context.Context, input struct {
		VersionId   string `json:"version_id"`
		ComponentId string `json:"component_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Application.DeleteVersionComponent(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId); err != nil {
			return nil, err
		}
		return writeResult("delete_version_component", map[string]string{"version_id": input.VersionId, "component_id": input.ComponentId}, nil), nil
	})
	addWriteTool(reg, "orbit_create_version_component", "Add a Component with basic configuration to an unpublished Version. pull_policy and restart_policy are required and validated by the application.", func(ctx context.Context, input struct {
		VersionId string                 `json:"version_id"`
		Component versionComponentFields `json:"component"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.CreateVersionComponent(ctx, c.actorUserId(), projectId, input.VersionId, componentInput(input.Component))
		if err != nil {
			return nil, err
		}
		return writeResult("create_version_component", map[string]string{"version_id": input.VersionId, "component_id": component.Id}, map[string]any{"component": componentOutput(component)}), nil
	})

	addWriteTool(reg, "orbit_update_version_component_basic", "Replace a Component's basic configuration. Pass artifact_registry_id (empty string to clear) or artifact_id to bind a managed registry or accessible artifact.", func(ctx context.Context, input struct {
		VersionId          string  `json:"version_id"`
		ComponentId        string  `json:"component_id"`
		Name               string  `json:"name"`
		Image              string  `json:"image"`
		ArtifactRegistryId *string `json:"artifact_registry_id,omitempty"`
		ArtifactId         *string `json:"artifact_id,omitempty"`
		Command            string  `json:"command,omitempty"`
		Entrypoint         string  `json:"entrypoint,omitempty"`
		PullPolicy         string  `json:"pull_policy"`
		RestartPolicy      string  `json:"restart_policy"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		restartPolicy := input.RestartPolicy
		component, err := c.deps.Application.UpdateVersionComponentBasic(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentBasicUpdateInput{
			Name:               input.Name,
			Image:              input.Image,
			ArtifactRegistryId: input.ArtifactRegistryId,
			ArtifactId:         input.ArtifactId,
			Entrypoint:         input.Entrypoint,
			Command:            input.Command,
			PullPolicy:         input.PullPolicy,
			RestartPolicy:      &restartPolicy,
		})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_basic", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_identity", "Replace a Component's container user and supplementary groups. Omit user and use an empty group_add list to restore the image identity.", func(ctx context.Context, input struct {
		VersionId   string   `json:"version_id"`
		ComponentId string   `json:"component_id"`
		User        *string  `json:"user,omitempty"`
		GroupAdd    []string `json:"group_add"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentIdentity(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentIdentityUpdateInput{User: input.User, GroupAdd: input.GroupAdd})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_identity", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_runtime", "Replace a Component's health check.", func(ctx context.Context, input struct {
		VersionId   string                      `json:"version_id"`
		ComponentId string                      `json:"component_id"`
		Healthcheck *componentHealthcheckFields `json:"healthcheck,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentRuntime(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentRuntimeUpdateInput{Healthcheck: healthcheckInput(input.Healthcheck)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_runtime", input.VersionId, input.ComponentId, component), nil
	})

	// The following collection tools deliberately keep their collection at the
	// top level. Python's wrapper schema required mounts: { mounts: [...] };
	// this Go schema is mounts: [...], and the same applies to peer fields.
	addWriteTool(reg, "orbit_update_version_component_endpoints", "Replace a Component's declared endpoint collection. Each endpoint requires protocol=http|tcp|udp, container_port (1-65535), and mode=internal|local|host|gateway. UDP supports internal, local, and host. Use gateway only for an HTTP route exposed by the managed Gateway; use an internal TCP endpoint as a custom TCP Route target. Include bind_address, listen_port, entrypoint, or path_prefix only when that selected mode needs an override. This replaces the complete collection, so preserve unrelated endpoints from the preceding orbit_get_version read.", func(ctx context.Context, input struct {
		VersionId   string                    `json:"version_id"`
		ComponentId string                    `json:"component_id"`
		Endpoints   []componentEndpointFields `json:"endpoints"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentEndpoints(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentEndpointsUpdateInput{Endpoints: componentEndpointsInput(input.Endpoints)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_endpoints", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_env", "Replace a Component's environment collection. Use exact ${KEY} placeholders for values owned by the Service runtime configuration; set each concrete value with orbit_update_service_env instead of storing credentials in the Version.", func(ctx context.Context, input struct {
		VersionId   string               `json:"version_id"`
		ComponentId string               `json:"component_id"`
		Env         []componentEnvFields `json:"env"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentEnv(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentEnvUpdateInput{Env: componentEnvInput(input.Env)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_env", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_mounts", "Replace a Component's mount collection. Each item requires source_type, source, and target. Every non-named_volume source must be either an absolute path such as /etc/app/app.env or C:/etc/app/app.env, or an explicit relative path beginning with ./ such as ./config/app.env; a bare relative source such as config/app.env is invalid because Compose interprets it as a volume name. source_is_host_path=true is only for an absolute host directory/file. source_type=named_volume uses a bare volume name and no file options. source_type=controlled_file is a file mount, never a volume mount; source_is_host_path must be false, and it follows the same absolute-or-./ source rule. Content may be an empty string; mode is required as four-digit Unix octal such as 0644; content is at most 262144 bytes; ignore_if_exists is allowed only here. The source is rendered as provided. This replaces the complete collection, so preserve unrelated mounts from the preceding orbit_get_version read.", func(ctx context.Context, input struct {
		VersionId   string                 `json:"version_id"`
		ComponentId string                 `json:"component_id"`
		Mounts      []componentMountFields `json:"mounts"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentMounts(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentMountsUpdateInput{Mounts: componentMountsInput(input.Mounts)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_mounts", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_dependencies", "Replace a Component's dependency collection.", func(ctx context.Context, input struct {
		VersionId    string                      `json:"version_id"`
		ComponentId  string                      `json:"component_id"`
		Dependencies []componentDependencyFields `json:"dependencies"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentDependencies(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentDependenciesUpdateInput{Dependencies: componentDependenciesInput(input.Dependencies)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_dependencies", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_devices", "Replace a Component's device requests without changing resources, tmpfs, or ulimits.", func(ctx context.Context, input struct {
		VersionId   string                         `json:"version_id"`
		ComponentId string                         `json:"component_id"`
		Devices     []componentDeviceRequestFields `json:"devices"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentDevices(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentDevicesUpdateInput{Devices: devicesInput(input.Devices)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_devices", input.VersionId, input.ComponentId, component), nil
	})

	addWriteTool(reg, "orbit_update_version_component_advanced", "Replace a Component's resources, tmpfs, and ulimit settings.", func(ctx context.Context, input struct {
		VersionId   string                    `json:"version_id"`
		ComponentId string                    `json:"component_id"`
		Resources   *componentResourcesFields `json:"resources,omitempty"`
		Tmpfs       []componentTmpfsFields    `json:"tmpfs,omitempty"`
		Ulimits     []componentUlimitFields   `json:"ulimits,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Application.UpdateVersionComponentAdvanced(ctx, c.actorUserId(), projectId, input.VersionId, input.ComponentId, applicationdto.VersionComponentAdvancedUpdateInput{Resources: resourcesInput(input.Resources), Tmpfs: tmpfsInput(input.Tmpfs), Ulimits: ulimitsInput(input.Ulimits)})
		if err != nil {
			return nil, err
		}
		return componentWriteResult("update_version_component_advanced", input.VersionId, input.ComponentId, component), nil
	})
}

func componentWriteResult(operation, versionId, componentId string, component model.VersionComponent) map[string]any {
	return writeResult(operation, map[string]string{"version_id": versionId, "component_id": componentId}, map[string]any{"component": componentOutput(component)})
}
