package gatewaysvc

import (
	"context"
	"fmt"
	"strings"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const gatewayExposureAppPageSize = 100

func (s Service) listActiveGatewayExposures(ctx context.Context, projectId string, gateway *model.GatewayConfig) ([]gatewaydto.GatewayExposureItem, error) {
	var items []gatewaydto.GatewayExposureItem
	seen := 0
	for page := 1; ; page++ {
		apps, err := s.application.ListApplications(ctx, projectId, page, gatewayExposureAppPageSize, "", status.ApplicationKindStandard)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to list applications for exposures", err)
		}
		if len(apps.Items) == 0 {
			break
		}
		for _, app := range apps.Items {
			appItems, err := s.listApplicationGatewayExposures(ctx, projectId, app, gateway)
			if err != nil {
				return nil, err
			}
			items = append(items, appItems...)
		}
		seen += len(apps.Items)
		if seen >= apps.Total {
			break
		}
	}
	return items, nil
}

func (s Service) listApplicationGatewayExposures(ctx context.Context, projectId string, app model.Application, gateway *model.GatewayConfig) ([]gatewaydto.GatewayExposureItem, error) {
	services, err := s.service.ListServicesByApplication(ctx, projectId, app.Id)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list services", err)
	}
	var items []gatewaydto.GatewayExposureItem
	for _, service := range services {
		if !isActiveServiceStatus(service.Status) {
			continue
		}
		declarations, err := s.application.VersionComponentsByVersion(ctx, projectId, service.VersionId)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to list version components", err)
		}
		overlays, err := s.service.ServiceComponentsByService(ctx, projectId, service.Id)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to list service components", err)
		}
		plan, err := buildGatewayEffectivePlan(app, service, declarations, overlays, gateway)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to resolve service endpoints", err)
		}
		for _, component := range plan.Components {
			for _, endpoint := range component.Endpoints {
				if endpoint.Mode == "internal" {
					continue
				}
				item, err := buildGatewayExposureItem(app, service, component, endpoint, gateway)
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			}
		}
	}
	return items, nil
}

func buildGatewayEffectivePlan(app model.Application, service model.Service, declarations []model.VersionComponent, overlays []model.ServiceComponent, gateway *model.GatewayConfig) (model.EffectiveServicePlan, error) {
	bySource := make(map[string]model.ServiceComponent, len(overlays))
	for _, overlay := range overlays {
		bySource[overlay.SourceVersionComponentId] = overlay
	}
	plan := model.EffectiveServicePlan{
		Application: app,
		Version:     model.Version{Id: service.VersionId},
		Service:     service,
		Gateway:     gateway,
		Components:  make([]model.EffectiveServiceComponent, 0, len(declarations)),
	}
	for _, declaration := range declarations {
		overlay, ok := bySource[declaration.Id]
		if !ok {
			return plan, fmt.Errorf("service component mapping missing for %s", declaration.Name)
		}
		endpoints, err := model.MergeServiceComponentEndpoints(declaration, overlay)
		if err != nil {
			return plan, err
		}
		plan.Components = append(plan.Components, model.EffectiveServiceComponent{
			Name:      declaration.Name,
			Endpoints: endpoints,
		})
	}
	return plan, nil
}

func buildGatewayExposureItem(app model.Application, service model.Service, component model.EffectiveServiceComponent, endpoint model.VersionComponentEndpoint, gateway *model.GatewayConfig) (gatewaydto.GatewayExposureItem, error) {
	internal := strings.ToLower(strings.TrimSpace(app.Code) + "-" + strings.TrimSpace(component.Name))
	listen := endpoint.ContainerPort
	if endpoint.ListenPort != nil {
		listen = *endpoint.ListenPort
	}
	access := "local"
	if endpoint.Mode == "gateway" {
		access = "public"
	}
	publicHost := ""
	clientHint := ""
	switch access {
	case "local":
		clientHint = fmt.Sprintf("127.0.0.1:%d", listen)
	case "public":
		if gateway != nil {
			var err error
			publicHost, err = model.DeriveServiceComponentHost(gateway, service, component.Name)
			if err != nil {
				return gatewaydto.GatewayExposureItem{}, err
			}
		}
		switch endpoint.Protocol {
		case "http":
			if publicHost != "" {
				scheme := "http"
				if gateway != nil && (strings.EqualFold(strings.TrimSpace(gateway.TLSMode), "tls") || strings.EqualFold(strings.TrimSpace(gateway.TLSMode), "letsencrypt")) {
					scheme = "https"
				}
				clientHint = scheme + "://" + publicHost
			}
		case "tcp":
			if publicHost != "" {
				clientHint = fmt.Sprintf("%s:%d", publicHost, listen)
			} else {
				clientHint = fmt.Sprintf(":%d", listen)
			}
		}
	}
	if clientHint == "" {
		clientHint = fmt.Sprintf("%s:%d", internal, endpoint.ContainerPort)
	}
	return gatewaydto.GatewayExposureItem{
		ApplicationId: app.Id, ApplicationCode: app.Code, ComponentName: component.Name,
		Protocol: endpoint.Protocol, Access: access, ContainerPort: endpoint.ContainerPort,
		ListenPort: listen, PublicHost: publicHost, InternalDns: internal, ClientHint: clientHint,
	}, nil
}

func isActiveServiceStatus(value string) bool {
	return strings.TrimSpace(value) == status.ServiceStatusRunning
}
