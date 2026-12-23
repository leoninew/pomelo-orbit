package handoversvc

import (
	"strings"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type packageIdMaps struct {
	applications map[string]string
	versions     map[string]string
	components   map[string]string
	services     map[string]string
}

func validatePackage(item handoverdto.Package) (packageIdMaps, error) {
	if item.Format != handoverdto.Format {
		return packageIdMaps{}, apperror.New(apperror.KindValidation, "Unsupported handover package format")
	}
	if item.Version != handoverdto.FormatVersion {
		return packageIdMaps{}, apperror.New(apperror.KindValidation, "Unsupported handover package version")
	}
	return sourceDefinitionIds(item)
}

func sourceDefinitionIds(item handoverdto.Package) (packageIdMaps, error) {
	maps := packageIdMaps{
		applications: make(map[string]string, len(item.Applications)),
		versions:     make(map[string]string),
		components:   make(map[string]string),
		services:     make(map[string]string, len(item.Services)+1),
	}
	for _, definition := range item.Applications {
		applicationId := definition.Application.Id
		if applicationId == "" {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Application definition id is required")
		}
		if _, exists := maps.applications[applicationId]; exists {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Application definition ids must be unique")
		}
		maps.applications[applicationId] = ""
		if len(definition.Versions) == 0 {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Application definition requires a Version")
		}
		for _, version := range definition.Versions {
			versionId := version.Version.Id
			if versionId == "" {
				return packageIdMaps{}, apperror.New(apperror.KindValidation, "Version definition id is required")
			}
			if _, exists := maps.versions[versionId]; exists {
				return packageIdMaps{}, apperror.New(apperror.KindValidation, "Version definition ids must be unique")
			}
			maps.versions[versionId] = ""
			for _, component := range version.Components {
				componentId := component.Id
				if componentId == "" {
					return packageIdMaps{}, apperror.New(apperror.KindValidation, "Version Component definition id is required")
				}
				if _, exists := maps.components[componentId]; exists {
					return packageIdMaps{}, apperror.New(apperror.KindValidation, "Version Component definition ids must be unique")
				}
				maps.components[componentId] = ""
			}
		}
	}
	for _, definition := range item.Services {
		serviceId := definition.Service.Id
		if serviceId == "" {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service definition id is required")
		}
		if _, exists := maps.services[serviceId]; exists {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service definition ids must be unique")
		}
		if _, exists := maps.applications[definition.Service.ApplicationId]; !exists {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service definition Application is not in the package")
		}
		if _, exists := maps.versions[definition.Service.VersionId]; !exists {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service definition Version is not in the package")
		}
		for _, component := range definition.Components {
			if _, exists := maps.components[component.SourceVersionComponentId]; !exists {
				return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service Component definition is not in the package")
			}
		}
		maps.services[serviceId] = ""
	}
	if item.Gateway != nil {
		gatewayServiceId := item.Gateway.RuntimeService.Service.Id
		if gatewayServiceId != "" {
			if _, exists := maps.services[gatewayServiceId]; exists {
				return packageIdMaps{}, apperror.New(apperror.KindValidation, "Service definition ids must be unique")
			}
			maps.services[gatewayServiceId] = ""
		}
	}
	if item.Gateway != nil && (item.Gateway.Config.AcmeProfile == "dns" || item.Gateway.Config.AcmeProfile == "http-dns") {
		if !hasHandoverDNSToken(item.DNS) {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Project Cloudflare DNS API token is required when Gateway ACME profile uses DNS-01")
		}
	}
	for _, definition := range item.Routes {
		if definition.Route.CertType == "letsencrypt" && definition.Route.AcmeChallenge == "dns" {
			if !hasHandoverDNSToken(item.DNS) {
				return packageIdMaps{}, apperror.New(apperror.KindValidation, "Route "+definition.Route.Name+" requires a project Cloudflare DNS API token")
			}
		}
		if definition.Route.ServiceId == nil || *definition.Route.ServiceId == "" {
			continue
		}
		if _, exists := maps.services[*definition.Route.ServiceId]; !exists {
			return packageIdMaps{}, apperror.New(apperror.KindValidation, "Route Service is not in the package")
		}
	}
	return maps, nil
}

func hasHandoverDNSToken(dns *handoverdto.DNSDefinition) bool {
	if dns == nil {
		return false
	}
	return strings.TrimSpace(dns.ApiToken) != "" || strings.TrimSpace(dns.EncryptedApiToken) != ""
}

func validateRouteForExport(route model.Route, exportedServiceIds map[string]struct{}, gateway *gatewaydto.GatewayDefinition, dns *handoverdto.DNSDefinition) error {
	if route.ServiceId != nil && *route.ServiceId != "" {
		if _, exists := exportedServiceIds[*route.ServiceId]; !exists {
			return apperror.New(apperror.KindValidation, "Route "+route.Name+" references a Service that is unavailable for export")
		}
	}
	if route.CertType != "letsencrypt" {
		return nil
	}
	if gateway == nil {
		return apperror.New(apperror.KindValidation, "Route "+route.Name+" requires a Gateway for Let's Encrypt")
	}
	switch route.AcmeChallenge {
	case "http":
		if gateway.Config.AcmeProfile == "http" || gateway.Config.AcmeProfile == "http-dns" {
			return nil
		}
		return apperror.New(apperror.KindValidation, "Route "+route.Name+" requires the Gateway http or http-dns ACME profile")
	case "dns":
		if gateway.Config.AcmeProfile != "dns" && gateway.Config.AcmeProfile != "http-dns" {
			return apperror.New(apperror.KindValidation, "Route "+route.Name+" requires the Gateway dns or http-dns ACME profile")
		}
		if !hasHandoverDNSToken(dns) {
			return apperror.New(apperror.KindValidation, "Route "+route.Name+" requires a project Cloudflare DNS API token")
		}
		return nil
	default:
		return apperror.New(apperror.KindValidation, "Route "+route.Name+" has an invalid Let's Encrypt challenge")
	}
}
