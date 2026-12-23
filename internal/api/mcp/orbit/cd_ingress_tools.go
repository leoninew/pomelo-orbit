package orbit

import (
	"context"
	"strings"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerGatewayTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_gateways", "List Gateway metadata in the selected Project through Orbit.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		gateways, err := c.deps.Gateway.ListGateways(ctx, c.actorUserId(), projectId, 1, 10000, "")
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(gateways.Items))
		for _, gateway := range gateways.Items {
			items = append(items, gatewayOutput(gateway))
		}
		return map[string]any{"gateways": items}, nil
	})

	addWriteTool(reg, "orbit_provision_gateway", "Prepare the selected Project's existing managed Gateway and return its stopped Service. Deploy it explicitly with orbit_deploy.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Gateway.ProvisionGateway(ctx, c.actorUserId(), gatewaydto.ProvisionGatewayInput{ProjectId: projectId})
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
		gateway, err := c.deps.Gateway.GatewayForUser(ctx, c.actorUserId(), projectId, input.GatewayId)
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
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if input.Name == nil && input.RestApiUrl == nil && input.RestApiHostUrl == nil && input.RestReadyTimeoutSeconds == nil && input.InternalDomain == nil && input.ExternalDomain == nil && input.DefaultEntrypoint == nil && input.TLSMode == nil && input.AcmeProfile == nil && input.AcmeEmail == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Gateway field must be supplied")
		}
		gateway, err := c.deps.Gateway.UpdateGateway(ctx, c.actorUserId(), projectId, input.GatewayId, gatewaydto.GatewayUpdateInput{Name: input.Name, RestApiUrl: input.RestApiUrl, RestApiHostUrl: input.RestApiHostUrl, RestReadyTimeoutSeconds: input.RestReadyTimeoutSeconds, InternalDomain: input.InternalDomain, ExternalDomain: input.ExternalDomain, DefaultEntrypoint: input.DefaultEntrypoint, TLSMode: input.TLSMode, AcmeProfile: input.AcmeProfile, AcmeEmail: input.AcmeEmail})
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

