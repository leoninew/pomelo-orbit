package orbit

import (
	"context"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (c *core) registerGatewayTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_gateways", "List Gateway metadata in the selected Project through Orbit.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		gateways, err := c.deps.Gateway.ListGateways(ctx, c.deps.ActorUserId, projectId, 1, 10000, "")
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(gateways.Items))
		for _, gateway := range gateways.Items {
			items = append(items, gatewayOutput(gateway))
		}
		return map[string]any{"gateways": items}, nil
	})

	addExternalWriteTool(reg, "orbit_provision_gateway", "Prepare the selected Project's existing managed Gateway and return its stopped Service. Deploy it explicitly with orbit_deploy.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Gateway.ProvisionGateway(ctx, c.deps.ActorUserId, gatewaydto.ProvisionGatewayInput{ProjectId: projectId})
		if err != nil {
			return nil, err
		}
		return provisionGatewayOutput(result), nil
	})

	addReadTool(reg, "orbit_get_gateway", "Read one Gateway and its Application metadata through Orbit.", func(ctx context.Context, input struct {
		GatewayId string `json:"gateway_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		gateway, err := c.deps.Gateway.GatewayForUser(ctx, c.deps.ActorUserId, projectId, input.GatewayId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"gateway": gatewayOutput(gateway)}, nil
	})

	addWriteTool(reg, "orbit_update_gateway", "Update an Orbit-managed Gateway configuration through Orbit.", func(ctx context.Context, input struct {
		GatewayId               string  `json:"gateway_id"`
		Name                    *string `json:"name,omitempty"`
		RestApiUrl              *string `json:"rest_api_url,omitempty"`
		RestApiHostUrl          *string `json:"rest_api_host_url,omitempty"`
		RestReadyTimeoutSeconds *int    `json:"rest_ready_timeout_seconds,omitempty"`
		InternalDomain          *string `json:"internal_domain,omitempty"`
		ExternalDomain          *string `json:"external_domain,omitempty"`
		DefaultEntrypoint       *string `json:"default_entrypoint,omitempty"`
		TLSMode                 *string `json:"tls_mode,omitempty"`
		AcmeProfile             *string `json:"acme_profile,omitempty"`
		AcmeEmail               *string `json:"acme_email,omitempty"`
		DNSApiToken             *string `json:"dns_api_token,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if input.Name == nil && input.RestApiUrl == nil && input.RestApiHostUrl == nil && input.RestReadyTimeoutSeconds == nil && input.InternalDomain == nil && input.ExternalDomain == nil && input.DefaultEntrypoint == nil && input.TLSMode == nil && input.AcmeProfile == nil && input.AcmeEmail == nil && input.DNSApiToken == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Gateway field must be supplied")
		}
		gateway, err := c.deps.Gateway.UpdateGateway(ctx, c.deps.ActorUserId, projectId, input.GatewayId, gatewaydto.GatewayUpdateInput{Name: input.Name, RestApiUrl: input.RestApiUrl, RestApiHostUrl: input.RestApiHostUrl, RestReadyTimeoutSeconds: input.RestReadyTimeoutSeconds, InternalDomain: input.InternalDomain, ExternalDomain: input.ExternalDomain, DefaultEntrypoint: input.DefaultEntrypoint, TLSMode: input.TLSMode, AcmeProfile: input.AcmeProfile, AcmeEmail: input.AcmeEmail, DNSApiToken: input.DNSApiToken})
		if err != nil {
			return nil, err
		}
		return writeResult("update_gateway", map[string]string{"gateway_id": input.GatewayId, "application_id": input.GatewayId}, map[string]any{"gateway": gatewayOutput(gateway)}), nil
	})
}

