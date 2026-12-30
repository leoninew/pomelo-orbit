package orbit

import (
	"context"
	"strings"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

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
