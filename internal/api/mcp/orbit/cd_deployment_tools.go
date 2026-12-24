package orbit

import (
	"context"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
)

func (c *core) registerDeploymentTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_deployments", "List paginated Deployments in the selected Project.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id,omitempty"`
		Status        string `json:"status,omitempty"`
		Search        string `json:"search,omitempty"`
		DateFrom      string `json:"date_from,omitempty"`
		DateTo        string `json:"date_to,omitempty"`
		Page          int    `json:"page,omitempty"`
		PerPage       int    `json:"per_page,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		page, err := c.deps.Deployment.ListDeployments(ctx, c.actorUserId(), deploymentdto.DeploymentListInput{ProjectId: projectId, ApplicationId: input.ApplicationId, Status: input.Status, Search: input.Search, DateFrom: input.DateFrom, DateTo: input.DateTo, Page: input.Page, PerPage: input.PerPage})
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, deploymentOutput(item))
		}
		return map[string]any{"deployments": items, "page": page.Page, "per_page": page.PerPage, "total": page.Total}, nil
	})
	addWriteTool(reg, "orbit_cancel_deployment", "Cancel an active Deployment and return its resulting state.", func(ctx context.Context, input struct {
		DeploymentId string `json:"deployment_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		deployment, err := c.deps.Deployment.CancelDeployment(ctx, c.actorUserId(), projectId, input.DeploymentId)
		if err != nil {
			return nil, err
		}
		return writeResult("cancel_deployment", map[string]string{"deployment_id": deployment.Id}, map[string]any{"deployment": deploymentOutput(deployment)}), nil
	})
	addWriteTool(reg, "orbit_deploy", "Create an Orbit deployment with a confirmed full deployment directory and current Environment target revision. Optionally select a Version, pull_policy (missing by default, always, or never), and join_traefik_network (defaults to true; set false for Projects without a managed Gateway). Gateway uses its saved ACME profile. Directory changes do not migrate existing data.", func(ctx context.Context, input struct {
		ServiceId                 string  `json:"service_id"`
		DeploymentDirectory       string  `json:"deployment_directory"`
		EnvironmentTargetRevision int64   `json:"environment_target_revision"`
		VersionId                 *string `json:"version_id,omitempty"`
		ForceRecreate             bool    `json:"force_recreate,omitempty"`
		PullPolicy                *string `json:"pull_policy,omitempty"`
		JoinTraefikNetwork        *bool   `json:"join_traefik_network,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Deployment.DeployService(ctx, c.actorUserId(), projectId, input.ServiceId, deploymentdto.DeployServiceInput{VersionId: input.VersionId, DeploymentDirectory: input.DeploymentDirectory, EnvironmentTargetRevision: input.EnvironmentTargetRevision, ForceRecreate: input.ForceRecreate, PullPolicy: input.PullPolicy, JoinTraefikNetwork: input.JoinTraefikNetwork})
		if err != nil {
			return nil, err
		}
		deployment, err := c.deps.Deployment.DeploymentForUser(ctx, c.actorUserId(), projectId, result.DeploymentId)
		if err != nil {
			return nil, err
		}
		return writeResult("deploy_service", map[string]string{"service_id": input.ServiceId, "deployment_id": result.DeploymentId}, map[string]any{"warnings": result.Warnings, "deployment": deploymentOutput(deployment)}), nil
	})

	addWriteTool(reg, "orbit_stop", "Create an Orbit stop deployment, optionally requesting managed volume removal.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
		ServiceId     string `json:"service_id"`
		RemoveVolumes bool   `json:"remove_volumes,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		deploymentId, err := c.deps.Deployment.StopApplication(ctx, c.actorUserId(), projectId, input.ApplicationId, deploymentdto.ServiceTargetInput{ServiceId: input.ServiceId, RemoveVolumes: input.RemoveVolumes})
		if err != nil {
			return nil, err
		}
		deployment, err := c.deps.Deployment.DeploymentForUser(ctx, c.actorUserId(), projectId, deploymentId)
		if err != nil {
			return nil, err
		}
		return writeResult("stop_application", map[string]string{"application_id": input.ApplicationId, "service_id": input.ServiceId, "deployment_id": deploymentId}, map[string]any{"deployment": deploymentOutput(deployment)}), nil
	})

	addWriteTool(reg, "orbit_restart", "Create an Orbit restart deployment and immediately return its command summary.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
		ServiceId     string `json:"service_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		deploymentId, err := c.deps.Deployment.RestartApplication(ctx, c.actorUserId(), projectId, input.ApplicationId, deploymentdto.ServiceTargetInput{ServiceId: input.ServiceId})
		if err != nil {
			return nil, err
		}
		deployment, err := c.deps.Deployment.DeploymentForUser(ctx, c.actorUserId(), projectId, deploymentId)
		if err != nil {
			return nil, err
		}
		return writeResult("restart_application", map[string]string{"application_id": input.ApplicationId, "service_id": input.ServiceId, "deployment_id": deploymentId}, map[string]any{"deployment": deploymentOutput(deployment)}), nil
	})

	addReadTool(reg, "orbit_deployment_status", "Read the current Orbit Deployment state and command text.", func(ctx context.Context, input struct {
		DeploymentId string `json:"deployment_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		deployment, err := c.deps.Deployment.DeploymentForUser(ctx, c.actorUserId(), projectId, input.DeploymentId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"deployment": deploymentOutput(deployment)}, nil
	})

	addReadTool(reg, "orbit_deployment_logs", "Read Orbit worker logs for a Deployment from an incremental offset.", func(ctx context.Context, input struct {
		DeploymentId string `json:"deployment_id"`
		Offset       int    `json:"offset,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		logs, err := c.deps.Deployment.DeploymentLog(ctx, c.actorUserId(), projectId, input.DeploymentId, input.Offset)
		if err != nil {
			return nil, err
		}
		return map[string]any{"deployment_id": input.DeploymentId, "logs": deploymentLogsOutput(logs)}, nil
	})

	addReadTool(reg, "orbit_wait_deployment", "Wait only until an Orbit Deployment reaches a terminal state or the configured timeout. timeout_seconds defaults to 300 and accepts 1 to 1800.", func(ctx context.Context, input struct {
		DeploymentId   string `json:"deployment_id"`
		TimeoutSeconds *int32 `json:"timeout_seconds,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyEnvironment(ctx)
		if err != nil {
			return nil, err
		}
		var timeout *time.Duration
		if input.TimeoutSeconds != nil {
			value := time.Duration(*input.TimeoutSeconds) * time.Second
			timeout = &value
		}
		stopProgress := startWaitProgress(ctx, c.progressInterval)
		defer stopProgress()
		result, err := c.deps.Deployment.WaitDeployment(ctx, c.actorUserId(), projectId, input.DeploymentId, timeout)
		if err != nil {
			return nil, err
		}
		return map[string]any{"deployment_id": input.DeploymentId, "timed_out": result.TimedOut, "deployment": deploymentOutput(result.Deployment), "status": result.Deployment.Status}, nil
	})
}