func (c *core) registerDNSTools(reg toolRegistry) {
	addReadTool(reg, "orbit_get_dns_config", "Inspect the selected Project's Cloudflare DNS API token configuration status without exposing the plaintext token. Reports provider, configured, gateway_uses_dns01, and updated_at. No Environment or Gateway is required.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		status, err := c.deps.DNS.GetConfig(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"config": dnsConfigOutput(status)}, nil
	})
	addReadTool(reg, "orbit_list_dns_domains", "List all Cloudflare Zones accessible to the selected Project's Cloudflare DNS API token together with any locally enabled Zones no longer accessible upstream, including enabled and available flags. No Environment or Gateway is required.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		domains, err := c.deps.DNS.ListManagedDomains(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(domains))
		for _, domain := range domains {
			items = append(items, dnsManagedDomainOutput(domain))
		}
		return map[string]any{"domains": items}, nil
	})
	addWriteTool(reg, "orbit_set_dns_domain_enabled", "Enable or disable a Cloudflare Zone in the selected Project's Domain Management whitelist. Enabling verifies the Zone against Cloudflare; disabling also removes stale Zones no longer accessible upstream. No Environment or Gateway is required.", func(ctx context.Context, input struct {
		ZoneId  string `json:"zone_id"`
		Enabled *bool  `json:"enabled"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if input.Enabled == nil {
			return nil, apperror.New(apperror.KindValidation, "enabled is required")
		}
		domain, err := c.deps.DNS.SetDomainEnabled(ctx, c.actorUserId(), projectId, input.ZoneId, *input.Enabled)
		if err != nil {
			return nil, err
		}
		return writeResult("set_dns_domain_enabled", map[string]string{"zone_id": domain.Id}, map[string]any{"domain": dnsManagedDomainOutput(domain)}), nil
	})
	addReadTool(reg, "orbit_list_dns_zones", "List Cloudflare Zones enabled in Domain Management for the selected Project and still accessible to the project's Cloudflare DNS API token. Requires Zone Read permission; no Environment or Gateway is needed.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		zones, err := c.deps.DNS.ListZones(ctx, c.actorUserId(), projectId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(zones))
		for _, zone := range zones {
			items = append(items, map[string]any{
				"id":         zone.Id,
				"name":       zone.Name,
				"status":     zone.Status,
				"updated_at": formatTime(zone.UpdatedAt),
			})
		}
		return map[string]any{"zones": items}, nil
	})
	addReadTool(reg, "orbit_list_dns_records", "List DNS records in an enabled Cloudflare Zone using the selected Project's Cloudflare DNS API token. Fails with dns_zone_not_enabled if the Zone is not enabled in Domain Management. Optionally filter by type (comma-separated DNS record types such as A,CNAME,TXT); omit type to list all records. Read current values before updating a record. No Environment or Gateway is required.", func(ctx context.Context, input struct {
		ZoneId  string `json:"zone_id"`
		Type    string `json:"type,omitempty"`
		Search  string `json:"search,omitempty"`
		Page    int    `json:"page,omitempty"`
		PerPage int    `json:"per_page,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if input.Page == 0 {
			input.Page = 1
		}
		if input.PerPage == 0 {
			input.PerPage = 20
		}
		var recordTypes []string
		if strings.TrimSpace(input.Type) != "" {
			for _, part := range strings.Split(input.Type, ",") {
				recordTypes = append(recordTypes, strings.TrimSpace(part))
			}
		}
		result, err := c.deps.DNS.ListRecords(ctx, c.actorUserId(), projectId, input.ZoneId, recordTypes, input.Search, input.Page, input.PerPage)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(result.Items))
		for _, record := range result.Items {
			items = append(items, dnsRecordOutput(record))
		}
		return map[string]any{"records": items, "total": result.Total, "page": result.Page, "per_page": result.PerPage}, nil
	})
	addWriteTool(reg, "orbit_create_dns_record", "Create a Cloudflare A or CNAME record in a Zone enabled in Domain Management. Fails with dns_zone_not_enabled if disabled. This writes external DNS immediately; do not retry blindly after a timeout. No Environment or Gateway is required.", func(ctx context.Context, input struct {
		ZoneId  string `json:"zone_id"`
		Name    string `json:"name"`
		Type    string `json:"type"`
		Content string `json:"content"`
		TTL     int    `json:"ttl"`
		Proxied bool   `json:"proxied"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		record, err := c.deps.DNS.CreateRecord(ctx, c.actorUserId(), projectId, input.ZoneId, dnsdto.CreateRecordInput{Name: input.Name, Type: input.Type, UpdateRecordInput: dnsdto.UpdateRecordInput{Content: input.Content, TTL: input.TTL, Proxied: input.Proxied}})
		if err != nil {
			return nil, err
		}
		return writeResult("create_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": record.Id}, map[string]any{"record": dnsRecordOutput(record)}), nil
	})
	addWriteTool(reg, "orbit_delete_dns_record", "Delete an existing Cloudflare A or CNAME record in a Zone enabled in Domain Management. Fails with dns_zone_not_enabled if disabled. Confirm the target with the user before deletion. This immediately changes external DNS; do not retry blindly after a timeout. No Environment or Gateway is required.", func(ctx context.Context, input struct {
		ZoneId   string `json:"zone_id"`
		RecordId string `json:"record_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.DNS.DeleteRecord(ctx, c.actorUserId(), projectId, input.ZoneId, input.RecordId); err != nil {
			return nil, err
		}
		return writeResult("delete_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": input.RecordId}, nil), nil
	})
	addWriteTool(reg, "orbit_update_dns_record", "Modify an existing Cloudflare A or CNAME record's content, TTL and proxy status in a Zone enabled in Domain Management. Fails with dns_zone_not_enabled if disabled. Keeps name and type unchanged. ttl=1 means automatic; enabling proxy forces automatic TTL. This writes external DNS immediately; do not retry blindly after a timeout. No Environment or Gateway is required.", func(ctx context.Context, input struct {
		ZoneId   string `json:"zone_id"`
		RecordId string `json:"record_id"`
		Content  string `json:"content"`
		TTL      int    `json:"ttl"`
		Proxied  bool   `json:"proxied"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		record, err := c.deps.DNS.UpdateRecord(ctx, c.actorUserId(), projectId, input.ZoneId, input.RecordId, dnsdto.UpdateRecordInput{Content: input.Content, TTL: input.TTL, Proxied: input.Proxied})
		if err != nil {
			return nil, err
		}
		return writeResult("update_dns_record", map[string]string{"zone_id": input.ZoneId, "record_id": input.RecordId}, map[string]any{"record": dnsRecordOutput(record)}), nil
	})
}

func dnsConfigOutput(status dnsdto.ConfigStatus) map[string]any {
	return map[string]any{
		"provider":           status.Provider,
		"configured":         status.Configured,
		"gateway_uses_dns01": status.GatewayUsesDNS01,
		"updated_at":         formatTime(status.UpdatedAt),
	}
}

func dnsManagedDomainOutput(domain dnsdto.ManagedDomain) map[string]any {
	return map[string]any{
		"id":         domain.Id,
		"name":       domain.Name,
		"status":     domain.Status,
		"account_id": domain.AccountId,
		"enabled":    domain.Enabled,
		"available":  domain.Available,
		"updated_at": formatTime(domain.UpdatedAt),
	}
}

func dnsRecordOutput(record dnsdto.Record) map[string]any {
	return map[string]any{"id": record.Id, "name": record.Name, "type": record.Type, "content": record.Content, "ttl": record.TTL, "proxied": record.Proxied, "proxiable": record.Proxiable}
}
