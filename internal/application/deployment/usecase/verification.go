package deploymentsvc

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// VerifyDeployment compares the persisted deployment intent, rendered Compose
// configuration, and managed runtime evidence. It never calls a tool handler
// or executes an unbounded Docker operation.
func (s Service) VerifyDeployment(ctx context.Context, userId, projectId, applicationId, deploymentId string, input deploymentdto.DeploymentVerificationInput) (deploymentdto.DeploymentVerificationResult, error) {
	deployment, err := s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	evidence := map[string]any{"deployment": deployment}
	if deployment.ApplicationId == nil || *deployment.ApplicationId != applicationId {
		return verificationResult("inconclusive", []string{"deployment does not belong to application"}, evidence), nil
	}
	if deployment.Status == status.WorkStatusFaulted || deployment.Status == status.WorkStatusCanceled {
		return verificationResult("failed", []string{"deployment reached a failed terminal state"}, evidence), nil
	}
	if deployment.Status != status.WorkStatusRanToCompletion {
		return verificationResult("inconclusive", []string{"deployment is not complete"}, evidence), nil
	}
	if deployment.OperationType != "deploy" && deployment.OperationType != "restart" {
		return verificationResult("inconclusive", []string{"stability verification only applies to deploy or restart"}, evidence), nil
	}
	if deployment.ServiceId == nil || deployment.VersionId == nil || *deployment.ServiceId == "" || *deployment.VersionId == "" {
		return verificationResult("inconclusive", []string{"deployment lacks service or version linkage"}, evidence), nil
	}

	app, err := s.loadApplication(ctx, projectId, applicationId)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	if s.service == nil {
		return deploymentdto.DeploymentVerificationResult{}, apperror.New(apperror.KindInternal, "deployment service store is not configured")
	}
	service, err := s.service.Service(ctx, projectId, *deployment.ServiceId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return deploymentdto.DeploymentVerificationResult{}, apperror.New(apperror.KindNotFound, "Service not found")
		}
		return deploymentdto.DeploymentVerificationResult{}, apperror.Wrap(apperror.KindInternal, "Failed to load deployment service", err)
	}
	if service.ApplicationId != app.Id {
		return verificationResult("inconclusive", []string{"deployment service does not belong to application"}, evidence), nil
	}
	var joinTraefikNetwork *bool
	if deployment.OptionsJSON != nil && strings.TrimSpace(*deployment.OptionsJSON) != "" {
		opts, err := parseDeployOptions(deployment.OptionsJSON)
		if err != nil {
			return deploymentdto.DeploymentVerificationResult{}, apperror.Wrap(apperror.KindValidation, "Invalid deployment options", err)
		}
		joinTraefikNetwork = opts.JoinTraefikNetwork
	}
	target, sshTarget, err := s.resolveRuntimeTargetLoaded(ctx, projectId, app, service, false)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	sessionCtx, closeSession, err := s.openRuntimeSession(ctx, sshTarget)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	defer closeSession()
	scope, err := s.runtimeScopeForTarget(sessionCtx, sshTarget, target)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	preview, err := s.previewServiceLoaded(sessionCtx, projectId, app, service, deploymentdto.PreviewComposeInput{JoinTraefikNetwork: joinTraefikNetwork})
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	configText, err := s.inspector.Config(sessionCtx, scope)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	ps, err := s.runtimeComposePSInScope(sessionCtx, scope, target, service.VersionId)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	inspections, err := s.runtimeInspectionsInScope(sessionCtx, scope, ps.Containers)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}
	stability, err := s.observeRuntimeStabilityInScope(sessionCtx, scope, input)
	if err != nil {
		return deploymentdto.DeploymentVerificationResult{}, err
	}

	evidence["application"] = app
	evidence["service"] = service
	evidence["target"] = target
	evidence["preview_compose"] = preview
	evidence["compose_config"] = configText
	evidence["containers"] = ps.Containers
	rawInspections := make(map[string]any, len(inspections))
	for id, inspection := range inspections {
		rawInspections[id] = inspection.Raw
	}
	evidence["inspections"] = rawInspections
	evidence["stability"] = stability
	if state, _ := stability["state"].(string); state == "inconclusive" || state == "failed" {
		issues, _ := stability["issues"].([]string)
		conclusion := "inconclusive"
		if state == "failed" {
			conclusion = "failed"
		}
		return verificationResult(conclusion, issues, evidence), nil
	}
	differences := s.compareRuntimeCompose(preview, configText, ps.Containers)
	conclusion := "consistent"
	if len(differences) > 0 {
		conclusion = "drift"
	}
	return verificationResult(conclusion, differences, evidence), nil
}

func verificationResult(conclusion string, differences []string, evidence map[string]any) deploymentdto.DeploymentVerificationResult {
	return deploymentdto.DeploymentVerificationResult{Conclusion: conclusion, Differences: differences, Evidence: evidence, Summary: verificationSummary(evidence, differences)}
}

