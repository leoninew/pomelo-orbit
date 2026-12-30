package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	"github.com/spf13/cobra"
)

func dnsRecordsListCommand(deps Dependencies) *cobra.Command {
	var project, zoneId, search string
	var rawTypes []string
	var page, perPage int
	var asJSON bool
	command := &cobra.Command{Use: "list", Short: "List Cloudflare DNS records in an enabled zone (requires Domain Management whitelist)", Args: cobra.NoArgs}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&zoneId, "zone", "", "Cloudflare zone ID")
	command.Flags().StringSliceVar(&rawTypes, "type", nil, "Filter by record type (comma-separated or repeated, e.g. A,CNAME)")
	command.Flags().StringVar(&search, "search", "", "Filter by record name or content")
	command.Flags().IntVar(&page, "page", 1, "Page number (>= 1)")
	command.Flags().IntVar(&perPage, "per-page", 50, "Records per page (1-100)")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	_ = command.MarkFlagRequired("zone")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		result, err := services.DNS.ListRecords(command.Context(), services.ActorId, projectId, zoneId, parseRecordTypes(rawTypes), search, page, perPage)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			items := make([]map[string]any, 0, len(result.Items))
			for _, record := range result.Items {
				items = append(items, dnsRecordJSON(record))
			}
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{
				"records":  items,
				"total":    result.Total,
				"page":     result.Page,
				"per_page": result.PerPage,
			})
		}
		for _, record := range result.Items {
			if err := writeDNSRecordLine(command.OutOrStdout(), record); err != nil {
				return err
			}
		}
		return nil
	}
	return command
}

func dnsRecordsCreateCommand(deps Dependencies) *cobra.Command {
	var project, zoneId, name, recordType, content string
	var ttl int
	var proxied, asJSON bool
	command := &cobra.Command{
		Use:   "create",
		Short: "Create a Cloudflare A or CNAME record in an enabled zone (writes external DNS immediately)",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&zoneId, "zone", "", "Cloudflare zone ID")
	command.Flags().StringVar(&name, "name", "", "DNS record name")
	command.Flags().StringVar(&recordType, "type", "", "DNS record type (A or CNAME)")
	command.Flags().StringVar(&content, "content", "", "Record content (IPv4 address or target hostname)")
	command.Flags().IntVar(&ttl, "ttl", 1, "TTL in seconds (1 for automatic; forced to 1 when --proxied)")
	command.Flags().BoolVar(&proxied, "proxied", false, "Enable Cloudflare proxy (forces automatic TTL)")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	_ = command.MarkFlagRequired("zone")
	_ = command.MarkFlagRequired("name")
	_ = command.MarkFlagRequired("type")
	_ = command.MarkFlagRequired("content")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		record, err := services.DNS.CreateRecord(command.Context(), services.ActorId, projectId, zoneId, dnsdto.CreateRecordInput{
			Name: name,
			Type: recordType,
			UpdateRecordInput: dnsdto.UpdateRecordInput{
				Content: content,
				TTL:     ttl,
				Proxied: proxied,
			},
		})
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"record": dnsRecordJSON(record)})
		}
		return writeDNSRecordLine(command.OutOrStdout(), record)
	}
	return command
}

func dnsRecordsUpdateCommand(deps Dependencies) *cobra.Command {
	var project, zoneId, recordId, content string
	var ttl int
	var proxied, asJSON bool
	command := &cobra.Command{
		Use:   "update",
		Short: "Update a Cloudflare A or CNAME record in an enabled zone (writes external DNS immediately)",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&zoneId, "zone", "", "Cloudflare zone ID")
	command.Flags().StringVar(&recordId, "record", "", "Cloudflare DNS record ID")
	command.Flags().StringVar(&content, "content", "", "Record content (IPv4 address or target hostname)")
	command.Flags().IntVar(&ttl, "ttl", 1, "TTL in seconds (1 for automatic; forced to 1 when --proxied)")
	command.Flags().BoolVar(&proxied, "proxied", false, "Enable Cloudflare proxy (forces automatic TTL)")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	_ = command.MarkFlagRequired("zone")
	_ = command.MarkFlagRequired("record")
	_ = command.MarkFlagRequired("content")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		record, err := services.DNS.UpdateRecord(command.Context(), services.ActorId, projectId, zoneId, recordId, dnsdto.UpdateRecordInput{
			Content: content,
			TTL:     ttl,
			Proxied: proxied,
		})
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"record": dnsRecordJSON(record)})
		}
		return writeDNSRecordLine(command.OutOrStdout(), record)
	}
	return command
}

