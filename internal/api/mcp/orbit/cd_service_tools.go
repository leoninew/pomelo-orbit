package orbit

import (
	"context"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerServiceTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_services", "List paginated Services in the selected Project.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id,omitempty"`
		Status        string `json:"status,omitempty"`
		Search        string `json:"search,omitempty"`
		Page          int    `json:"page,omitempty"`
		PerPage       int    `json:"per_page,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		page, err := c.deps.Service.ListServices(ctx, c.actorUserId(), servicedto.ServiceListInput{ProjectId: projectId, ApplicationId: input.ApplicationId, Status: input.Status, Search: input.Search, Page: input.Page, PerPage: input.PerPage})
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, serviceSummaryOutput(item.Service))
		}
		return map[string]any{"services": items, "page": page.Page, "per_page": page.PerPage, "total": page.Total}, nil
	})
	addReadTool(reg, "orbit_get_service", "Read a Service's saved configuration, environment and Components.", func(ctx context.Context, input struct {
		ServiceId string `json:"service_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		service, err := c.deps.Service.GetService(ctx, c.actorUserId(), projectId, input.ServiceId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"service": serviceOutput(service)}, nil
	})
	addWriteTool(reg, "orbit_delete_service", "Delete a stopped or faulted Service.", func(ctx context.Context, input struct {
		ServiceId string `json:"service_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Service.DeleteService(ctx, c.actorUserId(), projectId, input.ServiceId); err != nil {
			return nil, err
		}
		return writeResult("delete_service", map[string]string{"service_id": input.ServiceId}, nil), nil
	})
	addWriteTool(reg, "orbit_copy_service", "Copy the Service and its Application to another member Project using that target's confirmed directory and environment revision.", func(ctx context.Context, input struct {
		ServiceId                 string `json:"service_id"`
		TargetProjectId           string `json:"target_project_id"`
		CopyAllVersions           bool   `json:"copy_all_versions"`
		DeploymentDirectory       string `json:"deployment_directory"`
		EnvironmentTargetRevision int64  `json:"environment_target_revision"`
	}) (map[string]any, error) {
		if c.isScopeFixed() {
			return nil, apperror.NewWithCode(apperror.KindForbidden, codeProjectScopeFixed, "Project scope cannot be changed for this MCP connection")
		}
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		service, err := c.deps.ServiceCopy.Copy(ctx, c.actorUserId(), projectId, input.ServiceId, servicedto.ServiceCopyInput{TargetProjectId: input.TargetProjectId, CopyAllVersions: input.CopyAllVersions, DeploymentDirectory: input.DeploymentDirectory, EnvironmentTargetRevision: input.EnvironmentTargetRevision})
		if err != nil {
			return nil, err
		}
		return writeResult("copy_service", map[string]string{"source_service_id": input.ServiceId, "service_id": service.Id, "project_id": service.ProjectId, "application_id": service.ApplicationId}, map[string]any{"service": serviceSummaryOutput(service)}), nil
	})
	addReadTool(reg, "orbit_preview_service_status_check", "Observe the selected Project's containers and return differences and a confirmation token.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		preview, err := c.deps.ServiceStatusCheck.PreviewServiceStatusCheck(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(preview.Items))
		for _, item := range preview.Items {
			items = append(items, map[string]any{"service_id": item.ServiceId, "service_code": item.ServiceCode, "recorded_status": item.RecordedStatus, "observed_status": item.ObservedStatus})
		}
		return map[string]any{"token": preview.Token, "observed_at": formatTime(preview.ObservedAt), "items": items}, nil
	})
	addWriteTool(reg, "orbit_confirm_service_status_check", "Apply a reviewed status observation to one Service using the preview token.", func(ctx context.Context, input struct {
		ServiceId string `json:"service_id"`
		Token     string `json:"token"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		status, err := c.deps.ServiceStatusCheck.ConfirmServiceStatusCheck(ctx, c.actorUserId(), projectId, input.Token, input.ServiceId)
		if err != nil {
			return nil, err
		}
		return writeResult("confirm_service_status_check", map[string]string{"service_id": input.ServiceId}, map[string]any{"status": status}), nil
	})
	addReadTool(reg, "orbit_list_application_services", "List non-sensitive Service summaries for an Orbit Application.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		services, err := c.deps.Service.ListServicesByApplication(ctx, c.actorUserId(), projectId, input.ApplicationId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(services))
		for _, service := range services {
			items = append(items, map[string]any{"id": service.Id, "application_id": service.ApplicationId, "code": service.Code, "version_id": service.VersionId, "status": service.Status, "created_at": formatTime(service.CreatedAt), "updated_at": formatTime(service.UpdatedAt)})
		}
		return map[string]any{"application_id": input.ApplicationId, "services": items}, nil
	})

	addReadTool(reg, "orbit_preview_service", "Render a saved Service configuration without deploying it. Set join_traefik_network=false to render without attaching to the managed Gateway network.", func(ctx context.Context, input struct {
		ServiceId          string `json:"service_id"`
		JoinTraefikNetwork *bool  `json:"join_traefik_network,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		preview, err := c.deps.Deployment.PreviewService(ctx, c.actorUserId(), projectId, input.ServiceId, deploymentdto.PreviewComposeInput{JoinTraefikNetwork: input.JoinTraefikNetwork})
		if err != nil {
			return nil, err
		}
		return map[string]any{"service_id": input.ServiceId, "preview": preview}, nil
	})

	addReadTool(reg, "orbit_get_service_component", "Read a Service Component's complete sparse overlay and Version declaration before replacing the overlay. Optional mount values distinguish inheritance from explicit empty strings and false.", func(ctx context.Context, input struct {
		ServiceId   string `json:"service_id"`
		ComponentId string `json:"component_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		detail, err := c.deps.Service.GetServiceComponent(ctx, c.actorUserId(), projectId, input.ServiceId, input.ComponentId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"service_component": serviceComponentOutput(detail.ServiceComponent), "version_component": componentOutput(detail.VersionComponent)}, nil
	})
	addWriteTool(reg, "orbit_create_service", "Create a stopped Service whose Component overlays initially inherit the Version. The Service code is immutable after creation and must be unique within the selected Project.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
		VersionId     string `json:"version_id"`
		Code          string `json:"code"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		service, err := c.deps.Service.CreateService(ctx, c.actorUserId(), projectId, servicedto.ServiceCreateInput{ApplicationId: input.ApplicationId, VersionId: input.VersionId, Code: input.Code})
		if err != nil {
			return nil, err
		}
		return writeResult("create_service", map[string]string{"application_id": input.ApplicationId, "service_id": service.Service.Id}, map[string]any{"service": serviceOutput(service)}), nil
	})

	addWriteTool(reg, "orbit_update_service_component_overlay", "Replace the complete sparse overlay; first read orbit_get_service_component and preserve unrelated values. Omitted optional mount fields inherit; empty content and false are explicit overrides. Controlled-file content is limited to 256 KiB; read_only is not supported for controlled files. ignore_if_exists preserves an existing file and initializes a missing one. An empty entrypoint or command explicitly selects an empty argv.", func(ctx context.Context, input struct {
		ServiceId   string                              `json:"service_id"`
		ComponentId string                              `json:"component_id"`
		Overlay     serviceComponentOverlayUpdateFields `json:"overlay"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		component, err := c.deps.Service.UpdateServiceComponentOverlay(ctx, c.actorUserId(), projectId, input.ServiceId, input.ComponentId, serviceOverlayInput(input.Overlay))
		if err != nil {
			return nil, err
		}
		return writeResult("update_service_component_overlay", map[string]string{"service_id": input.ServiceId, "component_id": input.ComponentId}, map[string]any{"component": serviceComponentOutput(component)}), nil
	})

	// env is a top-level collection by design. This avoids the Python wrapper's
	// env: { env: [...] } shape while retaining the same application DTO.
	addWriteTool(reg, "orbit_update_service_env", "Replace the Service environment shared by declared Components and resolve their Version ${KEY} placeholders. Generate credentials securely once and keep them stable. Database bootstrap credentials apply only to an empty data volume, so changing a value here and redeploying does not rotate an initialized database credential; require an explicit in-place rotation or volume-reset decision.", func(ctx context.Context, input struct {
		ServiceId string             `json:"service_id"`
		Env       []serviceEnvFields `json:"env"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		service, err := c.deps.Service.UpdateServiceEnv(ctx, c.actorUserId(), projectId, input.ServiceId, serviceEnvInput(input.Env))
		if err != nil {
			return nil, err
		}
		return writeResult("update_service_env", map[string]string{"service_id": input.ServiceId}, map[string]any{"service": serviceOutput(service)}), nil
	})

	addWriteTool(reg, "orbit_update_service_basic", "Replace a Service's selected Version.", func(ctx context.Context, input struct {
		ServiceId string `json:"service_id"`
		VersionId string `json:"version_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		service, err := c.deps.Service.UpdateServiceBasic(ctx, c.actorUserId(), projectId, input.ServiceId, servicedto.ServiceBasicUpdateInput{VersionId: input.VersionId})
		if err != nil {
			return nil, err
		}
		return writeResult("update_service_basic", map[string]string{"service_id": input.ServiceId}, map[string]any{"service": serviceOutput(service)}), nil
	})
}
