package orbit

import (
	"encoding/json"
	"strings"
	"time"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	"github.com/leoninew/pomelo-orbit/internal/common/commandline"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

func componentInput(input versionComponentFields) applicationdto.VersionComponentInput {
	return applicationdto.VersionComponentInput{
		Name:               input.Name,
		Image:              input.Image,
		ArtifactRegistryId: input.ArtifactRegistryId,
		ArtifactId:         input.ArtifactId,
		Command:            input.Command, Entrypoint: input.Entrypoint,
		PullPolicy:    input.PullPolicy,
		RestartPolicy: input.RestartPolicy, User: input.User, GroupAdd: input.GroupAdd, Env: componentEnvInput(input.Env), Endpoints: componentEndpointsInput(input.Endpoints),
		Mounts: componentMountsInput(input.Mounts), Dependencies: componentDependenciesInput(input.Dependencies),
		Healthcheck: healthcheckInput(input.Healthcheck), Resources: resourcesInput(input.Resources), Tmpfs: tmpfsInput(input.Tmpfs),
		Ulimits: ulimitsInput(input.Ulimits), Devices: devicesInput(input.Devices),
	}
}

func componentEnvInput(values []componentEnvFields) []model.VersionComponentEnv {
	result := make([]model.VersionComponentEnv, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentEnv{Key: value.Key, Value: value.Value})
	}
	return result
}

func componentEndpointsInput(values []componentEndpointFields) []model.VersionComponentEndpoint {
	result := make([]model.VersionComponentEndpoint, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentEndpoint{Protocol: value.Protocol, ContainerPort: value.ContainerPort, Mode: value.Mode, BindAddress: value.BindAddress, ListenPort: value.ListenPort, Entrypoint: value.Entrypoint, PathPrefix: value.PathPrefix})
	}
	return result
}

func componentMountsInput(values []componentMountFields) []model.VersionComponentMount {
	result := make([]model.VersionComponentMount, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentMount{SourceType: value.SourceType, Source: value.Source, Target: value.Target, ReadOnly: value.ReadOnly, SourceIsHostPath: value.SourceIsHostPath, Shared: value.Shared, Content: stringValue(value.Content), Mode: value.Mode, IgnoreIfExists: value.IgnoreIfExists})
	}
	return result
}

func componentDependenciesInput(values []componentDependencyFields) []model.VersionComponentDependency {
	result := make([]model.VersionComponentDependency, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentDependency{Name: value.Name, Condition: value.Condition})
	}
	return result
}

func healthcheckInput(value *componentHealthcheckFields) *applicationdto.VersionComponentHealthcheckInput {
	if value == nil {
		return nil
	}
	return &applicationdto.VersionComponentHealthcheckInput{TestMode: value.TestMode, Test: value.Test, Interval: value.Interval, Timeout: value.Timeout, Retries: value.Retries, StartPeriod: value.StartPeriod, StartInterval: value.StartInterval, Disabled: value.Disabled}
}

func resourcesInput(value *componentResourcesFields) *model.VersionComponentResources {
	if value == nil {
		return nil
	}
	return &model.VersionComponentResources{LimitCPUs: value.LimitCpus, LimitMemory: value.LimitMemory, ReservationCPUs: value.ReservationCpus, ReservationMemory: value.ReservationMemory}
}

func tmpfsInput(values []componentTmpfsFields) []model.VersionComponentTmpfs {
	result := make([]model.VersionComponentTmpfs, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentTmpfs{Target: value.Target, SizeBytes: value.SizeBytes, Mode: value.Mode})
	}
	return result
}

func ulimitsInput(values []componentUlimitFields) []model.VersionComponentUlimit {
	result := make([]model.VersionComponentUlimit, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentUlimit{Name: value.Name, Soft: value.Soft, Hard: value.Hard})
	}
	return result
}

func devicesInput(values []componentDeviceRequestFields) []model.VersionComponentDeviceRequest {
	result := make([]model.VersionComponentDeviceRequest, 0, len(values))
	for _, value := range values {
		result = append(result, model.VersionComponentDeviceRequest{Driver: value.Driver, Count: value.Count, Capabilities: append([]string(nil), value.Capabilities...)})
	}
	return result
}