func (s Service) runtimeInspectionsInScope(ctx context.Context, scope deploymentport.RuntimeScope, containers []deploymentdto.RuntimeContainer) (map[string]deploymentport.ContainerInspection, error) {
	items := make(map[string]deploymentport.ContainerInspection, len(containers))
	for _, container := range containers {
		if container.Id == "" {
			return nil, apperror.New(apperror.KindInternal, "docker compose ps result did not contain a container id")
		}
		if !safeRuntimeSegment(container.Id) {
			return nil, apperror.New(apperror.KindValidation, "invalid container_id")
		}
		inspect, err := s.inspector.InspectContainer(ctx, scope, container.Id)
		if err != nil {
			return nil, err
		}
		items[container.Id] = inspect
	}
	return items, nil
}

func (s Service) observeRuntimeStability(ctx context.Context, target deploymentdto.RuntimeTarget, input deploymentdto.DeploymentVerificationInput) (map[string]any, error) {
	scope, err := s.runtimeScope(ctx, target)
	if err != nil {
		return nil, err
	}
	sessionCtx, closeSession, err := s.openRuntimeSession(ctx, scope.Target)
	if err != nil {
		return nil, err
	}
	defer closeSession()
	return s.observeRuntimeStabilityInScope(sessionCtx, scope, input)
}

func (s Service) observeRuntimeStabilityInScope(ctx context.Context, scope deploymentport.RuntimeScope, input deploymentdto.DeploymentVerificationInput) (map[string]any, error) {
	window := input.StabilityWindow
	if window < 0 {
		return nil, apperror.New(apperror.KindValidation, "stability_window must not be negative")
	}
	poll := input.StabilityPoll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	deadline := time.Now().Add(window)
	baseline := map[string]int{}
	samples := make([]map[string]any, 0, 1)
	for {
		observation, err := s.inspector.Containers(ctx, scope)
		if err != nil {
			return nil, err
		}
		if len(observation.Containers) == 0 {
			return map[string]any{"state": "failed", "issues": []string{"no containers are running for the managed Compose project"}, "samples": samples}, nil
		}
		inspections, err := s.runtimeInspectionsInScope(ctx, scope, observation.Containers)
		if err != nil {
			return nil, err
		}
		issues := make([]string, 0)
		current := make([]map[string]any, 0, len(observation.Containers))
		for _, container := range observation.Containers {
			state, health, restarts := inspectRuntimeState(inspections[container.Id], container)
			current = append(current, map[string]any{"container_id": container.Id, "status": state, "health": health, "restart_count": restarts})
			if state != "running" || health == "unhealthy" || strings.Contains(strings.ToLower(container.Status), "unhealthy") {
				issues = append(issues, fmt.Sprintf("container %s is not healthy and running", container.Id))
			}
			if initial, ok := baseline[container.Id]; ok && restarts > initial {
				issues = append(issues, fmt.Sprintf("container %s restart count increased from %d to %d", container.Id, initial, restarts))
			} else {
				baseline[container.Id] = restarts
			}
		}
		samples = append(samples, map[string]any{"containers": current})
		if len(issues) > 0 {
			return map[string]any{"state": "failed", "issues": issues, "samples": samples}, nil
		}
		if !time.Now().Before(deadline) {
			return map[string]any{"state": "stable", "issues": []string{}, "samples": samples}, nil
		}
		wait := time.Until(deadline)
		if wait > poll {
			wait = poll
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func inspectRuntimeState(inspection deploymentport.ContainerInspection, container deploymentdto.RuntimeContainer) (string, string, int) {
	state := inspection.State
	if state == "" {
		state = container.State
	}
	return strings.ToLower(state), strings.ToLower(inspection.Health), inspection.RestartCount
}

func (s Service) compareRuntimeCompose(previewYAML, configYAML string, containers []deploymentdto.RuntimeContainer) []string {
	expected, err := s.inspector.ConfigurationServices(previewYAML)
	if err != nil {
		return []string{"Compose configuration could not be parsed"}
	}
	actual, err := s.inspector.ConfigurationServices(configYAML)
	if err != nil {
		return []string{"Compose configuration could not be parsed"}
	}
	return compareRuntimeServices(expected, actual, containers)
}

func compareRuntimeServices(expectedServices, actualServices map[string]string, containers []deploymentdto.RuntimeContainer) []string {
	running := map[string]struct{}{}
	for _, container := range containers {
		running[container.Service] = struct{}{}
	}
	differences := make([]string, 0)
	names := make([]string, 0, len(expectedServices))
	for name := range expectedServices {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		actualImage, ok := actualServices[name]
		if !ok {
			differences = append(differences, "Compose config is missing expected service "+name)
			continue
		}
		if _, ok := running[name]; !ok {
			differences = append(differences, "Docker has no running container for expected service "+name)
		}
		if expectedImage := expectedServices[name]; expectedImage != "" && actualImage != expectedImage {
			differences = append(differences, "service "+name+" image differs between preview and Compose config")
		}
	}
	return differences
}

func verificationSummary(evidence map[string]any, differences []string) map[string]any {
	containers, _ := evidence["containers"].([]deploymentdto.RuntimeContainer)
	items := make([]map[string]any, 0, len(containers))
	for _, container := range containers {
		items = append(items, map[string]any{"id": container.Id, "service": container.Service, "state": container.State, "status": container.Status, "health": container.Health})
	}
	stability, _ := evidence["stability"].(map[string]any)
	return map[string]any{"components": items, "drift_detected": len(differences) > 0, "stability": stability}
}
