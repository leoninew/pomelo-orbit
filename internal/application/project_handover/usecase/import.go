package handoversvc

import (
	"context"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (s Service) ImportDocument(ctx context.Context, userId string, input handoverdto.ImportInput, document []byte) (model.Project, error) {
	item, err := handoverdto.Decode(document)
	if err != nil {
		return model.Project{}, apperror.Wrap(apperror.KindValidation, handoverdto.DecodeErrorMessage(err), err)
	}
	if input.Mode != handoverdto.ImportModeNew && input.Mode != handoverdto.ImportModeReplace {
		return model.Project{}, apperror.New(apperror.KindValidation, "Invalid handover import mode")
	}
	maps, err := validatePackage(item)
	if err != nil {
		return model.Project{}, err
	}
	var preloadedTarget *model.Project
	if input.Mode == handoverdto.ImportModeReplace {
		project, loadErr := s.project.LoadForUser(ctx, input.TargetProjectId, userId)
		if loadErr != nil {
			return model.Project{}, loadErr
		}
		preloadedTarget = &project
	}
	if err := decryptPackageSecrets(s.secretKey, input.DecryptionKey, &item, input.OverrideEnvironment); err != nil {
		return model.Project{}, err
	}
	input.Package = item
	return s.importValidated(ctx, userId, input, maps, preloadedTarget)
}

func (s Service) Import(ctx context.Context, userId string, input handoverdto.ImportInput) (model.Project, error) {
	maps, err := validatePackage(input.Package)
	if err != nil {
		return model.Project{}, err
	}
	if input.Mode != handoverdto.ImportModeNew && input.Mode != handoverdto.ImportModeReplace {
		return model.Project{}, apperror.New(apperror.KindValidation, "Invalid handover import mode")
	}
	return s.importValidated(ctx, userId, input, maps, nil)
}

func (s Service) importValidated(ctx context.Context, userId string, input handoverdto.ImportInput, maps packageIdMaps, preloadedTarget *model.Project) (model.Project, error) {
	var result model.Project
	err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		var project model.Project
		var stepErr error
		switch input.Mode {
		case handoverdto.ImportModeNew:
			project, stepErr = s.project.CreateFromDefinition(txCtx, userId, projectdto.ProjectDefinition{
				Name:     input.Name,
				Code:     input.Code,
				IsActive: true,
			})
		case handoverdto.ImportModeReplace:
			if preloadedTarget != nil {
				project = *preloadedTarget
			} else {
				project, stepErr = s.project.LoadForUser(txCtx, input.TargetProjectId, userId)
			}
			if stepErr == nil {
				stepErr = s.ensureProjectConfigurationReplaceable(txCtx, userId, project.Id)
			}
			if stepErr == nil {
				stepErr = s.removeProjectConfiguration(txCtx, userId, project.Id)
			}
			if stepErr == nil {
				stepErr = s.deployment.ClearProjectDeploymentHistory(txCtx, userId, project.Id)
			}
		default:
			return apperror.New(apperror.KindValidation, "Invalid handover import mode")
		}
		if stepErr != nil {
			return stepErr
		}
		if input.OverrideEnvironment {
			if _, stepErr := s.environment.SaveTargetDefinitionForHandover(txCtx, userId, project.Id, input.Package.Environment); stepErr != nil {
				return stepErr
			}
		}
		restored, stepErr := s.restoreProjectConfigurationWithMaps(txCtx, userId, project, input.Package, maps)
		if stepErr != nil {
			return stepErr
		}
		result = restored
		return nil
	})
	if err != nil {
		return model.Project{}, err
	}
	return result, nil
}

func (s Service) ensureProjectConfigurationReplaceable(ctx context.Context, userId, projectId string) error {
	if s.pipeline == nil || s.pipelineRun == nil || s.deployment == nil {
		return apperror.New(apperror.KindInternal, "project handover dependencies are not configured")
	}
	if err := s.pipeline.EnsureNoCDConfigurationReferences(ctx, userId, projectId); err != nil {
		return err
	}
	return s.pipelineRun.EnsureNoCDConfigurationReferences(ctx, userId, projectId)
}

func (s Service) removeProjectConfiguration(ctx context.Context, userId, projectId string) error {
	gateways, err := s.gateway.ListGateways(ctx, userId, projectId, 1, handoverPageSize, "")
	if err != nil {
		return err
	}
	if gateways.Total > 1 {
		return apperror.New(apperror.KindValidation, "Project has multiple gateways")
	}
	if len(gateways.Items) == 1 {
		if err := s.gateway.RemoveGateway(ctx, userId, projectId, gateways.Items[0].Application.Id); err != nil {
			return err
		}
	}
	routes, err := s.route.ListAllRoutes(ctx, userId, projectId)
	if err != nil {
		return err
	}
	if len(routes) > handoverPageSize {
		return apperror.New(apperror.KindValidation, "Project has too many routes to replace")
	}
	for _, route := range routes {
		if err := s.route.RemoveRoute(ctx, userId, projectId, route.Id); err != nil {
			return err
		}
	}
	services, err := s.service.ListServices(ctx, userId, servicedto.ServiceListInput{ProjectId: projectId, Page: 1, PerPage: handoverPageSize})
	if err != nil {
		return err
	}
	if services.Total > handoverPageSize {
		return apperror.New(apperror.KindValidation, "Project has too many services to replace")
	}
	for _, service := range services.Items {
		if err := s.service.RemoveService(ctx, userId, projectId, service.Service.Id); err != nil {
			return err
		}
	}
	applications, err := s.application.ListApplications(ctx, userId, projectId, 1, handoverPageSize, "", "")
	if err != nil {
		return err
	}
	if applications.Total > handoverPageSize {
		return apperror.New(apperror.KindValidation, "Project has too many applications to replace")
	}
	if len(applications.Items) > 0 {
		for _, application := range applications.Items {
			if err := s.application.RemoveApplication(ctx, userId, projectId, application.Id); err != nil {
				return err
			}
		}
	}
	if s.dns != nil {
		zones, err := s.dns.ListEnabledZones(ctx, projectId)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to load project DNS zones", err)
		}
		for _, zone := range zones {
			if err := s.dns.DisableZone(ctx, projectId, zone.ZoneId); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to clear project DNS zone", err)
			}
		}
		if err := s.dns.DeleteDNSConfig(ctx, projectId); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to clear project DNS configuration", err)
		}
	}
	return nil
}

