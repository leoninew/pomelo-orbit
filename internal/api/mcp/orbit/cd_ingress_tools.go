package orbit

import (
	"context"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerRouteTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_delete_route", "Delete a disabled Route.", func(ctx context.Context, input routeIdInput) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Route.DeleteRoute(ctx, c.actorUserId(), projectId, input.RouteId); err != nil {
			return nil, err
		}
		return writeResult("delete_route", map[string]string{"route_id": input.RouteId}, nil), nil
	})
	addReadTool(reg, "orbit_list_traefik_routes", "List live routers from the selected Gateway's Traefik API.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		routers, err := c.deps.Route.ListTraefikRoutes(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(routers))
		for _, router := range routers {
			items = append(items, map[string]any{"name": router.Name, "protocol": router.Protocol, "provider": router.Provider, "status": router.Status, "rule": router.Rule, "service": router.Service, "entrypoints": router.Entrypoints, "tls": router.TLS, "tls_config": router.TLSConfig})
		}
		return map[string]any{"routes": items}, nil
	})
	addReadTool(reg, "orbit_get_traefik_route_config", "Read the selected Gateway's dashboard route, domain, and ACME availability configuration.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		config, err := c.deps.Route.TraefikRouteConfig(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"dashboard_domain":    config.DashboardDomain,
			"https_enabled":       config.HTTPSEnabled,
			"internal_domain":     config.InternalDomain,
			"external_domain":     config.ExternalDomain,
			"http01_available":    config.HTTP01Available,
			"dns01_available":     config.DNS01Available,
			"acme_challenge_hint": config.ACMEChallengeHint,
		}, nil
	})
	addReadTool(reg, "orbit_check_route_status", "Compare all DB Routes against the selected Gateway's live Traefik @file routers and services in one API round.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Route.CheckRouteStatus(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(result.Items))
		for _, item := range result.Items {
			items = append(items, map[string]any{
				"route_id":         item.RouteId,
				"route_name":       item.RouteName,
				"protocol":         item.Protocol,
				"recorded_enabled": item.RecordedEnabled,
				"sync_status":      item.SyncStatus,
				"runtime_status":   item.RuntimeStatus,
				"expected_rule":    item.ExpectedRule,
				"observed_rule":    item.ObservedRule,
				"differences":      item.Differences,
			})
		}
		return map[string]any{"checked_at": formatTime(result.CheckedAt), "items": items}, nil
	})
	addReadTool(reg, "orbit_list_routes", "List custom HTTP and TCP Routes in the selected Project. Filter optionally by status (enabled or disabled) or search. Read a selected Route with orbit_get_route before changing it.", func(ctx context.Context, input struct {
		Page    int    `json:"page,omitempty"`
		PerPage int    `json:"per_page,omitempty"`
		Search  string `json:"search,omitempty"`
		Status  string `json:"status,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		page, perPage := input.Page, input.PerPage
		if page == 0 {
			page = 1
		}
		if perPage == 0 {
			perPage = 100
		}
		routes, err := c.deps.Route.ListRoutes(ctx, c.actorUserId(), projectId, page, perPage, input.Search, input.Status)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(routes.Items))
		for _, route := range routes.Items {
			items = append(items, routeOutput(route))
		}
		return map[string]any{"routes": items, "total": routes.Total, "page": routes.Page, "per_page": routes.PerPage}, nil
	})

	addReadTool(reg, "orbit_get_route", "Read one custom HTTP or TCP Route before editing, enabling, or disabling it.", func(ctx context.Context, input struct {
		RouteId string `json:"route_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.RouteForUser(ctx, c.actorUserId(), projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"route": routeOutput(route)}, nil
	})

	addWriteTool(reg, "orbit_create_route", "Create a custom Route using the Route form fields, including unified HTTPS configuration (https_mode: http, letsencrypt_http, letsencrypt_dns, mkcert, or manual with pem_content). HTTP accepts an optional path_prefix (default /) and optional strip_prefix (only when path_prefix is not /) and requires either a managed HTTP target (service_id, component_name, endpoint_protocol, endpoint_container_port) or custom target_url. TCP requires a managed TCP target and listen_port; it cannot use path_prefix, strip_prefix, target_url, or HTTPS.", func(ctx context.Context, input struct {
		Name                  string `json:"name"`
		Protocol              string `json:"protocol"`
		Domain                string `json:"domain"`
		PathPrefix            string `json:"path_prefix,omitempty"`
		StripPrefix           bool   `json:"strip_prefix,omitempty"`
		TargetUrl             string `json:"target_url,omitempty"`
		ListenPort            *int   `json:"listen_port,omitempty"`
		ServiceId             string `json:"service_id,omitempty"`
		ComponentName         string `json:"component_name,omitempty"`
		EndpointProtocol      string `json:"endpoint_protocol,omitempty"`
		EndpointContainerPort *int   `json:"endpoint_container_port,omitempty"`
		Enabled               bool   `json:"enabled,omitempty"`
		HTTPSMode             string `json:"https_mode,omitempty"`
		PEMContent            string `json:"pem_content,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.CreateRoute(ctx, c.actorUserId(), projectId, routedto.RouteCreateInput{
			Name: input.Name, Protocol: input.Protocol, Domain: input.Domain, PathPrefix: input.PathPrefix, StripPrefix: input.StripPrefix,
			TargetUrl: input.TargetUrl, ListenPort: input.ListenPort, ServiceId: input.ServiceId,
			ComponentName: input.ComponentName, EndpointProtocol: input.EndpointProtocol,
			EndpointContainerPort: input.EndpointContainerPort, Enabled: input.Enabled,
			HTTPSMode: input.HTTPSMode, PEMContent: input.PEMContent,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addWriteTool(reg, "orbit_update_route", "Update a custom Route with the Route form fields and unified HTTPS configuration (https_mode, pem_content, regenerate_cert). Supply only fields that change. To change an HTTP Route from a managed target to custom target_url, set service_id, component_name, and endpoint_protocol to empty strings; to switch protocol, provide the required target fields for the destination protocol (set strip_prefix=false when switching to TCP or path_prefix=/).", func(ctx context.Context, input struct {
		RouteId               string  `json:"route_id"`
		Name                  *string `json:"name,omitempty"`
		Protocol              *string `json:"protocol,omitempty"`
		Domain                *string `json:"domain,omitempty"`
		PathPrefix            *string `json:"path_prefix,omitempty"`
		StripPrefix           *bool   `json:"strip_prefix,omitempty"`
		TargetUrl             *string `json:"target_url,omitempty"`
		ListenPort            *int    `json:"listen_port,omitempty"`
		ServiceId             *string `json:"service_id,omitempty"`
		ComponentName         *string `json:"component_name,omitempty"`
		EndpointProtocol      *string `json:"endpoint_protocol,omitempty"`
		EndpointContainerPort *int    `json:"endpoint_container_port,omitempty"`
		Enabled               *bool   `json:"enabled,omitempty"`
		HTTPSMode             *string `json:"https_mode,omitempty"`
		PEMContent            *string `json:"pem_content,omitempty"`
		RegenerateCert        *bool   `json:"regenerate_cert,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if input.Name == nil && input.Protocol == nil && input.Domain == nil && input.PathPrefix == nil &&
			input.StripPrefix == nil && input.TargetUrl == nil && input.ListenPort == nil && input.ServiceId == nil && input.ComponentName == nil &&
			input.EndpointProtocol == nil && input.EndpointContainerPort == nil && input.Enabled == nil &&
			input.HTTPSMode == nil && input.PEMContent == nil && input.RegenerateCert == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Route field must be supplied")
		}
		route, err := c.deps.Route.UpdateRoute(ctx, c.actorUserId(), projectId, input.RouteId, routedto.RouteUpdateInput{
			Name: input.Name, Protocol: input.Protocol, Domain: input.Domain, PathPrefix: input.PathPrefix, StripPrefix: input.StripPrefix,
			TargetUrl: input.TargetUrl, ListenPort: input.ListenPort, ServiceId: input.ServiceId,
			ComponentName: input.ComponentName, EndpointProtocol: input.EndpointProtocol,
			EndpointContainerPort: input.EndpointContainerPort, Enabled: input.Enabled,
			HTTPSMode: input.HTTPSMode, PEMContent: input.PEMContent, RegenerateCert: input.RegenerateCert,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("update_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addWriteTool(reg, "orbit_enable_route", "Enable one custom Route in business data. Explicitly preview and confirm Route sync to publish its owned file. For TCP, the target Gateway must already expose the selected listen_port.", func(ctx context.Context, input struct {
		RouteId string `json:"route_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.EnableRoute(ctx, c.actorUserId(), projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return writeResult("enable_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addWriteTool(reg, "orbit_disable_route", "Disable one custom Route in business data. Explicitly preview and confirm Route sync to withdraw its owned file.", func(ctx context.Context, input struct {
		RouteId string `json:"route_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.DisableRoute(ctx, c.actorUserId(), projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return writeResult("disable_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addReadTool(reg, "orbit_preview_route_sync", "Preview a publish/withdraw/skip plan for a single Route by route_id or for cleaning up an orphan Traefik route by orphan_route_name. Pass the returned item.route_id, item.business_hash, and item.publication_hash to orbit_confirm_route_sync after approval.", func(ctx context.Context, input struct {
		RouteId         string `json:"route_id,omitempty"`
		OrphanRouteName string `json:"orphan_route_name,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		preview, err := c.deps.Route.PreviewRouteSync(ctx, c.actorUserId(), projectId, routedto.RouteSyncPreviewInput{
			RouteId:         input.RouteId,
			OrphanRouteName: input.OrphanRouteName,
		})
		if err != nil {
			return nil, err
		}
		return routeSyncPreviewOutput(projectId, preview), nil
	})

	addWriteTool(reg, "orbit_confirm_route_sync", "Confirm publishing or withdrawing a single reviewed Route using the frozen route_id, business_hash, and publication_hash. Set force_overwrite=true to overwrite files of the Route that were modified externally (still preserving backup for rollback and refusing unregistered or other-Route files).", func(ctx context.Context, input struct {
		RouteId         string `json:"route_id"`
		BusinessHash    string `json:"business_hash"`
		PublicationHash string `json:"publication_hash"`
		ForceOverwrite  bool   `json:"force_overwrite,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Route.ConfirmRouteSync(ctx, c.actorUserId(), projectId, routedto.RouteSyncConfirmInput{
			RouteId:         input.RouteId,
			BusinessHash:    input.BusinessHash,
			PublicationHash: input.PublicationHash,
			ForceOverwrite:  input.ForceOverwrite,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("confirm_route_sync", map[string]string{"project_id": projectId, "route_id": input.RouteId}, map[string]any{"code": result.Code, "result": result.Result}), nil
	})
}

type routeIdInput struct {
	RouteId string `json:"route_id"`
}

func routeSyncPreviewOutput(projectId string, preview routedto.RouteSyncPreview) map[string]any {
	return map[string]any{
		"project_id": projectId,
		"item":       preview.Item,
	}
}
