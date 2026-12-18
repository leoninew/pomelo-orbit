package routehandler

import (
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	routev1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/route"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func routeCreateInput(req *routev1.RouteCreateReq) routedto.RouteCreateInput {
	return routedto.RouteCreateInput{
		Name:                  req.Name,
		Protocol:              req.Protocol,
		Domain:                req.Domain,
		PathPrefix:            req.PathPrefix,
		StripPrefix:           req.StripPrefix,
		TargetUrl:             req.TargetUrl,
		ListenPort:            optionalInt(req.ListenPort),
		ServiceId:             req.GetServiceId(),
		ComponentName:         req.GetComponentName(),
		EndpointProtocol:      req.GetEndpointProtocol(),
		EndpointContainerPort: optionalInt(req.EndpointContainerPort),
		Enabled:               req.Enabled,
		HTTPSMode:             req.GetHttpsMode(),
		PEMContent:            req.GetPemContent(),
	}
}

func routeUpdateInput(req *routev1.RouteUpdateReq) routedto.RouteUpdateInput {
	return routedto.RouteUpdateInput{
		Name:                  req.Name,
		Protocol:              req.Protocol,
		Domain:                req.Domain,
		PathPrefix:            req.PathPrefix,
		StripPrefix:           req.StripPrefix,
		TargetUrl:             req.TargetUrl,
		ListenPort:            optionalInt(req.ListenPort),
		ServiceId:             req.ServiceId,
		ComponentName:         req.ComponentName,
		EndpointProtocol:      req.EndpointProtocol,
		EndpointContainerPort: optionalInt(req.EndpointContainerPort),
		Enabled:               req.Enabled,
		HTTPSMode:             req.HttpsMode,
		PEMContent:            req.PemContent,
		RegenerateCert:        req.RegenerateCert,
	}
}

func routeResponses(items []model.RouteView) []routev1.RouteResp {
	resp := make([]routev1.RouteResp, 0, len(items))
	for _, item := range items {
		resp = append(resp, routeResponse(item))
	}
	return resp
}

func routeResponse(route model.RouteView) routev1.RouteResp {
	return routev1.RouteResp{
		Id:                    route.Id,
		Name:                  route.Name,
		Protocol:              route.Protocol,
		Domain:                route.Domain,
		PathPrefix:            route.PathPrefix,
		StripPrefix:           route.StripPrefix,
		TargetUrl:             route.TargetUrl,
		ListenPort:            optionalInt32(route.ListenPort),
		ServiceId:             route.ServiceId,
		ServiceCode:           route.ServiceCode,
		ComponentName:         route.ComponentName,
		EndpointProtocol:      route.EndpointProtocol,
		EndpointContainerPort: optionalInt32(route.EndpointContainerPort),
		Enabled:               route.Enabled,
		HttpsEnabled:          route.HTTPSEnabled,
		CertType:              route.CertType,
		AcmeChallenge:         route.AcmeChallenge,
		GatewayApplicationId:  route.GatewayApplicationId,
		Http01Available:       route.HTTP01Available,
		Dns01Available:        route.DNS01Available,
		AcmeChallengeHint:     route.ACMEChallengeHint,
		SyncStatus:            route.SyncStatus,
		SyncedAt:              transport.FormatOptionalTime(route.SyncedAt),
		CertSummary:           routeCertificateSummaryResponse(route.CertSummary),
		CreatedAt:             transport.FormatTime(route.CreatedAt),
		UpdatedAt:             transport.FormatTime(route.UpdatedAt),
	}
}

func routeCertificateSummaryResponse(summary *model.RouteCertificateSummary) *routev1.RouteCertificateSummaryResp {
	if summary == nil {
		return nil
	}
	return &routev1.RouteCertificateSummaryResp{
		Subject:       summary.Subject,
		DnsNames:      append([]string(nil), summary.DNSNames...),
		Issuer:        summary.Issuer,
		NotBefore:     transport.FormatTime(summary.NotBefore),
		NotAfter:      transport.FormatTime(summary.NotAfter),
		Expired:       summary.Expired,
		MatchesDomain: summary.MatchesDomain,
	}
}

func optionalInt(value *int32) *int {
	if value == nil {
		return nil
	}
	converted := int(*value)
	return &converted
}