func (c *core) registerRouteTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_delete_route", "Delete a disabled Route.", func(ctx context.Context, input routeIdInput) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Route.DeleteRoute(ctx, c.deps.ActorUserId, projectId, input.RouteId); err != nil {
			return nil, err
		}
		return writeResult("delete_route", map[string]string{"route_id": input.RouteId}, nil), nil
	})
	addWriteTool(reg, "orbit_upload_route_cert", "Save a manual certificate and private key for an HTTP Route. Publish the change via Route sync.", func(ctx context.Context, input struct {
		RouteId string `json:"route_id"`
		CertPEM string `json:"cert_pem"`
		CertKey string `json:"cert_key"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.UploadRouteCert(ctx, c.deps.ActorUserId, projectId, input.RouteId, input.CertPEM, input.CertKey)
		if err != nil {
			return nil, err
		}
		return routeWriteResult("upload_route_cert", route), nil
	})
	addWriteTool(reg, "orbit_enable_route_letsencrypt", "Configure Let's Encrypt for an HTTP Route using an http or dns challenge.", func(ctx context.Context, input struct {
		RouteId   string `json:"route_id"`
		Challenge string `json:"challenge"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.EnableRouteLetsEncrypt(ctx, c.deps.ActorUserId, projectId, input.RouteId, input.Challenge)
		if err != nil {
			return nil, err
		}
		return routeWriteResult("enable_route_letsencrypt", route), nil
	})
	addExternalWriteTool(reg, "orbit_enable_route_mkcert", "Generate and save a local mkcert certificate for an HTTP Route.", func(ctx context.Context, input routeIdInput) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.EnableRouteMkcert(ctx, c.deps.ActorUserId, projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return routeWriteResult("enable_route_mkcert", route), nil
	})
	addWriteTool(reg, "orbit_disable_route_https", "Clear the Route's HTTPS settings. Publish the change via Route sync.", func(ctx context.Context, input routeIdInput) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.DisableRouteHTTPS(ctx, c.deps.ActorUserId, projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return routeWriteResult("disable_route_https", route), nil
	})
	addReadTool(reg, "orbit_list_traefik_routes", "List live routers from the selected Gateway's Traefik API.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		routers, err := c.deps.Route.ListTraefikRoutes(ctx, c.deps.ActorUserId, projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(routers))
		for _, router := range routers {
			items = append(items, map[string]any{"name": router.Name, "protocol": router.Protocol, "provider": router.Provider, "status": router.Status, "rule": router.Rule, "service": router.Service, "entrypoints": router.Entrypoints, "tls": router.TLS, "tls_config": router.TLSConfig})
		}
		return map[string]any{"routes": items}, nil
	})
	addReadTool(reg, "orbit_get_traefik_route_config", "Read the selected Gateway's dashboard route and domain configuration.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		config, err := c.deps.Route.TraefikRouteConfig(ctx, c.deps.ActorUserId, projectId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"dashboard_domain": config.DashboardDomain, "https_enabled": config.HTTPSEnabled, "internal_domain": config.InternalDomain, "external_domain": config.ExternalDomain}, nil
	})
	addReadTool(reg, "orbit_list_routes", "List custom HTTP and TCP Routes in the selected Project. Read a selected Route with orbit_get_route before changing it.", func(ctx context.Context, input struct {
		Page    int    `json:"page,omitempty"`
		PerPage int    `json:"per_page,omitempty"`
		Search  string `json:"search,omitempty"`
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
		routes, err := c.deps.Route.ListRoutes(ctx, c.deps.ActorUserId, projectId, page, perPage, input.Search)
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
		route, err := c.deps.Route.RouteForUser(ctx, c.deps.ActorUserId, projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"route": routeOutput(route)}, nil
	})

	addWriteTool(reg, "orbit_create_route", "Create a custom Route using the Route form fields. HTTP accepts an optional path_prefix (default /) and requires either a managed HTTP target (service_id, component_name, endpoint_protocol, endpoint_container_port) or custom target_url. TCP requires a managed TCP target and listen_port; it cannot use path_prefix or target_url.", func(ctx context.Context, input struct {
		Name                  string `json:"name"`
		Protocol              string `json:"protocol"`
		Domain                string `json:"domain"`
		PathPrefix            string `json:"path_prefix,omitempty"`
		TargetUrl             string `json:"target_url,omitempty"`
		ListenPort            *int   `json:"listen_port,omitempty"`
		ServiceId             string `json:"service_id,omitempty"`
		ComponentName         string `json:"component_name,omitempty"`
		EndpointProtocol      string `json:"endpoint_protocol,omitempty"`
		EndpointContainerPort *int   `json:"endpoint_container_port,omitempty"`
		Enabled               bool   `json:"enabled,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.CreateRoute(ctx, c.deps.ActorUserId, projectId, routedto.RouteCreateInput{
			Name: input.Name, Protocol: input.Protocol, Domain: input.Domain, PathPrefix: input.PathPrefix,
			TargetUrl: input.TargetUrl, ListenPort: input.ListenPort, ServiceId: input.ServiceId,
			ComponentName: input.ComponentName, EndpointProtocol: input.EndpointProtocol,
			EndpointContainerPort: input.EndpointContainerPort, Enabled: input.Enabled,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("create_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addWriteTool(reg, "orbit_update_route", "Update a custom Route with the Route form fields. Supply only fields that change. To change an HTTP Route from a managed target to custom target_url, set service_id, component_name, and endpoint_protocol to empty strings; to switch protocol, provide the required target fields for the destination protocol.", func(ctx context.Context, input struct {
		RouteId               string  `json:"route_id"`
		Name                  *string `json:"name,omitempty"`
		Protocol              *string `json:"protocol,omitempty"`
		Domain                *string `json:"domain,omitempty"`
		PathPrefix            *string `json:"path_prefix,omitempty"`
		TargetUrl             *string `json:"target_url,omitempty"`
		ListenPort            *int    `json:"listen_port,omitempty"`
		ServiceId             *string `json:"service_id,omitempty"`
		ComponentName         *string `json:"component_name,omitempty"`
		EndpointProtocol      *string `json:"endpoint_protocol,omitempty"`
		EndpointContainerPort *int    `json:"endpoint_container_port,omitempty"`
		Enabled               *bool   `json:"enabled,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		route, err := c.deps.Route.UpdateRoute(ctx, c.deps.ActorUserId, projectId, input.RouteId, routedto.RouteUpdateInput{
			Name: input.Name, Protocol: input.Protocol, Domain: input.Domain, PathPrefix: input.PathPrefix,
			TargetUrl: input.TargetUrl, ListenPort: input.ListenPort, ServiceId: input.ServiceId,
			ComponentName: input.ComponentName, EndpointProtocol: input.EndpointProtocol,
			EndpointContainerPort: input.EndpointContainerPort, Enabled: input.Enabled,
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
		route, err := c.deps.Route.EnableRoute(ctx, c.deps.ActorUserId, projectId, input.RouteId)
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
		route, err := c.deps.Route.DisableRoute(ctx, c.deps.ActorUserId, projectId, input.RouteId)
		if err != nil {
			return nil, err
		}
		return writeResult("disable_route", map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)}), nil
	})

	addReadTool(reg, "orbit_preview_route_sync", "Preview a publish/withdraw/skip list for selected Route files or the explicit project scope. Review the list and pass the frozen route_ids, changes, business_hash and publication_hash to orbit_confirm_route_sync after approval. Unknown files remain untouched.", func(ctx context.Context, input struct {
		Scope    string                 `json:"scope"`
		RouteIds []string               `json:"route_ids,omitempty"`
		Changes  []routeSyncChangeInput `json:"changes,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		preview, err := c.deps.Route.PreviewRouteSync(ctx, c.deps.ActorUserId, projectId, routedto.RouteSyncPreviewInput{Scope: input.Scope, RouteIds: input.RouteIds, Changes: routeSyncChangesInput(input.Changes)})
		if err != nil {
			return nil, err
		}
		return routeSyncPreviewOutput(projectId, preview), nil
	})

	addExternalWriteTool(reg, "orbit_confirm_route_sync", "Confirm reviewed Route files in the frozen preview order. Failed items are reported and subsequent items continue. Check the overall code and per-Route configuration and certificate results.", func(ctx context.Context, input struct {
		RouteIds        []string               `json:"route_ids"`
		PublicationHash string                 `json:"publication_hash"`
		Changes         []routeSyncChangeInput `json:"changes,omitempty"`
		BusinessHash    string                 `json:"business_hash"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Route.ConfirmRouteSync(ctx, c.deps.ActorUserId, projectId, routedto.RouteSyncConfirmInput{
			RouteIds:        input.RouteIds,
			PublicationHash: input.PublicationHash,
			Changes:         routeSyncChangesInput(input.Changes),
			BusinessHash:    input.BusinessHash,
		})
		if err != nil {
			return nil, err
		}
		return writeResult("confirm_route_sync", map[string]string{"project_id": projectId}, map[string]any{"code": result.Code, "results": result.Results}), nil
	})
}

