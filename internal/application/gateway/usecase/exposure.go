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

func (s Service) listActiveGatewayExposures(ctx context.Context, projectId string, gateway *model.GatewayConfig) ([]gatewaydto.GatewayExposureItem, error) {
	services, err := s.service.ListServicesByProjectAndKindAndStatus(ctx, projectId, status.ApplicationKindStandard, status.ServiceStatusRunning)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list services for exposures", err)
	}
	if len(services) == 0 {
		return nil, nil
	}
	serviceIds := make([]string, 0, len(services))
	versionIds := make([]string, 0, len(services))
	seenVersions := make(map[string]struct{}, len(services))
	for _, item := range services {
		serviceIds = append(serviceIds, item.Id)
		if _, exists := seenVersions[item.VersionId]; !exists {
			seenVersions[item.VersionId] = struct{}{}
			versionIds = append(versionIds, item.VersionId)
		}
	}
	declarationsByVersion, err := s.application.VersionComponentsByVersions(ctx, projectId, versionIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list version components", err)
	}
	overlaysByService, err := s.service.ServiceComponentsByServices(ctx, projectId, serviceIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list service components", err)
	}
	var items []gatewaydto.GatewayExposureItem
	for _, item := range services {
		service := item.Service()
		itemProjectId := item.ProjectId
		app := model.Application{
			Id:        item.ApplicationId,
			ProjectId: &itemProjectId,
			Name:      item.ApplicationName,
			Code:      item.ApplicationCode,
			Kind:      item.ApplicationKind,
		}
		components, err := model.BuildEffectiveServiceEndpoints(service, declarationsByVersion[service.VersionId], overlaysByService[service.Id])
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to resolve service endpoints", err)
		}
		for _, component := range components {
			for _, endpoint := range component.Endpoints {
				if endpoint.Mode == "internal" {
					continue
				}
				exposure, err := buildGatewayExposureItem(app, service, component, endpoint, gateway)
				if err != nil {
					return nil, err
				}
				items = append(items, exposure)
			}
		}
	}
	return items, nil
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