func serviceOverlayInput(input serviceComponentOverlayUpdateFields) servicedto.ServiceComponentOverlayInput {
	result := servicedto.ServiceComponentOverlayInput{Entrypoint: input.Entrypoint, Command: input.Command, PullPolicy: input.PullPolicy, RestartPolicy: input.RestartPolicy, User: input.User, GroupAdd: serviceGroupAddInput(input.GroupAdd), Resources: serviceResourcesInput(input.Resources)}
	for _, value := range input.Env {
		result.Env = append(result.Env, model.ServiceComponentEnv{Key: value.Key, Value: value.Value, State: model.ServiceComponentOverlayState(value.State)})
	}
	for _, value := range input.Mounts {
		result.Mounts = append(result.Mounts, model.ServiceComponentMount{Target: value.Target, Source: value.Source, SourceIsHostPath: value.SourceIsHostPath, Content: value.Content, Mode: value.Mode, IgnoreIfExists: value.IgnoreIfExists, ReadOnly: value.ReadOnly, State: model.ServiceComponentOverlayState(value.State)})
	}
	for _, value := range input.Endpoints {
		result.Endpoints = append(result.Endpoints, model.ServiceComponentEndpoint{Protocol: value.Protocol, ContainerPort: value.ContainerPort, Mode: value.Mode, BindAddress: value.BindAddress, ListenPort: value.ListenPort, Entrypoint: value.Entrypoint, PathPrefix: value.PathPrefix, State: model.ServiceComponentOverlayState(value.State)})
	}
	return result
}

func serviceGroupAddInput(value *serviceComponentGroupAddFields) []string {
	if value == nil {
		return nil
	}
	return append([]string{}, value.Values...)
}

func serviceGroupAddOutput(values []string) any {
	if values == nil {
		return nil
	}
	return map[string]any{"values": append([]string{}, values...)}
}

func serviceResourcesInput(value *serviceComponentResourceOverlayFields) *model.ServiceComponentResources {
	if value == nil {
		return nil
	}
	return &model.ServiceComponentResources{LimitCPUs: value.LimitCpus, LimitMemory: value.LimitMemory, ReservationCPUs: value.ReservationCpus, ReservationMemory: value.ReservationMemory, State: model.ServiceComponentOverlayState(value.State)}
}

func serviceEnvInput(values []serviceEnvFields) servicedto.ServiceEnvUpdateInput {
	result := servicedto.ServiceEnvUpdateInput{Env: make([]model.ServiceEnv, 0, len(values))}
	for _, value := range values {
		result.Env = append(result.Env, model.ServiceEnv{Key: value.Key, Value: value.Value})
	}
	return result
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func applicationOutput(value model.Application) map[string]any {
	projectId := ""
	if value.ProjectId != nil {
		projectId = *value.ProjectId
	}
	return map[string]any{"id": value.Id, "project_id": projectId, "name": value.Name, "code": value.Code, "kind": value.Kind, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt)}
}

func projectOutput(value model.Project) map[string]any {
	return map[string]any{"id": value.Id, "name": value.Name, "code": value.Code, "is_active": value.IsActive, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt)}
}

func environmentOutput(value environmentdto.View) map[string]any {
	accesses := make([]map[string]any, 0, len(value.Accesses))
	for _, access := range value.Accesses {
		accesses = append(accesses, environmentAccessOutput(access))
	}
	return map[string]any{
		"id":                     value.Id,
		"project_id":             value.ProjectId,
		"code":                   value.Code,
		"platform":               value.Platform,
		"workspace_root":         value.WorkspaceRoot,
		"target_revision":        value.TargetRevision,
		"gateway_application_id": value.GatewayApplicationId,
		"current_node_id":        value.CurrentNodeId,
		"local_display": map[string]any{
			"node_id":  value.LocalDisplay.NodeId,
			"platform": value.LocalDisplay.Platform,
			"host":     value.LocalDisplay.Host,
			"username": value.LocalDisplay.Username,
		},
		"active_access_id": value.ActiveAccessId,
		"accesses":         accesses,
		"created_at":       formatTime(value.CreatedAt),
		"updated_at":       formatTime(value.UpdatedAt),
	}
}