func optionalInt32(value *int) *int32 {
	if value == nil {
		return nil
	}
	converted := int32(*value)
	return &converted
}

func traefikConfigResponse(config routedto.TraefikConfigView) routev1.TraefikConfigResp {
	return routev1.TraefikConfigResp{
		DashboardDomain:   config.DashboardDomain,
		HttpsEnabled:      config.HTTPSEnabled,
		InternalDomain:    config.InternalDomain,
		ExternalDomain:    config.ExternalDomain,
		Http01Available:   config.HTTP01Available,
		Dns01Available:    config.DNS01Available,
		AcmeChallengeHint: config.ACMEChallengeHint,
	}
}

func traefikRouteListResponse(items []routeport.TraefikRouter) routev1.TraefikRouteListResp {
	respItems := make([]routev1.TraefikRouterResp, 0, len(items))
	for _, item := range items {
		respItems = append(respItems, traefikRouterResponse(item))
	}
	return routev1.TraefikRouteListResp{Items: transport.Ptrs(respItems), Total: int32(len(items))}
}

func traefikRouterResponse(router routeport.TraefikRouter) routev1.TraefikRouterResp {
	return routev1.TraefikRouterResp{
		Name:        router.Name,
		Provider:    router.Provider,
		Status:      router.Status,
		Rule:        router.Rule,
		Service:     router.Service,
		Entrypoints: append([]string(nil), router.Entrypoints...),
		Tls:         router.TLS,
	}
}

func routeSyncPlanItemResponse(item routedto.RouteSyncPlanItem) *routev1.RouteSyncPlanItemResp {
	return &routev1.RouteSyncPlanItemResp{
		RouteId:             item.RouteId,
		RouteName:           item.RouteName,
		Action:              item.Action,
		Rule:                routeSyncRuleResponse(item.Rule),
		CertType:            item.CertType,
		AcmeChallenge:       item.AcmeChallenge,
		BusinessHash:        item.BusinessHash,
		PublicationHash:     item.PublicationHash,
		ExternalFileChanged: item.ExternalFileChanged,
	}
}

func routeSyncPreviewResponse(preview routedto.RouteSyncPreview) routev1.RouteSyncPreviewResp {
	return routev1.RouteSyncPreviewResp{
		Item: routeSyncPlanItemResponse(preview.Item),
	}
}

func routeSyncConfirmResponse(result routedto.RouteSyncConfirmResult) routev1.RouteSyncConfirmResp {
	return routev1.RouteSyncConfirmResp{
		Code: result.Code,
		Result: &routev1.RouteSyncResultResp{
			RouteId:                 result.Result.RouteId,
			RouteName:               result.Result.RouteName,
			OperationId:             result.Result.OperationId,
			Code:                    result.Result.Code,
			Error:                   result.Result.Error,
			FileCommit:              result.Result.FileCommit,
			ConfigurationMatch:      result.Result.ConfigurationMatch,
			CertificateVerification: result.Result.CertificateVerification,
			Recovery:                result.Result.Recovery,
			Cleanup:                 result.Result.Cleanup,
		},
	}
}

func routeSyncRuleResponse(rule *routedto.RouteSyncRule) *routev1.RouteSyncRuleResp {
	if rule == nil {
		return nil
	}
	return &routev1.RouteSyncRuleResp{Protocol: rule.Protocol, Match: rule.Match, Target: rule.Target}
}

func routeStatusCheckResponse(result routedto.RouteStatusCheckResult) routev1.RouteStatusCheckResp {
	items := make([]*routev1.RouteStatusCheckItemResp, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, &routev1.RouteStatusCheckItemResp{
			RouteId:         item.RouteId,
			RouteName:       item.RouteName,
			Protocol:        item.Protocol,
			RecordedEnabled: item.RecordedEnabled,
			SyncStatus:      item.SyncStatus,
			RuntimeStatus:   item.RuntimeStatus,
			ExpectedRule:    item.ExpectedRule,
			ObservedRule:    item.ObservedRule,
			Differences:     append([]string(nil), item.Differences...),
		})
	}
	return routev1.RouteStatusCheckResp{
		CheckedAt: transport.FormatTime(result.CheckedAt),
		Items:     items,
	}
}
