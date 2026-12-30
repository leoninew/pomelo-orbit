package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/spf13/cobra"
)

const maxDNSTokenStdinBytes = 64 * 1024

func dnsCommand(deps Dependencies) *cobra.Command {
	command := &cobra.Command{Use: "dns", Short: "Manage project Cloudflare DNS config, domains, zones, and records"}
	config := &cobra.Command{Use: "config", Short: "Inspect, set, or clear the project Cloudflare DNS API token"}
	config.AddCommand(
		dnsConfigGetCommand(deps),
		dnsConfigSetCommand(deps),
		dnsConfigClearCommand(deps),
	)
	domains := &cobra.Command{Use: "domains", Short: "List and enable or disable Cloudflare domains in project Domain Management"}
	domains.AddCommand(
		dnsDomainsListCommand(deps),
		dnsDomainsSetEnabledCommand(deps, true),
		dnsDomainsSetEnabledCommand(deps, false),
	)
	records := &cobra.Command{Use: "records", Short: "List, create, update, and delete Cloudflare DNS records"}
	records.AddCommand(
		dnsRecordsListCommand(deps),
		dnsRecordsCreateCommand(deps),
		dnsRecordsUpdateCommand(deps),
		dnsRecordsDeleteCommand(deps),
	)
	command.AddCommand(config, domains, dnsZonesCommand(deps), records)
	return command
}

func dnsConfigGetCommand(deps Dependencies) *cobra.Command {
	var project string
	var asJSON bool
	command := &cobra.Command{
		Use:   "get",
		Short: "Inspect project Cloudflare DNS API token configuration status (never prints plaintext token)",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		status, err := services.DNS.GetConfig(command.Context(), services.ActorId, projectId)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"config": dnsConfigJSON(status)})
		}
		return writeDNSConfigLine(command.OutOrStdout(), status)
	}
	return command
}

func dnsConfigSetCommand(deps Dependencies) *cobra.Command {
	var project, token string
	var tokenStdin, asJSON bool
	command := &cobra.Command{
		Use:   "set",
		Short: "Save or replace the project Cloudflare DNS API token",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&token, "token", "", "Cloudflare DNS API token (prefer --token-stdin to avoid shell history)")
	command.Flags().BoolVar(&tokenStdin, "token-stdin", false, "Read the Cloudflare DNS API token from standard input")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	command.RunE = func(command *cobra.Command, _ []string) error {
		tokenSet := command.Flags().Changed("token")
		if tokenSet == tokenStdin {
			return failure(command, apperror.New(apperror.KindValidation, "Specify exactly one of --token or --token-stdin"), asJSON)
		}
		rawToken := token
		if tokenStdin {
			data, err := io.ReadAll(io.LimitReader(command.InOrStdin(), maxDNSTokenStdinBytes+1))
			if err != nil {
				return failure(command, err, asJSON)
			}
			if len(data) > maxDNSTokenStdinBytes {
				return failure(command, apperror.New(apperror.KindValidation, "Token input exceeds maximum allowed size"), asJSON)
			}
			rawToken = strings.TrimSpace(string(data))
		}
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		status, err := services.DNS.UpdateToken(command.Context(), services.ActorId, projectId, rawToken)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"config": dnsConfigJSON(status)})
		}
		if _, err := fmt.Fprintf(command.OutOrStdout(), "Saved Cloudflare DNS API token for project %s.\n", project); err != nil {
			return err
		}
		if status.GatewayUsesDNS01 {
			_, err = fmt.Fprintln(command.OutOrStdout(), "Gateway currently uses DNS-01; redeploy the Gateway to apply the new token.")
			return err
		}
		return nil
	}
	return command
}

func dnsConfigClearCommand(deps Dependencies) *cobra.Command {
	var project string
	var asJSON bool
	command := &cobra.Command{
		Use:   "clear",
		Short: "Clear the project Cloudflare DNS API token (blocked while Gateway uses DNS-01)",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		status, err := services.DNS.ClearToken(command.Context(), services.ActorId, projectId)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"config": dnsConfigJSON(status)})
		}
		_, err = fmt.Fprintf(command.OutOrStdout(), "Cleared Cloudflare DNS API token for project %s.\n", project)
		return err
	}
	return command
}

func dnsDomainsListCommand(deps Dependencies) *cobra.Command {
	var project string
	var asJSON bool
	command := &cobra.Command{
		Use:   "list",
		Short: "List all Cloudflare domains accessible to the project token and any stale enabled entries",
		Args:  cobra.NoArgs,
	}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		domains, err := services.DNS.ListManagedDomains(command.Context(), services.ActorId, projectId)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			items := make([]map[string]any, 0, len(domains))
			for _, domain := range domains {
				items = append(items, dnsManagedDomainJSON(domain))
			}
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"domains": items})
		}
		for _, domain := range domains {
			if err := writeDNSManagedDomainLine(command.OutOrStdout(), domain); err != nil {
				return err
			}
		}
		return nil
	}
	return command
}

func dnsDomainsSetEnabledCommand(deps Dependencies, enabled bool) *cobra.Command {
	var project, zoneId string
	var asJSON bool
	use := "disable"
	short := "Disable a Cloudflare zone in project Domain Management (also removes stale unavailable entries)"
	if enabled {
		use = "enable"
		short = "Enable a Cloudflare zone in project Domain Management"
	}
	command := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().StringVar(&zoneId, "zone", "", "Cloudflare zone ID")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	_ = command.MarkFlagRequired("zone")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		domain, err := services.DNS.SetDomainEnabled(command.Context(), services.ActorId, projectId, zoneId, enabled)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"domain": dnsManagedDomainJSON(domain)})
		}
		return writeDNSManagedDomainLine(command.OutOrStdout(), domain)
	}
	return command
}

func dnsZonesCommand(deps Dependencies) *cobra.Command {
	var project string
	var asJSON bool
	command := &cobra.Command{Use: "zones", Short: "List Cloudflare DNS zones enabled in Domain Management for a project", Args: cobra.NoArgs}
	command.Flags().StringVar(&project, "project", "", "Exact project code")
	command.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	_ = command.MarkFlagRequired("project")
	command.RunE = func(command *cobra.Command, _ []string) error {
		services, projectId, closeServices, err := openProjectDNS(command.Context(), deps, project)
		if err != nil {
			return failure(command, err, asJSON)
		}
		defer closeServices()
		zones, err := services.DNS.ListZones(command.Context(), services.ActorId, projectId)
		if err != nil {
			return failure(command, err, asJSON)
		}
		if asJSON {
			items := make([]map[string]any, 0, len(zones))
			for _, zone := range zones {
				items = append(items, map[string]any{"id": zone.Id, "name": zone.Name})
			}
			return json.NewEncoder(command.OutOrStdout()).Encode(map[string]any{"zones": items})
		}
		for _, zone := range zones {
			if _, err := fmt.Fprintf(command.OutOrStdout(), "%s\t%s\n", zone.Id, zone.Name); err != nil {
				return err
			}
		}
		return nil
	}
	return command
}
