package deploymentsvc

import (
	"context"
	"errors"
	"path"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// ApplicationStatus returns normalized container statuses for a resolved runtime service.
func (s Service) ApplicationStatus(ctx context.Context, userId string, projectId string, applicationId string, input deploymentdto.ServiceTargetInput) ([]deploymentdto.RuntimeContainer, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return nil, err
	}
	service, err := s.resolveServiceTarget(ctx, projectId, app.Id, input)
	if err != nil {
		return nil, err
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return nil, err
	}
	location, err := runtimeServiceLocation(target, service)
	if errors.Is(err, errRuntimeDirectoryNotReady) {
		return []deploymentdto.RuntimeContainer{}, nil
	}
	if err != nil {
		return nil, err
	}
	if s.runtime == nil || s.inspector == nil {
		return nil, apperror.New(apperror.KindInternal, "remote deployment runtime is not configured")
	}
	exists, err := s.runtime.ServiceDirExists(ctx, target, location)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to inspect service workspace", err)
	}
	if !exists {
		return []deploymentdto.RuntimeContainer{}, nil
	}
	observation, err := s.inspector.Containers(ctx, deploymentport.RuntimeScope{Target: target, Location: location, Project: service.Code})
	if err != nil {
		return nil, err
	}
	containers := observation.Containers
	if err := s.populateContainerComponentIds(ctx, projectId, service.VersionId, containers); err != nil {
		return nil, err
	}
	return containers, nil
}

func (s Service) populateContainerComponentIds(ctx context.Context, projectId string, versionId string, containers []deploymentdto.RuntimeContainer) error {
	if versionId == "" || len(containers) == 0 {
		return nil
	}
	if s.application == nil {
		return apperror.New(apperror.KindInternal, "deployment application store is not configured")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, versionId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to list version components", err)
	}
	componentIds := make(map[string]string, len(components))
	for _, component := range components {
		componentIds[component.Name] = component.Id
	}
	applyContainerComponentIds(containers, versionId, componentIds)
	return nil
}

func applyContainerComponentIds(containers []deploymentdto.RuntimeContainer, versionId string, componentIds map[string]string) {
	for index := range containers {
		containers[index].VersionId = versionId
		containers[index].ComponentId = componentIds[containers[index].Service]
	}
}

// PreviewService renders a saved service configuration without creating a deployment.
func (s Service) PreviewService(ctx context.Context, userId string, projectId string, serviceId string, input deploymentdto.PreviewComposeInput) (string, error) {
	service, app, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return "", err
	}
	return s.previewServiceLoaded(ctx, projectId, app, service, input)
}

func (s Service) previewServiceLoaded(ctx context.Context, projectId string, app model.Application, service model.Service, input deploymentdto.PreviewComposeInput) (string, error) {
	if s.application == nil || s.service == nil {
		return "", apperror.New(apperror.KindInternal, "deployment stores are not configured")
	}
	version, err := s.application.Version(ctx, projectId, service.VersionId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", apperror.New(apperror.KindNotFound, "Version "+service.VersionId+" not found")
		}
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load version", err)
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	overlays, err := s.service.ServiceComponentsByService(ctx, projectId, service.Id)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to list service components", err)
	}
	env, err := s.service.ServiceEnvByService(ctx, projectId, service.Id)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load service environment", err)
	}
	plan, _, err := model.BuildEffectiveServicePlan(app, version, service, components, overlays, env, nil)
	if err != nil {
		return "", apperror.New(apperror.KindValidation, err.Error())
	}
	setPlanJoinTraefikNetwork(&plan, input.JoinTraefikNetwork)
	return s.renderComposePreview(ctx, projectId, app, plan)
}

// PreviewVersion renders version declarations without reading Service runtime configuration.
func (s Service) PreviewVersion(ctx context.Context, userId string, projectId string, versionId string, input deploymentdto.PreviewComposeInput) (string, error) {
	if projectId == "" {
		return "", apperror.New(apperror.KindValidation, "project_id is required")
	}
	if versionId == "" {
		return "", apperror.New(apperror.KindValidation, "version_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return "", err
	}
	if s.application == nil {
		return "", apperror.New(apperror.KindInternal, "deployment application store is not configured")
	}
	version, err := s.application.Version(ctx, projectId, versionId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", apperror.New(apperror.KindNotFound, "Version "+versionId+" not found")
		}
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load version", err)
	}
	app, err := s.loadApplication(ctx, projectId, version.ApplicationId)
	if err != nil {
		return "", err
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	plan, err := model.BuildVersionPreviewPlan(app, version, components, nil)
	if err != nil {
		return "", apperror.New(apperror.KindValidation, err.Error())
	}
	setPlanJoinTraefikNetwork(&plan, input.JoinTraefikNetwork)
	return s.renderComposePreview(ctx, projectId, app, plan)
}

// renderComposePreview renders desired state only. SSH target validation and
// remote workspace resolution apply to execution, not to a Compose preview.
func (s Service) renderComposePreview(ctx context.Context, projectId string, app model.Application, plan model.EffectiveServicePlan) (string, error) {
	gateway, err := s.gatewayForDeployment(ctx, projectId, app, plan)
	if err != nil {
		return "", err
	}
	plan.Gateway = gateway
	dnsApiToken, err := s.gatewayDNSApiToken(ctx, projectId, plan)
	if err != nil {
		return "", err
	}
	if err := enrichGatewayPlan(&plan, dnsApiToken); err != nil {
		return "", apperror.New(apperror.KindValidation, err.Error())
	}
	content, err := RenderCompose(ctx, RenderInput{
		Plan:          plan,
		LogicalSvcDir: path.Join("/.pomelo-orbit-preview", plan.Service.Code),
	})
	if err != nil {
		return "", apperror.New(apperror.KindValidation, err.Error())
	}
	return content, nil
}