func environmentAccessOutput(access environmentdto.AccessView) map[string]any {
	item := map[string]any{
		"id":                    access.Id,
		"environment_id":        access.EnvironmentId,
		"name":                  access.Name,
		"target_type":           access.TargetType,
		"local_node_id":         access.LocalNodeId,
		"target_may_be_shared":  access.TargetMayBeShared,
		"is_active_on_node":     access.IsActiveOnNode,
		"can_activate_on_node":  access.CanActivateOnNode,
		"needs_local_claim":     access.NeedsLocalClaim,
		"revision":              access.Revision,
		"last_probe_revision":   access.LastProbeRevision,
		"last_probe_status":     access.LastProbeStatus,
		"last_probe_at":         formatTimePointer(access.LastProbeAt),
		"last_probe_diagnostic": access.LastProbeDiagnostic,
		"created_at":            formatTime(access.CreatedAt),
		"updated_at":            formatTime(access.UpdatedAt),
	}
	if access.SSH != nil {
		item["ssh"] = map[string]any{
			"host":                 access.SSH.Host,
			"port":                 access.SSH.Port,
			"username":             access.SSH.Username,
			"has_credential":       access.SSH.HasCredential,
			"host_key_fingerprint": access.SSH.HostKeyFingerprint,
			"host_identity_policy": access.SSH.HostIdentityPolicy,
		}
	}
	return item
}

func versionOutput(value applicationdto.VersionView) map[string]any {
	components := make([]map[string]any, 0, len(value.Components))
	for _, component := range value.Components {
		components = append(components, componentOutput(component))
	}
	version := value.Version
	result := map[string]any{"id": version.Id, "application_id": version.ApplicationId, "label": version.Label, "status": version.Status, "component_summary": version.ComponentSummary, "components": components, "created_at": formatTime(version.CreatedAt), "updated_at": formatTime(version.UpdatedAt)}
	if version.CreatedFromVersionId != nil {
		result["created_from_version_id"] = *version.CreatedFromVersionId
	}
	if version.Note != nil {
		result["note"] = *version.Note
	}
	return result
}

func componentOutput(value model.VersionComponent) map[string]any {
	env := make([]map[string]any, 0, len(value.Env))
	for _, item := range value.Env {
		env = append(env, map[string]any{"key": item.Key, "value": item.Value})
	}
	endpoints := make([]map[string]any, 0, len(value.Endpoints))
	for _, item := range value.Endpoints {
		endpoints = append(endpoints, endpointOutput(item))
	}
	mounts := make([]map[string]any, 0, len(value.Mounts))
	for _, item := range value.Mounts {
		mounts = append(mounts, map[string]any{"source_type": item.SourceType, "source": item.Source, "target": item.Target, "read_only": item.ReadOnly, "source_is_host_path": item.SourceIsHostPath, "shared": item.Shared, "content": item.Content, "mode": item.Mode, "ignore_if_exists": item.IgnoreIfExists})
	}
	dependencies := make([]map[string]any, 0, len(value.Dependencies))
	for _, item := range value.Dependencies {
		dependencies = append(dependencies, map[string]any{"name": item.Name, "condition": item.Condition})
	}
	tmpfs := make([]map[string]any, 0, len(value.Tmpfs))
	for _, item := range value.Tmpfs {
		tmpfs = append(tmpfs, map[string]any{"target": item.Target, "size_bytes": item.SizeBytes, "mode": item.Mode})
	}
	ulimits := make([]map[string]any, 0, len(value.Ulimits))
	for _, item := range value.Ulimits {
		ulimits = append(ulimits, map[string]any{"name": item.Name, "soft": item.Soft, "hard": item.Hard})
	}
	devices := make([]map[string]any, 0, len(value.Devices))
	for _, item := range value.Devices {
		devices = append(devices, map[string]any{"driver": item.Driver, "count": item.Count, "capabilities": item.Capabilities})
	}
	result := map[string]any{
		"id": value.Id, "version_id": value.VersionId, "name": value.Name, "image": value.Image,
		"artifact_registry_id": value.ArtifactRegistryId, "artifact_registry_name": value.ArtifactRegistryName,
		"artifact_registry_host": value.ArtifactRegistryHost, "artifact_registry_namespace": value.ArtifactRegistryNamespace,
		"entrypoint": commandline.Format(value.Entrypoint), "command": commandline.Format(value.Command), "env": env, "endpoints": endpoints, "mounts": mounts, "dependencies": dependencies, "pull_policy": value.PullPolicy, "restart_policy": value.RestartPolicy, "user": value.User, "group_add": value.GroupAdd, "tmpfs": tmpfs, "ulimits": ulimits, "devices": devices, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt),
	}
	if value.Healthcheck != nil {
		result["healthcheck"] = healthcheckOutput(*value.Healthcheck)
	}
	if value.Resources != nil {
		result["resources"] = resourcesOutput(*value.Resources)
	}
	if value.Artifact != nil {
		result["artifact"] = map[string]any{"artifact_id": value.Artifact.ArtifactId, "artifact_name": value.Artifact.ArtifactName, "image_ref": value.Artifact.ImageRef, "local_image_sha256": value.Artifact.LocalImageSha256, "source_commit_sha": value.Artifact.SourceCommitSha}
	}
	return result
}

