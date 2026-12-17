package deploymentsvc

import (
	"context"
	"fmt"
	"strings"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func resolveProjectTarget(ctx context.Context, resolver environmentport.TargetResolver, projectId string) (environmentport.Target, error) {
	if projectId == "" {
		return environmentport.Target{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if resolver == nil {
		return environmentport.Target{}, apperror.New(apperror.KindInternal, "deployment target resolver is not configured")
	}
	return resolver.ResolveProjectTarget(ctx, projectId)
}

func applyDeploymentTargetSnapshot(deployment *model.Deployment, target environmentport.Target, gateway *model.GatewayConfig) {
	environmentId := target.Environment.Id
	targetType := target.Access.TargetType
	targetRevision := target.Environment.TargetRevision
	accessId := target.Access.Id
	accessRevision := target.Access.Revision
	deployment.EnvironmentId = &environmentId
	deployment.EnvironmentTargetType = &targetType
	deployment.EnvironmentTargetRevision = &targetRevision
	deployment.EnvironmentAccessId = &accessId
	deployment.EnvironmentAccessRevision = &accessRevision
	deployment.SSHCredentialId = nil
	deployment.SSHCredentialRevision = nil
	if target.IsSSH() {
		credentialId := target.Access.SSH.CredentialId
		credentialRevision := target.Access.SSH.CredentialRevision
		deployment.SSHCredentialId = &credentialId
		deployment.SSHCredentialRevision = &credentialRevision
	}
	deployment.GatewayApplicationId = nil
	if gateway != nil {
		gatewayApplicationId := gateway.ApplicationId
		deployment.GatewayApplicationId = &gatewayApplicationId
	}
}

func verifyDeploymentTargetSnapshot(deployment model.Deployment, options deploymentdto.DeployOptionsJSON, target environmentport.Target) error {
	if deployment.EnvironmentId == nil || *deployment.EnvironmentId == "" ||
		deployment.EnvironmentTargetType == nil || strings.TrimSpace(*deployment.EnvironmentTargetType) == "" ||
		deployment.EnvironmentTargetRevision == nil || *deployment.EnvironmentTargetRevision < 1 ||
		deployment.EnvironmentAccessId == nil || *deployment.EnvironmentAccessId == "" ||
		deployment.EnvironmentAccessRevision == nil || *deployment.EnvironmentAccessRevision < 1 ||
		(*deployment.EnvironmentTargetType != model.EnvironmentTargetTypeLocal && *deployment.EnvironmentTargetType != model.EnvironmentTargetTypeSSH) {
		return fmt.Errorf("deployment %s is missing environment target snapshot", deployment.Id)
	}
	environment := target.Environment
	access := target.Access
	if *deployment.EnvironmentId != environment.Id ||
		*deployment.EnvironmentTargetRevision != environment.TargetRevision ||
		*deployment.EnvironmentAccessId != access.Id ||
		*deployment.EnvironmentTargetType != access.TargetType ||
		*deployment.EnvironmentAccessRevision != access.Revision ||
		(access.IsSSH() && (deployment.SSHCredentialId == nil || *deployment.SSHCredentialId == "" || deployment.SSHCredentialRevision == nil || *deployment.SSHCredentialRevision < 1 || *deployment.SSHCredentialId != access.SSH.CredentialId || *deployment.SSHCredentialRevision != access.SSH.CredentialRevision)) ||
		(access.IsLocal() && (deployment.SSHCredentialId != nil || deployment.SSHCredentialRevision != nil)) {
		return fmt.Errorf("project environment changed after deployment was queued; deploy again")
	}
	if deployment.GatewayApplicationId != nil && *deployment.GatewayApplicationId != "" &&
		(options.GatewayConfig == nil || options.GatewayConfig.ApplicationId != *deployment.GatewayApplicationId) {
		return fmt.Errorf("deployment %s has an inconsistent Gateway snapshot", deployment.Id)
	}
	return nil
}
