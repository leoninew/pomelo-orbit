package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"gopkg.in/yaml.v3"
)

type dynamicRouter struct {
	Rule        string         `yaml:"rule"`
	Service     string         `yaml:"service"`
	EntryPoints []string       `yaml:"entryPoints"`
	Middlewares []string       `yaml:"middlewares,omitempty"`
	TLS         map[string]any `yaml:"tls"`
}
type dynamicMiddleware struct {
	StripPrefix *struct {
		Prefixes []string `yaml:"prefixes"`
	} `yaml:"stripPrefix,omitempty"`
}
type dynamicService struct {
	LoadBalancer struct {
		Servers []struct {
			URL     string `yaml:"url"`
			Address string `yaml:"address"`
		} `yaml:"servers"`
	} `yaml:"loadBalancer"`
}
type dynamicProtocol struct {
	Routers     map[string]dynamicRouter     `yaml:"routers"`
	Services    map[string]dynamicService    `yaml:"services"`
	Middlewares map[string]dynamicMiddleware `yaml:"middlewares,omitempty"`
}
type dynamicConfiguration struct {
	HTTP dynamicProtocol `yaml:"http"`
	TCP  dynamicProtocol `yaml:"tcp"`
}

func parseConfiguration(body []byte) (dynamicConfiguration, error) {
	var expected dynamicConfiguration
	if len(body) != 0 {
		if err := yaml.Unmarshal(body, &expected); err != nil {
			return expected, err
		}
		if len(expected.HTTP.Routers)+len(expected.TCP.Routers) != 1 {
			return expected, errors.New("route configuration must contain one router")
		}
	}
	return expected, nil
}

func (m *RouteManager) queryConfiguration(ctx context.Context, projectId string, gateway model.GatewayConfig, expected dynamicConfiguration, absent []routeResource, observeProtocols ...string) (bool, error) {
	protocols := map[string]bool{
		"http": len(expected.HTTP.Routers) > 0,
		"tcp":  len(expected.TCP.Routers) > 0,
	}
	for _, resource := range absent {
		protocols[resource.protocol] = true
	}
	for _, protocol := range observeProtocols {
		protocols[protocol] = true
	}
	var routers []routeport.TraefikRouter
	var services []routeport.TraefikService
	var middlewares []routeport.TraefikHTTPMiddleware
	for _, protocol := range []string{"http", "tcp"} {
		if !protocols[protocol] {
			continue
		}
		observedRouters, err := m.listRouters(ctx, projectId, gateway, protocol)
		if err != nil {
			return false, err
		}
		observedServices, err := m.listServices(ctx, projectId, gateway, protocol)
		if err != nil {
			return false, err
		}
		routers = append(routers, observedRouters...)
		services = append(services, observedServices...)
	}
	if len(expected.HTTP.Middlewares) > 0 {
		observedMiddlewares, err := m.ListHTTPMiddlewares(ctx, projectId, gateway)
		if err != nil {
			return false, err
		}
		middlewares = observedMiddlewares
	}
	return matchesConfigurationWithMiddlewares(expected, absent, routers, services, middlewares), nil
}

func (m *RouteManager) checkConfiguration(ctx context.Context, projectId string, gateway model.GatewayConfig, body []byte, protocol string, absent ...routeResource) (matched bool, resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "configuration_match", m.timeouts.ConfigurationMatch)
	defer func() { resultErr = finish(resultErr) }()
	expected, err := parseConfiguration(body)
	if err != nil {
		return false, err
	}
	matched, err = m.queryConfiguration(ctx, projectId, gateway, expected, absent, protocol)
	if err != nil {
		return false, apperror.WrapWithCode(apperror.KindUnavailable, "route_sync_configuration_unavailable", "Traefik API queries failed before the Route configuration could be confirmed", err)
	}
	return matched, nil
}