func endpointOutput(value model.VersionComponentEndpoint) map[string]any {
	return map[string]any{"protocol": value.Protocol, "container_port": value.ContainerPort, "mode": value.Mode, "bind_address": value.BindAddress, "listen_port": value.ListenPort, "entrypoint": value.Entrypoint, "path_prefix": value.PathPrefix}
}

func healthcheckOutput(value model.VersionComponentHealthcheck) map[string]any {
	return map[string]any{"test_mode": value.TestMode, "test": value.Test, "interval": value.Interval, "timeout": value.Timeout, "retries": value.Retries, "start_period": value.StartPeriod, "start_interval": value.StartInterval, "disabled": value.Disabled}
}

func resourcesOutput(value model.VersionComponentResources) map[string]any {
	return map[string]any{"limit_cpus": value.LimitCPUs, "limit_memory": value.LimitMemory, "reservation_cpus": value.ReservationCPUs, "reservation_memory": value.ReservationMemory}
}

func serviceOutput(value servicedto.ServiceView) map[string]any {
	env := make([]map[string]any, 0, len(value.Env))
	for _, item := range value.Env {
		env = append(env, map[string]any{"key": item.Key, "value": item.Value})
	}
	components := make([]map[string]any, 0, len(value.Components))
	for _, item := range value.Components {
		components = append(components, serviceComponentOutput(item))
	}
	return map[string]any{"deployment_directory": value.Service.DeploymentDirectory, "directory_target_revision": value.Service.DirectoryTargetRevision, "runtime_directory": value.Service.RuntimeDirectory, "runtime_target_revision": value.Service.RuntimeTargetRevision, "id": value.Service.Id, "application_id": value.Service.ApplicationId, "code": value.Service.Code, "version_id": value.Service.VersionId, "status": value.Service.Status, "application_name": value.ApplicationName, "application_code": value.ApplicationCode, "application_kind": value.ApplicationKind, "version_label": value.VersionLabel, "pending_deploy": value.PendingDeploy, "effective_plan_hash": value.EffectivePlanHash, "env": env, "components": components, "created_at": formatTime(value.Service.CreatedAt), "updated_at": formatTime(value.Service.UpdatedAt)}
}