type routeSyncChangeInput struct {
	RouteId string `json:"route_id"`
	Enabled *bool  `json:"enabled"`
}

type routeIdInput struct {
	RouteId string `json:"route_id"`
}

func routeWriteResult(operation string, route model.RouteView) map[string]any {
	return writeResult(operation, map[string]string{"route_id": route.Id}, map[string]any{"route": routeOutput(route)})
}

func routeSyncChangesInput(items []routeSyncChangeInput) []routedto.RouteSyncChange {
	changes := make([]routedto.RouteSyncChange, 0, len(items))
	for _, item := range items {
		changes = append(changes, routedto.RouteSyncChange{RouteId: item.RouteId, Enabled: item.Enabled})
	}
	return changes
}

func routeSyncPreviewOutput(projectId string, preview routedto.RouteSyncPreview) map[string]any {
	return map[string]any{
		"route_ids": preview.RouteIds, "publication_hash": preview.PublicationHash,
		"project_id": projectId, "business_hash": preview.BusinessHash, "items": preview.Items,
	}
}

func (c *core) registerDNSTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_dns_zones", "List Cloudflare Zones accessible to the selected Project environment's Gateway DNS token. Requires Zone Read permission; no running Gateway is needed.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		zones, err := c.deps.DNS.ListZones(ctx, c.deps.ActorUserId, projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(zones))
		for _, zone := range zones {
			items = append(items, map[string]any{"id": zone.Id, "name": zone.Name})
		}
		return map[string]any{"zones": items}, nil
	})
	addReadTool(reg, "orbit_list_dns_records", "List A or CNAME records in a Cloudflare Zone using the selected Project's Gateway DNS token. Read current values before updating a record.", func(ctx context.Context, input struct {
		ZoneId  string `json:"zone_id"`
		Type    string `json:"type"`
		Search  string `json:"search,omitempty"`
		Page    int    `json:"page,omitempty"`
		PerPage int    `json:"per_page,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if input.Page == 0 {
			input.Page = 1
		}
		if input.PerPage == 0 {
			input.PerPage = 20
		}
		result, err := c.deps.DNS.ListRecords(ctx, c.deps.ActorUserId, projectId, input.ZoneId, input.Type, input.Search, input.Page, input.PerPage)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(result.Items))
		for _, record := range result.Items {
			items = append(items, dnsRecordOutput(record))
		}
		return map[string]any{"records": items, "total": result.Total, "page": result.Page, "per_page": result.PerPage}, nil
	})
	addExternalWriteTool(reg, "orbit_create_dns_record", "Create a Cloudflare A or CNAME record. This writes external DNS immediately; do not retry blindly after a timeout.", func(ctx context.Context, input struct {
		ZoneId  string `json:"zone_id"`
		Name    string `json:"name"`
		Type    string `json:"type"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Proxied bool   `json:"proxied"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		record, err := c.deps.DNS.CreateRecord(ctx, c.deps.ActorUserId, projectId, input.ZoneId, dnsdto.CreateRecordInput{Name: input.Name, Type: input.Type, UpdateRecordInput: dnsdto.UpdateRecordInput{Content: input.Content, TTL: input.TTL, Proxied: input.Proxied}})
		if err != nil {
			return nil, err
		}
		return writeResult("create_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": record.Id}, map[string]any{"record": dnsRecordOutput(record)}), nil
	})
	addExternalWriteTool(reg, "orbit_delete_dns_record", "Delete an existing Cloudflare A or CNAME record. Confirm the target with the user before deletion. This immediately changes external DNS; do not retry blindly after a timeout.", func(ctx context.Context, input struct {
		ZoneId   string `json:"zone_id"`
		RecordId string `json:"record_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.DNS.DeleteRecord(ctx, c.deps.ActorUserId, projectId, input.ZoneId, input.RecordId); err != nil {
			return nil, err
		}
		return writeResult("delete_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": input.RecordId}, nil), nil
	})
	addExternalWriteTool(reg, "orbit_update_dns_record", "Modify an existing Cloudflare A or CNAME record's content, TTL and proxy status. Keeps name and type unchanged. ttl=1 means automatic; enabling proxy forces automatic TTL. This writes external DNS immediately; do not retry blindly after a timeout.", func(ctx context.Context, input struct {
		ZoneId   string `json:"zone_id"`
		RecordId string `json:"record_id"`
		Content  string `json:"content"`
		TTL      int    `json:"ttl"`
		Proxied  bool   `json:"proxied"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		record, err := c.deps.DNS.UpdateRecord(ctx, c.deps.ActorUserId, projectId, input.ZoneId, input.RecordId, dnsdto.UpdateRecordInput{Content: input.Content, TTL: input.TTL, Proxied: input.Proxied})
		if err != nil {
			return nil, err
		}
		return writeResult("update_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": input.RecordId}, map[string]any{"record": dnsRecordOutput(record)}), nil
	})
}

func dnsRecordOutput(record dnsdto.Record) map[string]any {
	return map[string]any{"id": record.Id, "name": record.Name, "type": record.Type, "content": record.Content, "ttl": record.TTL, "proxied": record.Proxied, "proxiable": record.Proxiable}
}
