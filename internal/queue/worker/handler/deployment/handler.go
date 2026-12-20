package deploymenthandler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/queue/dispatch"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
)

type ApplicationDeployer interface {
	ExecuteApplicationDeploy(ctx context.Context, projectId string, applicationId string, deploymentId string, forceRecreate bool, attempt int) error
	ExecuteApplicationRestart(ctx context.Context, projectId string, applicationId string, deploymentId string, attempt int) error
	ExecuteApplicationStop(ctx context.Context, projectId string, applicationId string, deploymentId string, removeVolumes bool, attempt int) error
}

type Handler struct {
	deployer  ApplicationDeployer
	operation string
}

func NewDeployHandler(deployer ApplicationDeployer) Handler {
	return Handler{deployer: deployer, operation: "deploy"}
}

func NewRestartHandler(deployer ApplicationDeployer) Handler {
	return Handler{deployer: deployer, operation: "restart"}
}

func NewStopHandler(deployer ApplicationDeployer) Handler {
	return Handler{deployer: deployer, operation: "stop"}
}

func (h Handler) Handle(ctx context.Context, item tasksvc.Task) error {
	switch h.operation {
	case "deploy":
		var payload dispatch.DeploymentDeployPayload
		if err := json.Unmarshal([]byte(item.PayloadJSON), &payload); err != nil {
			return fmt.Errorf("parse deployment task payload: %w", err)
		}
		projectId, applicationId, deploymentId, err := requireDeploymentTarget(payload.ProjectId, payload.ApplicationId, payload.DeploymentId)
		if err != nil {
			return err
		}
		return h.deployer.ExecuteApplicationDeploy(ctx, projectId, applicationId, deploymentId, payload.ForceRecreate, item.Attempts)
	case "restart":
		var payload dispatch.DeploymentRestartPayload
		if err := json.Unmarshal([]byte(item.PayloadJSON), &payload); err != nil {
			return fmt.Errorf("parse deployment task payload: %w", err)
		}
		projectId, applicationId, deploymentId, err := requireDeploymentTarget(payload.ProjectId, payload.ApplicationId, payload.DeploymentId)
		if err != nil {
			return err
		}
		return h.deployer.ExecuteApplicationRestart(ctx, projectId, applicationId, deploymentId, item.Attempts)
	case "stop":
		var payload dispatch.DeploymentStopPayload
		if err := json.Unmarshal([]byte(item.PayloadJSON), &payload); err != nil {
			return fmt.Errorf("parse deployment task payload: %w", err)
		}
		projectId, applicationId, deploymentId, err := requireDeploymentTarget(payload.ProjectId, payload.ApplicationId, payload.DeploymentId)
		if err != nil {
			return err
		}
		return h.deployer.ExecuteApplicationStop(ctx, projectId, applicationId, deploymentId, payload.RemoveVolumes, item.Attempts)
	default:
		return fmt.Errorf("unsupported deployment task operation: %s", h.operation)
	}
}

func requireDeploymentTarget(projectId string, applicationId string, deploymentId string) (string, string, string, error) {
	projectId = strings.TrimSpace(projectId)
	applicationId = strings.TrimSpace(applicationId)
	deploymentId = strings.TrimSpace(deploymentId)
	if projectId == "" || applicationId == "" || deploymentId == "" {
		return "", "", "", fmt.Errorf("project_id, application_id and deployment_id are required")
	}
	return projectId, applicationId, deploymentId, nil
}