func serviceComponentOutput(value model.ServiceComponent) map[string]any {
	env := make([]map[string]any, 0, len(value.Env))
	for _, item := range value.Env {
		env = append(env, map[string]any{"key": item.Key, "value": item.Value, "state": item.State})
	}
	mounts := make([]map[string]any, 0, len(value.Mounts))
	for _, item := range value.Mounts {
		mounts = append(mounts, map[string]any{"target": item.Target, "source": item.Source, "source_is_host_path": item.SourceIsHostPath, "content": item.Content, "mode": item.Mode, "ignore_if_exists": item.IgnoreIfExists, "read_only": item.ReadOnly, "state": item.State})
	}
	endpoints := make([]map[string]any, 0, len(value.Endpoints))
	for _, item := range value.Endpoints {
		endpoints = append(endpoints, map[string]any{"protocol": item.Protocol, "container_port": item.ContainerPort, "mode": item.Mode, "bind_address": item.BindAddress, "listen_port": item.ListenPort, "entrypoint": item.Entrypoint, "path_prefix": item.PathPrefix, "state": item.State})
	}
	var resources any
	if item := value.Resources; item != nil {
		resources = map[string]any{"limit_cpus": item.LimitCPUs, "limit_memory": item.LimitMemory, "reservation_cpus": item.ReservationCPUs, "reservation_memory": item.ReservationMemory, "state": item.State}
	}
	return map[string]any{"id": value.Id, "service_id": value.ServiceId, "source_version_component_id": value.SourceVersionComponentId, "component_name": value.ComponentName, "entrypoint": optionalCommandOutput(value.Entrypoint), "command": optionalCommandOutput(value.Command), "pull_policy": value.PullPolicy, "restart_policy": value.RestartPolicy, "user": value.User, "group_add": serviceGroupAddOutput(value.GroupAdd), "env": env, "mounts": mounts, "resources": resources, "endpoints": endpoints, "status": value.Status, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt)}
}

func optionalCommandOutput(value []string) any {
	if value == nil {
		return nil
	}
	return commandline.Format(value)
}

func deploymentOutput(value model.Deployment) map[string]any {
	result := map[string]any{"working_directory": value.WorkingDirectory, "id": value.Id, "project_id": value.ProjectId, "application_id": value.ApplicationId, "application_name": value.ApplicationName, "operation_type": value.OperationType, "trigger_type": value.TriggerType, "command_text": value.CommandText, "status": value.Status, "started_at": formatTime(value.StartedAt), "log_text": value.LogText, "error_message": value.ErrorMessage, "is_rollback": value.IsRollback, "rollback_from_deployment_id": value.RollbackFromDeploymentId, "version_id": value.VersionId, "service_id": value.ServiceId, "options_json": sanitizeDeploymentOptionsJSON(value.OptionsJSON)}
	if value.FinishedAt != nil {
		result["finished_at"] = formatTime(*value.FinishedAt)
	}
	if value.DurationMs != nil {
		result["duration_ms"] = *value.DurationMs
	}
	return result
}

func sanitizeDeploymentOptionsJSON(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		empty := ""
		return &empty
	}
	var opts deploymentdto.DeployOptionsJSON
	if err := json.Unmarshal([]byte(trimmed), &opts); err != nil {
		empty := ""
		return &empty
	}
	encoded, err := json.Marshal(opts)
	if err != nil {
		empty := ""
		return &empty
	}
	sanitized := string(encoded)
	return &sanitized
}

func deploymentLogsOutput(value deploymentdto.DeploymentLog) map[string]any {
	return map[string]any{"logs": value.Logs, "offset": value.Offset, "is_complete": value.IsComplete, "status": value.Status}
}