func dnsRecordsDeleteCommand(deps Dependencies) *cobra.Command {
	var project, zoneId, recordId string
	var asJSON bool
	command := &cobra.Command{
		Use:   "delete",
		Short: "Delete a Cloudflare A or CNAME record in an enabled zone (writes external DNS immediately)",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&zoneId, "zone", "", "Cloudflare zone ID")
	command.Flags().StringVar(&recordId, "record", "", "Cloudflare DNS record ID")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	_ = command.MarkFlagRequired("zone")
	_ = command.MarkFlagRequired("record")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		if err := services.DNS.DeleteRecord(command.Context(), services.ActorId, projectId, zoneId, recordId); err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{
				"deleted":   true,
				"zone_id":   zoneId,
				"record_id": recordId,
			})
		}
		_, err = fmt.Fprintf(command.OutOrStdout(), "Deleted DNS record %s in zone %s.\n", recordId, zoneId)
		return err
	}
	return command
}

func openProjectDNS(ctx context.Context, deps Dependencies, projectCode string) (Services, string, func(), error) {
	services, closeServices, err := deps.Open(ctx)
	if err != nil {
		return Services{}, "", nil, err
	}
	if services.Projects == nil || services.DNS == nil {
		closeServices()
		return Services{}, "", nil, errors.New("DNS services are not configured")
	}
	projectId, err := services.Projects.ProjectIdByCode(ctx, projectCode)
	if err != nil {
		closeServices()
		return Services{}, "", nil, err
	}
	return services, projectId, closeServices, nil
}

func parseRecordTypes(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	values := make([]string, 0, len(raw))
	for _, entry := range raw {
		for _, part := range strings.Split(entry, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				values = append(values, trimmed)
			}
		}
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func formatDNSTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func writeDNSConfigLine(output io.Writer, status dnsdto.ConfigStatus) error {
	updatedAt := formatDNSTime(status.UpdatedAt)
	if updatedAt == "" {
		updatedAt = "-"
	}
	_, err := fmt.Fprintf(output, "%s\t%t\t%t\t%s\n", status.Provider, status.Configured, status.GatewayUsesDNS01, updatedAt)
	return err
}

func dnsConfigJSON(status dnsdto.ConfigStatus) map[string]any {
	return map[string]any{
		"provider":           status.Provider,
		"configured":         status.Configured,
		"gateway_uses_dns01": status.GatewayUsesDNS01,
		"updated_at":         formatDNSTime(status.UpdatedAt),
	}
}

func writeDNSManagedDomainLine(output io.Writer, domain dnsdto.ManagedDomain) error {
	name := domain.Name
	if name == "" {
		name = "-"
	}
	status := domain.Status
	if status == "" {
		status = "-"
	}
	updatedAt := formatDNSTime(domain.UpdatedAt)
	if updatedAt == "" {
		updatedAt = "-"
	}
	_, err := fmt.Fprintf(output, "%s\t%s\t%s\t%t\t%t\t%s\n", domain.Id, name, status, domain.Enabled, domain.Available, updatedAt)
	return err
}

func dnsManagedDomainJSON(domain dnsdto.ManagedDomain) map[string]any {
	return map[string]any{
		"id":         domain.Id,
		"name":       domain.Name,
		"status":     domain.Status,
		"account_id": domain.AccountId,
		"enabled":    domain.Enabled,
		"available":  domain.Available,
		"updated_at": formatDNSTime(domain.UpdatedAt),
	}
}

func writeDNSRecordLine(output io.Writer, record dnsdto.Record) error {
	_, err := fmt.Fprintf(output, "%s\t%s\t%s\t%s\t%d\t%t\t%t\n", record.Id, record.Name, record.Type, record.Content, record.TTL, record.Proxied, record.Proxiable)
	return err
}

func dnsRecordJSON(record dnsdto.Record) map[string]any {
	return map[string]any{
		"id":        record.Id,
		"name":      record.Name,
		"type":      record.Type,
		"content":   record.Content,
		"ttl":       record.TTL,
		"proxied":   record.Proxied,
		"proxiable": record.Proxiable,
	}
}