func (m *RouteManager) waitConfiguration(ctx context.Context, projectId string, gateway model.GatewayConfig, body []byte, absent ...routeResource) (resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "configuration_match", m.timeouts.ConfigurationMatch)
	defer func() { resultErr = finish(resultErr) }()
	expected, err := parseConfiguration(body)
	if err != nil {
		return err
	}
	observed := false
	var lastErr error
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	for {
		matched, err := m.queryConfiguration(ctx, projectId, gateway, expected, absent)
		if err == nil && matched {
			return nil
		}
		if err == nil {
			observed = true
		} else {
			lastErr = err
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			if observed {
				return apperror.WrapWithCode(apperror.KindConflict, "route_sync_configuration_mismatch", "Traefik configuration did not match the committed Route", errors.Join(ctx.Err(), lastErr))
			}
			return apperror.WrapWithCode(apperror.KindUnavailable, "route_sync_configuration_unavailable", "Traefik API queries failed or timed out before the Route configuration could be confirmed", errors.Join(ctx.Err(), lastErr))
		case <-timer.C:
		}
	}
}

func matchesConfiguration(expected dynamicConfiguration, absent []routeResource, routers []routeport.TraefikRouter, services []routeport.TraefikService) bool {
	return matchesConfigurationWithMiddlewares(expected, absent, routers, services, nil)
}

func matchesConfigurationWithMiddlewares(expected dynamicConfiguration, absent []routeResource, routers []routeport.TraefikRouter, services []routeport.TraefikService, middlewares []routeport.TraefikHTTPMiddleware) bool {
	for _, resource := range absent {
		routerName := model.GatewayRouteResourceName(resource.code) + "-route@file"
		serviceName := model.GatewayRouteResourceName(resource.code) + "-service@file"
		for _, router := range routers {
			if router.Protocol == resource.protocol && router.Provider == "file" && router.Name == routerName {
				return false
			}
		}
		for _, service := range services {
			if service.Protocol == resource.protocol && service.Provider == "file" && service.Name == serviceName {
				return false
			}
		}
	}
	for protocol, config := range map[string]dynamicProtocol{"http": expected.HTTP, "tcp": expected.TCP} {
		for name, desired := range config.Routers {
			found := false
			desiredMws := normalizeTraefikNames(desired.Middlewares)
			for _, router := range routers {
				if router.Protocol != protocol || router.Provider != "file" || router.Name != name+"@file" {
					continue
				}
				var tlsConfig map[string]any
				if router.TLSConfig != "" {
					if err := json.Unmarshal([]byte(router.TLSConfig), &tlsConfig); err != nil {
						return false
					}
				}
				if tlsConfig["options"] == "default" && desired.TLS["options"] == nil {
					delete(tlsConfig, "options")
				}
				if router.Status == "enabled" && router.Rule == desired.Rule && strings.TrimSuffix(router.Service, "@file") == desired.Service && reflect.DeepEqual(router.Entrypoints, desired.EntryPoints) && reflect.DeepEqual(normalizeTraefikNames(router.Middlewares), desiredMws) && reflect.DeepEqual(tlsConfig, desired.TLS) {
					found = true
				}
			}
			if !found {
				return false
			}
		}
		for name, desired := range config.Services {
			wanted := []string{}
			for _, server := range desired.LoadBalancer.Servers {
				if protocol == "tcp" {
					wanted = append(wanted, server.Address)
				} else {
					wanted = append(wanted, server.URL)
				}
			}
			found := false
			for _, service := range services {
				if service.Provider == "file" && service.Name == name+"@file" && service.Protocol == protocol && service.Status == "enabled" && reflect.DeepEqual(service.Servers, wanted) {
					found = true
				}
			}
			if !found {
				return false
			}
		}
	}
	for name, desired := range expected.HTTP.Middlewares {
		found := false
		for _, mw := range middlewares {
			if mw.Provider != "file" || mw.Name != name+"@file" || mw.Status != "enabled" {
				continue
			}
			if desired.StripPrefix != nil && !reflect.DeepEqual(normalizeTraefikValues(mw.StripPrefixPrefixes), normalizeTraefikValues(desired.StripPrefix.Prefixes)) {
				continue
			}
			found = true
		}
		if !found {
			return false
		}
	}
	return true
}

func normalizeTraefikNames(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSuffix(strings.TrimSpace(value), "@file"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeTraefikValues(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := make([]string, len(values))
	copy(out, values)
	return out
}