func gatewayOutput(value gatewaydto.GatewayView) map[string]any {
	projectId := ""
	if value.Application.ProjectId != nil {
		projectId = *value.Application.ProjectId
	}
	exposures := make([]map[string]any, 0, len(value.Exposures))
	for _, item := range value.Exposures {
		exposures = append(exposures, map[string]any{"application_id": item.ApplicationId, "application_code": item.ApplicationCode, "component_name": item.ComponentName, "protocol": item.Protocol, "access": item.Access, "container_port": item.ContainerPort, "listen_port": item.ListenPort, "public_host": item.PublicHost, "internal_dns": item.InternalDns, "client_hint": item.ClientHint})
	}
	output := map[string]any{
		"id":                         value.Application.Id,
		"project_id":                 projectId,
		"code":                       value.Application.Code,
		"name":                       value.Application.Name,
		"kind":                       value.Application.Kind,
		"rest_api_url":               value.Config.RestApiUrl,
		"rest_api_host_url":          value.Config.RestApiHostUrl,
		"rest_ready_timeout_seconds": value.Config.RestReadyTimeoutSeconds,
		"internal_domain":            value.Config.InternalDomain,
		"external_domain":            value.Config.ExternalDomain,
		"default_entrypoint":         value.Config.DefaultEntrypoint,
		"tls_mode":                   value.Config.TLSMode,
		"acme_profile":               value.Config.AcmeProfile,
		"acme_email":                 value.Config.AcmeEmail,
		"has_dns_api_token":          value.HasDNSApiToken,
		"exposures":                  exposures,
		"created_at":                 formatTime(value.Application.CreatedAt),
		"updated_at":                 formatTime(value.Application.UpdatedAt),
		"config_updated_at":          formatTime(value.Config.UpdatedAt),
	}
	if value.Service != nil {
		output["service"] = serviceSummaryOutput(*value.Service)
	}
	return output
}

func provisionGatewayOutput(value gatewaydto.ProvisionGatewayResult) map[string]any {
	resourceIds := map[string]string{"gateway_id": value.Gateway.Application.Id, "application_id": value.Gateway.Application.Id, "service_id": value.Service.Id}
	return map[string]any{
		"operation":           "provision_gateway",
		"resource_ids":        resourceIds,
		"created":             map[string]any{"gateway": value.GatewayCreated, "service": value.ServiceCreated},
		"service":             serviceSummaryOutput(value.Service),
		"deployment_required": true,
	}
}

func serviceSummaryOutput(value model.Service) map[string]any {
	return map[string]any{"deployment_directory": value.DeploymentDirectory, "directory_target_revision": value.DirectoryTargetRevision, "runtime_directory": value.RuntimeDirectory, "runtime_target_revision": value.RuntimeTargetRevision, "id": value.Id, "application_id": value.ApplicationId, "code": value.Code, "version_id": value.VersionId, "status": value.Status, "created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt)}
}

func routeOutput(value model.RouteView) map[string]any {
	projectId := ""
	if value.ProjectId != nil {
		projectId = *value.ProjectId
	}
	output := map[string]any{
		"id": value.Id, "project_id": projectId, "name": value.Name, "protocol": value.Protocol,
		"domain": value.Domain, "path_prefix": value.PathPrefix, "strip_prefix": value.StripPrefix, "target_url": value.TargetUrl,
		"listen_port": value.ListenPort, "service_id": value.ServiceId, "service_code": value.ServiceCode, "component_name": value.ComponentName,
		"endpoint_protocol": value.EndpointProtocol, "endpoint_container_port": value.EndpointContainerPort,
		"enabled": value.Enabled, "https_enabled": value.HTTPSEnabled, "cert_type": value.CertType,
		"acme_challenge": value.AcmeChallenge, "http01_available": value.HTTP01Available, "dns01_available": value.DNS01Available, "acme_challenge_hint": value.ACMEChallengeHint,
		"sync_status": value.SyncStatus, "synced_at": formatTimePointer(value.SyncedAt),
		"created_at": formatTime(value.CreatedAt), "updated_at": formatTime(value.UpdatedAt),
	}
	if value.CertSummary != nil {
		output["cert_summary"] = map[string]any{
			"subject":        value.CertSummary.Subject,
			"dns_names":      append([]string(nil), value.CertSummary.DNSNames...),
			"issuer":         value.CertSummary.Issuer,
			"not_before":     formatTime(value.CertSummary.NotBefore),
			"not_after":      formatTime(value.CertSummary.NotAfter),
			"expired":        value.CertSummary.Expired,
			"matches_domain": value.CertSummary.MatchesDomain,
		}
	}
	return output
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func formatTimePointer(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatTime(*value)
}