func (s Service) restoreProjectConfiguration(ctx context.Context, userId string, project model.Project, item handoverdto.Package) (model.Project, error) {
	maps, err := sourceDefinitionIds(item)
	if err != nil {
		return model.Project{}, err
	}
	return s.restoreProjectConfigurationWithMaps(ctx, userId, project, item, maps)
}

func (s Service) restoreProjectConfigurationWithMaps(ctx context.Context, userId string, project model.Project, item handoverdto.Package, maps packageIdMaps) (model.Project, error) {
	for _, definition := range item.Applications {
		created, err := s.application.CreateApplicationFromDefinition(ctx, userId, project.Id, definition)
		if err != nil {
			return model.Project{}, err
		}
		if err := mapApplicationDefinition(&maps, definition, created); err != nil {
			return model.Project{}, err
		}
	}
	for _, definition := range item.Services {
		created, err := s.service.CreateServiceFromDefinition(ctx, userId, project.Id, remapServiceDefinition(definition, maps))
		if err != nil {
			return model.Project{}, err
		}
		maps.services[definition.Service.Id] = created.Service.Id
	}
	if item.DNS != nil {
		if s.dns == nil {
			return model.Project{}, apperror.New(apperror.KindInternal, "project handover DNS store is not configured")
		}
		if item.DNS.ApiToken != "" {
			provider := item.DNS.Provider
			if provider == "" {
				provider = "cloudflare"
			}
			if err := s.dns.UpsertDNSConfig(ctx, model.ProjectDNSConfig{
				ProjectId: project.Id,
				Provider:  provider,
				ApiToken:  item.DNS.ApiToken,
			}); err != nil {
				return model.Project{}, apperror.Wrap(apperror.KindInternal, "Failed to restore project DNS configuration", err)
			}
		}
		for _, zone := range item.DNS.EnabledZones {
			if err := s.dns.EnableZone(ctx, project.Id, zone.ZoneId, zone.ZoneName); err != nil {
				return model.Project{}, apperror.Wrap(apperror.KindInternal, "Failed to restore project DNS zone", err)
			}
		}
	}
	if item.Gateway != nil {
		created, err := s.gateway.CreateGatewayFromDefinition(ctx, userId, project.Id, *item.Gateway)
		if err != nil {
			return model.Project{}, err
		}
		gatewayServiceId := item.Gateway.RuntimeService.Service.Id
		if gatewayServiceId != "" {
			targetGatewayServiceId := created.RuntimeService.Service.Id
			if targetGatewayServiceId == "" {
				return model.Project{}, apperror.New(apperror.KindInternal, "Gateway definition restoration returned incomplete RuntimeService")
			}
			maps.services[gatewayServiceId] = targetGatewayServiceId
		}
	}
	for _, definition := range item.Routes {
		if _, err := s.route.CreateRouteFromDefinition(ctx, userId, project.Id, remapRouteDefinition(definition, maps)); err != nil {
			return model.Project{}, err
		}
	}
	return project, nil
}

func mapApplicationDefinition(maps *packageIdMaps, source, target applicationdto.ApplicationDefinition) error {
	if len(source.Versions) != len(target.Versions) {
		return apperror.New(apperror.KindInternal, "Application definition restoration returned incomplete Versions")
	}
	maps.applications[source.Application.Id] = target.Application.Id
	for index, sourceVersion := range source.Versions {
		targetVersion := target.Versions[index]
		if len(sourceVersion.Components) != len(targetVersion.Components) {
			return apperror.New(apperror.KindInternal, "Application definition restoration returned incomplete Components")
		}
		maps.versions[sourceVersion.Version.Id] = targetVersion.Version.Id
		for componentIndex, sourceComponent := range sourceVersion.Components {
			maps.components[sourceComponent.Id] = targetVersion.Components[componentIndex].Id
		}
	}
	return nil
}

func remapServiceDefinition(source servicedto.ServiceDefinition, maps packageIdMaps) servicedto.ServiceDefinition {
	definition := source
	definition.Service.Id = ""
	definition.Service.ProjectId = ""
	definition.Service.ApplicationId = maps.applications[source.Service.ApplicationId]
	definition.Service.VersionId = maps.versions[source.Service.VersionId]
	if len(source.Components) > 0 {
		definition.Components = make([]model.ServiceComponent, len(source.Components))
		copy(definition.Components, source.Components)
		for index := range definition.Components {
			definition.Components[index].Id = ""
			definition.Components[index].ServiceId = ""
			definition.Components[index].SourceVersionComponentId = maps.components[source.Components[index].SourceVersionComponentId]
		}
	}
	return definition
}

func remapRouteDefinition(source routedto.RouteDefinitionInput, maps packageIdMaps) routedto.RouteDefinitionInput {
	definition := source
	definition.Route.Id = ""
	definition.Route.ProjectId = nil
	if source.Route.ServiceId != nil {
		if *source.Route.ServiceId == "" {
			definition.Route.ServiceId = nil
		} else {
			serviceId := maps.services[*source.Route.ServiceId]
			definition.Route.ServiceId = &serviceId
		}
	}
	return definition
}
