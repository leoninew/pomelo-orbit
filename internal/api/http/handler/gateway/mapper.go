package gatewayhandler

import (
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewayv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/gateway"
)

func gatewayUpdateInput(req *gatewayv1.GatewayUpdateReq) gatewaydto.GatewayUpdateInput {
	return gatewaydto.GatewayUpdateInput{
		Name:                    req.Name,
		RestApiUrl:              req.RestApiUrl,
		RestApiHostUrl:          req.RestApiHostUrl,
		RestReadyTimeoutSeconds: intPointer(req.RestReadyTimeoutSeconds),
		InternalDomain:          req.InternalDomain,
		ExternalDomain:          req.ExternalDomain,
		DefaultEntrypoint:       req.DefaultEntrypoint,
		TLSMode:                 req.TlsMode,
		AcmeProfile:             req.AcmeProfile,
		AcmeEmail:               req.AcmeEmail,
		DNSApiToken:             req.DnsApiToken,
	}
}

func gatewayResponses(items []gatewaydto.GatewayView) []gatewayv1.GatewayResp {
	resp := make([]gatewayv1.GatewayResp, 0, len(items))
	for _, item := range items {
		resp = append(resp, gatewayResponse(item))
	}
	return resp
}

func gatewayResponse(view gatewaydto.GatewayView) gatewayv1.GatewayResp {
	app := view.Application
	cfg := view.Config
	projectId := ""
	if app.ProjectId != nil {
		projectId = *app.ProjectId
	}
	exposures := make([]*gatewayv1.GatewayExposureItem, 0, len(view.Exposures))
	for _, item := range view.Exposures {
		exposures = append(exposures, &gatewayv1.GatewayExposureItem{
			ApplicationId:   item.ApplicationId,
			ApplicationCode: item.ApplicationCode,
			ComponentName:   item.ComponentName,
			Protocol:        item.Protocol,
			Access:          item.Access,
			ContainerPort:   int32(item.ContainerPort),
			ListenPort:      int32(item.ListenPort),
			PublicHost:      item.PublicHost,
			InternalDns:     item.InternalDns,
			ClientHint:      item.ClientHint,
		})
	}
	bindings := make([]*gatewayv1.GatewayVersionBinding, 0, len(cfg.VersionBindings))
	for _, binding := range cfg.VersionBindings {
		bindings = append(bindings, &gatewayv1.GatewayVersionBinding{Profile: binding.Profile, VersionId: binding.VersionId})
	}
	serviceId, serviceCode, serviceStatus := "", "", ""
	var deploymentDirectory, runtimeDirectory string
	var directoryRevision, runtimeRevision int64
	if view.Service != nil {
		serviceId = view.Service.Id
		serviceCode = view.Service.Code
		serviceStatus = view.Service.Status
		deploymentDirectory, directoryRevision = view.Service.DeploymentDirectory, view.Service.DirectoryTargetRevision
		runtimeDirectory, runtimeRevision = view.Service.RuntimeDirectory, view.Service.RuntimeTargetRevision
	}
	return gatewayv1.GatewayResp{DeploymentDirectory: deploymentDirectory, DirectoryTargetRevision: directoryRevision, RuntimeDirectory: runtimeDirectory, RuntimeTargetRevision: runtimeRevision,
		Id:                      app.Id,
		ProjectId:               projectId,
		Code:                    app.Code,
		Name:                    app.Name,
		Kind:                    app.Kind,
		RestApiUrl:              cfg.RestApiUrl,
		RestApiHostUrl:          cfg.RestApiHostUrl,
		InternalDomain:          cfg.InternalDomain,
		ExternalDomain:          cfg.ExternalDomain,
		CreatedAt:               transport.FormatTime(app.CreatedAt),
		UpdatedAt:               transport.FormatTime(app.UpdatedAt),
		ConfigUpdatedAt:         transport.FormatTime(cfg.UpdatedAt),
		DefaultEntrypoint:       cfg.DefaultEntrypoint,
		TlsMode:                 cfg.TLSMode,
		Exposures:               exposures,
		ServiceId:               serviceId,
		ServiceCode:             serviceCode,
		ServiceStatus:           serviceStatus,
		ActiveDeployment:        view.ActiveDeployment,
		RestReadyTimeoutSeconds: int32(cfg.RestReadyTimeoutSeconds),
		AcmeEmail:               cfg.AcmeEmail,
		AcmeProfile:             cfg.AcmeProfile,
		HasDnsApiToken:          strings.TrimSpace(cfg.DNSApiToken) != "",
		VersionBindings:         bindings,
	}
}

func intPointer(value *int32) *int {
	if value == nil {
		return nil
	}
	result := int(*value)
	return &result
}
