package handoversvc

import (
	"context"
	"errors"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ExportDocument(ctx context.Context, userId, projectId string) (model.Project, []byte, error) {
	project, item, err := s.exportWithProject(ctx, userId, projectId)
	if err != nil {
		return model.Project{}, nil, err
	}
	if err := encryptPackagePrivateKey(s.secretKey, &item); err != nil {
		return model.Project{}, nil, err
	}
	document, err := handoverdto.Encode(item)
	if err != nil {
		return model.Project{}, nil, apperror.Wrap(apperror.KindInternal, "Failed to encode handover package", err)
	}
	return project, document, nil
}

func (s Service) Export(ctx context.Context, userId, projectId string) (handoverdto.Package, error) {
	_, item, err := s.exportWithProject(ctx, userId, projectId)
	return item, err
}

func (s Service) exportWithProject(ctx context.Context, userId, projectId string) (model.Project, handoverdto.Package, error) {
	project, err := s.project.LoadForUser(ctx, projectId, userId)
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	environment, err := s.environment.TargetDefinitionForUser(ctx, userId, project.Id)
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	gateways, err := s.gateway.ListGateways(ctx, userId, project.Id, 1, handoverPageSize, "")
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	if gateways.Total > 1 {
		return model.Project{}, handoverdto.Package{}, apperror.New(apperror.KindValidation, "Project has multiple gateways")
	}
	var gateway *gatewaydto.GatewayDefinition
	if len(gateways.Items) == 1 {
		definition, err := s.gateway.GatewayDefinitionForUser(ctx, userId, project.Id, gateways.Items[0].Application.Id)
		if err != nil {
			return model.Project{}, handoverdto.Package{}, err
		}
		gateway = &definition
	}
	applications, err := s.application.ListApplications(ctx, userId, project.Id, 1, handoverPageSize, "", "")
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	if applications.Total > handoverPageSize {
		return model.Project{}, handoverdto.Package{}, apperror.New(apperror.KindValidation, "Project has too many applications to export")
	}
	var dnsDef *handoverdto.DNSDefinition
	if s.dns != nil {
		var apiToken string
		provider := "cloudflare"
		dnsCfg, err := s.dns.DNSConfigByProject(ctx, project.Id)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return model.Project{}, handoverdto.Package{}, apperror.Wrap(apperror.KindInternal, "Failed to load project DNS configuration", err)
		}
		if err == nil {
			if dnsCfg.Provider != "" {
				provider = dnsCfg.Provider
			}
			apiToken = strings.TrimSpace(dnsCfg.ApiToken)
		}
		zones, err := s.dns.ListEnabledZones(ctx, project.Id)
		if err != nil {
			return model.Project{}, handoverdto.Package{}, apperror.Wrap(apperror.KindInternal, "Failed to load project DNS zones", err)
		}
		if apiToken != "" || len(zones) > 0 {
			enabledZones := make([]handoverdto.EnabledZoneDefinition, 0, len(zones))
			for _, zone := range zones {
				enabledZones = append(enabledZones, handoverdto.EnabledZoneDefinition{
					ZoneId:   zone.ZoneId,
					ZoneName: zone.ZoneName,
				})
			}
			dnsDef = &handoverdto.DNSDefinition{
				Provider:     provider,
				ApiToken:     apiToken,
				EnabledZones: enabledZones,
			}
		}
	}
	result := handoverdto.Package{
		Format: handoverdto.Format, Version: handoverdto.FormatVersion,
		Project:     projectdto.ProjectDefinition{Name: project.Name, Code: project.Code, IsActive: project.IsActive},
		Environment: environment, Applications: make([]applicationdto.ApplicationDefinition, 0, len(applications.Items)),
		Services: make([]servicedto.ServiceDefinition, 0), Routes: make([]routedto.RouteDefinitionInput, 0), Gateway: gateway,
		DNS: dnsDef,
	}
	for _, item := range applications.Items {
		if gateway != nil && item.Id == gateway.Application.Application.Id {
			continue
		}
		definition, err := s.application.ApplicationDefinitionForUser(ctx, userId, project.Id, item.Id)
		if err != nil {
			return model.Project{}, handoverdto.Package{}, err
		}
		result.Applications = append(result.Applications, definition)
	}
	services, err := s.service.ListServices(ctx, userId, servicedto.ServiceListInput{ProjectId: project.Id, Page: 1, PerPage: handoverPageSize})
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	if services.Total > handoverPageSize {
		return model.Project{}, handoverdto.Package{}, apperror.New(apperror.KindValidation, "Project has too many services to export")
	}
	for _, item := range services.Items {
		if gateway != nil && item.Service.Id == gateway.RuntimeService.Service.Id {
			continue
		}
		definition, err := s.service.ServiceDefinitionForUser(ctx, userId, project.Id, item.Service.Id)
		if err != nil {
			return model.Project{}, handoverdto.Package{}, err
		}
		result.Services = append(result.Services, definition)
	}
	exportedServiceIds := make(map[string]struct{}, len(result.Services)+1)
	for _, definition := range result.Services {
		exportedServiceIds[definition.Service.Id] = struct{}{}
	}
	if gateway != nil {
		gatewayServiceId := gateway.RuntimeService.Service.Id
		if gatewayServiceId != "" {
			exportedServiceIds[gatewayServiceId] = struct{}{}
		}
	}
	routes, err := s.route.ListAllRoutes(ctx, userId, project.Id)
	if err != nil {
		return model.Project{}, handoverdto.Package{}, err
	}
	if len(routes) > handoverPageSize {
		return model.Project{}, handoverdto.Package{}, apperror.New(apperror.KindValidation, "Project has too many routes to export")
	}
	for _, item := range routes {
		if err := validateRouteForExport(item, exportedServiceIds, gateway, dnsDef); err != nil {
			return model.Project{}, handoverdto.Package{}, err
		}
		result.Routes = append(result.Routes, routedto.RouteDefinitionInput{Route: item})
	}
	return project, result, nil
}
