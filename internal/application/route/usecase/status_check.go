package routesvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	routeRuntimeConsistent    = "consistent"
	routeRuntimeNotEffective  = "not_effective"
	routeRuntimeDrifted       = "drifted"
	routeRuntimeOrphan        = "orphan"
	routeRuntimeInvalidConfig = "invalid_config"
)

// CheckRouteStatus compares DB routes against Traefik @file runtime state in one API round.
func (s Service) CheckRouteStatus(ctx context.Context, userId string, projectId string) (routedto.RouteStatusCheckResult, error) {
	if projectId == "" {
		return routedto.RouteStatusCheckResult{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return routedto.RouteStatusCheckResult{}, err
	}
	gateway, err := s.resolveGatewayForRender(ctx, projectId)
	if err != nil {
		return routedto.RouteStatusCheckResult{}, err
	}
	routes, err := s.route.ListAllRoutes(ctx, projectId)
	if err != nil {
		return routedto.RouteStatusCheckResult{}, apperror.Wrap(apperror.KindInternal, "Failed to list routes", err)
	}
	if s.routePublisher != nil {
		var closeSession func()
		ctx, closeSession, err = s.routePublisher.OpenSession(ctx, projectId)
		if err != nil {
			return routedto.RouteStatusCheckResult{}, err
		}
		defer closeSession()
	}
	routers, err := s.traefikRouterClient.ListRouters(ctx, projectId, *gateway)
	if err != nil {
		return routedto.RouteStatusCheckResult{}, s.traefikClientError(err, "Failed to list Traefik routers")
	}
	services, err := s.traefikRouterClient.ListServices(ctx, projectId, *gateway)
	if err != nil {
		return routedto.RouteStatusCheckResult{}, s.traefikClientError(err, "Failed to list Traefik services")
	}

	observedRouters := make(map[string][]routeport.TraefikRouter)
	for _, router := range routers {
		if code, ok := managedRouteCode(router.Provider, router.Name, "-route@file"); ok {
			observedRouters[code] = append(observedRouters[code], router)
		}
	}
	observedServices := make(map[string][]routeport.TraefikService)
	for _, service := range services {
		if code, ok := managedRouteCode(service.Provider, service.Name, "-service@file"); ok {
			observedServices[code] = append(observedServices[code], service)
		}
	}
	observedMiddlewares := map[string]routeport.TraefikHTTPMiddleware{}
	if needsHTTPMiddlewares(routes, observedRouters) {
		middlewares, err := s.traefikRouterClient.ListHTTPMiddlewares(ctx, projectId, *gateway)
		if err != nil {
			return routedto.RouteStatusCheckResult{}, s.traefikClientError(err, "Failed to list Traefik middlewares")
		}
		for _, mw := range middlewares {
			if mw.Provider == model.GatewayRouteProvider {
				observedMiddlewares[strings.TrimSuffix(mw.Name, "@file")] = mw
			}
		}
	}

	items := make([]routedto.RouteStatusCheckItem, 0, len(routes))
	matchedCodes := make(map[string]bool, len(routes))
	for _, route := range routes {
		matchedCodes[route.Name] = true
		item, err := s.checkSingleRouteStatus(ctx, projectId, route, observedRouters[route.Name], observedServices[route.Name], observedMiddlewares)
		if err != nil {
			return routedto.RouteStatusCheckResult{}, err
		}
		items = append(items, item)
	}

	orphanCodes := make([]string, 0)
	orphanSeen := make(map[string]bool)
	for code := range observedRouters {
		if !matchedCodes[code] && !orphanSeen[code] {
			orphanSeen[code] = true
			orphanCodes = append(orphanCodes, code)
		}
	}
	for code := range observedServices {
		if !matchedCodes[code] && !orphanSeen[code] {
			orphanSeen[code] = true
			orphanCodes = append(orphanCodes, code)
		}
	}
	sort.Strings(orphanCodes)
	for _, code := range orphanCodes {
		obsRouters := observedRouters[code]
		obsServices := observedServices[code]
		protocol := routeProtocolHTTP
		if len(obsRouters) > 0 && obsRouters[0].Protocol != "" {
			protocol = obsRouters[0].Protocol
			if protocol == routeProtocolHTTP && obsRouters[0].TLS {
				protocol = "https"
			}
		} else if len(obsServices) > 0 && obsServices[0].Protocol != "" {
			protocol = obsServices[0].Protocol
		}
		items = append(items, routedto.RouteStatusCheckItem{
			RouteName:     code,
			Protocol:      protocol,
			SyncStatus:    "",
			RuntimeStatus: routeRuntimeOrphan,
			ObservedRule:  formatObservedRule(obsRouters, obsServices),
			Differences:   []string{"Gateway has active @file resources without a matching route record in Orbit"},
		})
	}

	return routedto.RouteStatusCheckResult{
		CheckedAt: time.Now().UTC(),
		Items:     items,
	}, nil
}

func (s Service) checkSingleRouteStatus(
	ctx context.Context,
	projectId string,
	route model.Route,
	obsRouters []routeport.TraefikRouter,
	obsServices []routeport.TraefikService,
	obsMiddlewares map[string]routeport.TraefikHTTPMiddleware,
) (routedto.RouteStatusCheckItem, error) {
	displayProtocol := route.Protocol
	if route.Protocol == routeProtocolHTTP && route.HTTPSEnabled {
		displayProtocol = "https"
	}
	item := routedto.RouteStatusCheckItem{
		RouteId:         route.Id,
		RouteName:       route.Name,
		Protocol:        displayProtocol,
		RecordedEnabled: route.Enabled,
		SyncStatus:      model.RouteSyncStatus(route),
		ObservedRule:    formatObservedRule(obsRouters, obsServices),
		Differences:     []string{},
	}

	if !route.Enabled {
		if len(obsRouters) == 0 && len(obsServices) == 0 {
			item.RuntimeStatus = routeRuntimeConsistent
			return item, nil
		}
		item.RuntimeStatus = routeRuntimeDrifted
		item.Differences = []string{"Route is disabled in Orbit, but Gateway still has active @file resources"}
		return item, nil
	}

	if hasManagedRouteTarget(route) || route.Protocol == routeProtocolTCP {
		if err := s.resolveManagedRouteTarget(ctx, projectId, &route); err != nil {
			if apperror.IsKind(err, apperror.KindValidation) || errors.Is(err, repository.ErrNotFound) {
				item.RuntimeStatus = routeRuntimeInvalidConfig
				item.Differences = []string{apperror.Classify(err).Message}
				return item, nil
			}
			return routedto.RouteStatusCheckItem{}, err
		}
	}

	spec, err := buildExpectedRouteSpec(route)
	if err != nil {
		item.RuntimeStatus = routeRuntimeInvalidConfig
		item.Differences = []string{err.Error()}
		return item, nil
	}
	item.ExpectedRule = spec.expectedRule

	if len(obsRouters) == 0 && len(obsServices) == 0 {
		item.RuntimeStatus = routeRuntimeNotEffective
		item.Differences = []string{"Gateway has not loaded this route"}
		return item, nil
	}

	router, hasRouter := findRouterByProtocol(obsRouters, route.Protocol)
	service, hasService := findServiceByProtocol(obsServices, route.Protocol)
	if !hasRouter {
		item.Differences = append(item.Differences, fmt.Sprintf("Missing %s @file router on Gateway", route.Protocol))
	}
	if !hasService {
		item.Differences = append(item.Differences, fmt.Sprintf("Missing %s @file service on Gateway", route.Protocol))
	}
	if hasRouter {
		item.Differences = append(item.Differences, compareObservedRouter(router, spec, obsMiddlewares)...)
	}
	if hasService {
		item.Differences = append(item.Differences, compareObservedService(service, spec)...)
	}
	for _, extraRouter := range obsRouters {
		if extraRouter.Protocol != route.Protocol {
			item.Differences = append(item.Differences, fmt.Sprintf("Unexpected %s @file router still active on Gateway", extraRouter.Protocol))
		}
	}
	for _, extraService := range obsServices {
		if extraService.Protocol != route.Protocol {
			item.Differences = append(item.Differences, fmt.Sprintf("Unexpected %s @file service still active on Gateway", extraService.Protocol))
		}
	}
	if len(item.Differences) == 0 {
		item.RuntimeStatus = routeRuntimeConsistent
	} else {
		item.RuntimeStatus = routeRuntimeDrifted
	}
	return item, nil
}

type expectedRouteSpec struct {
	protocol     string
	rule         string
	serviceName  string
	entrypoints  []string
	middlewares  []string
	stripPrefix  string
	tlsEnabled   bool
	tlsConfig    map[string]any
	servers      []string
	expectedRule string
}

func buildExpectedRouteSpec(route model.Route) (expectedRouteSpec, error) {
	serviceName := model.GatewayRouteResourceName(route.Name) + "-service"
	if route.Protocol == routeProtocolTCP {
		if route.ListenPort == nil || route.TargetAddress == "" || route.TargetPort < 1 {
			return expectedRouteSpec{}, errors.New("TCP route upstream target or listen port is invalid")
		}
		target := net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))
		entrypoint := "tcp" + strconv.Itoa(*route.ListenPort)
		return expectedRouteSpec{
			protocol:     routeProtocolTCP,
			rule:         "HostSNI(`*`)",
			serviceName:  serviceName,
			entrypoints:  []string{entrypoint},
			servers:      []string{target},
			expectedRule: fmt.Sprintf("[tcp:%d] HostSNI(`*`) -> %s", *route.ListenPort, target),
		}, nil
	}

	targetUrl := route.TargetUrl
	if route.TargetAddress != "" && route.TargetPort > 0 {
		targetUrl = "http://" + net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))
	}
	if strings.TrimSpace(targetUrl) == "" {
		return expectedRouteSpec{}, errors.New("HTTP route target URL is empty")
	}
	rule := model.HTTPRouteMatchRule(route.Domain, route.PathPrefix)
	entrypoints := []string{"web"}
	scheme := "http"
	var tlsConfig map[string]any
	if route.HTTPSEnabled {
		entrypoints = []string{"websecure"}
		scheme = "https"
		if route.CertType == certTypeLetsEncrypt {
			tlsConfig = map[string]any{"certResolver": model.RouteCertResolver(route.AcmeChallenge)}
		} else {
			tlsConfig = map[string]any{}
		}
	}
	var middlewares []string
	stripPrefix := ""
	ruleSuffix := ""
	if route.StripPrefix && route.PathPrefix != "/" && route.PathPrefix != "" {
		middlewares = []string{model.RouteStripPrefixMiddlewareName(route.Name)}
		stripPrefix = route.PathPrefix
		ruleSuffix = " [stripPrefix]"
	}
	return expectedRouteSpec{
		protocol:     routeProtocolHTTP,
		rule:         rule,
		serviceName:  serviceName,
		entrypoints:  entrypoints,
		middlewares:  middlewares,
		stripPrefix:  stripPrefix,
		tlsEnabled:   route.HTTPSEnabled,
		tlsConfig:    tlsConfig,
		servers:      []string{targetUrl},
		expectedRule: fmt.Sprintf("[%s] %s%s -> %s", scheme, rule, ruleSuffix, targetUrl),
	}, nil
}

func compareObservedRouter(router routeport.TraefikRouter, spec expectedRouteSpec, observedMiddlewares map[string]routeport.TraefikHTTPMiddleware) []string {
	var diffs []string
	if router.Status != "enabled" {
		diffs = append(diffs, fmt.Sprintf("Router status is %q (expected \"enabled\")", router.Status))
	}
	if router.Rule != spec.rule {
		diffs = append(diffs, fmt.Sprintf("Rule mismatch: expected %s, observed %s", spec.rule, router.Rule))
	}
	if strings.TrimSuffix(router.Service, "@file") != spec.serviceName {
		diffs = append(diffs, fmt.Sprintf("Router service mismatch: expected %s, observed %s", spec.serviceName, router.Service))
	}
	if !reflect.DeepEqual(router.Entrypoints, spec.entrypoints) {
		diffs = append(diffs, fmt.Sprintf("Entrypoints mismatch: expected %v, observed %v", spec.entrypoints, router.Entrypoints))
	}
	if spec.protocol == routeProtocolHTTP {
		expectedMws := normalizeMiddlewareNames(spec.middlewares)
		observedMws := normalizeMiddlewareNames(router.Middlewares)
		if !reflect.DeepEqual(observedMws, expectedMws) {
			diffs = append(diffs, fmt.Sprintf("Middlewares mismatch: expected %v, observed %v", expectedMws, observedMws))
		} else if spec.stripPrefix != "" {
			mw, ok := observedMiddlewares[expectedMws[0]]
			if !ok {
				diffs = append(diffs, fmt.Sprintf("Missing stripPrefix middleware %s on Gateway", expectedMws[0]))
			} else if mw.Status != "enabled" {
				diffs = append(diffs, fmt.Sprintf("Middleware %s status is %q (expected \"enabled\")", expectedMws[0], mw.Status))
			} else if observedPrefixes := normalizeStringSlice(mw.StripPrefixPrefixes); !reflect.DeepEqual(observedPrefixes, []string{spec.stripPrefix}) {
				diffs = append(diffs, fmt.Sprintf("StripPrefix prefixes mismatch: expected %v, observed %v", []string{spec.stripPrefix}, observedPrefixes))
			}
		}
		if spec.tlsEnabled != router.TLS {
			if spec.tlsEnabled {
				diffs = append(diffs, "TLS is disabled on Gateway (expected enabled)")
			} else {
				diffs = append(diffs, "TLS is enabled on Gateway (expected disabled)")
			}
		} else if spec.tlsEnabled {
			observedTLS := normalizeObservedTLSConfig(router.TLSConfig, spec.tlsConfig)
			if !reflect.DeepEqual(observedTLS, spec.tlsConfig) {
				diffs = append(diffs, fmt.Sprintf("TLS config mismatch: expected %v, observed %v", spec.tlsConfig, observedTLS))
			}
		}
	}
	return diffs
}

func compareObservedService(service routeport.TraefikService, spec expectedRouteSpec) []string {
	var diffs []string
	if service.Status != "enabled" {
		diffs = append(diffs, fmt.Sprintf("Service status is %q (expected \"enabled\")", service.Status))
	}
	if !reflect.DeepEqual(service.Servers, spec.servers) {
		diffs = append(diffs, fmt.Sprintf("Target servers mismatch: expected %v, observed %v", spec.servers, service.Servers))
	}
	return diffs
}

func normalizeObservedTLSConfig(raw string, expected map[string]any) map[string]any {
	observed := map[string]any{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &observed)
	}
	if observed["options"] == "default" && expected["options"] == nil {
		delete(observed, "options")
	}
	return observed
}

func managedRouteCode(provider, name, suffix string) (string, bool) {
	if provider != model.GatewayRouteProvider {
		return "", false
	}
	if !strings.HasPrefix(name, "route-") || !strings.HasSuffix(name, suffix) {
		return "", false
	}
	code := strings.TrimSuffix(strings.TrimPrefix(name, "route-"), suffix)
	if code == "" {
		return "", false
	}
	return code, true
}

func findRouterByProtocol(routers []routeport.TraefikRouter, protocol string) (routeport.TraefikRouter, bool) {
	for _, router := range routers {
		if router.Protocol == protocol {
			return router, true
		}
	}
	return routeport.TraefikRouter{}, false
}

func findServiceByProtocol(services []routeport.TraefikService, protocol string) (routeport.TraefikService, bool) {
	for _, service := range services {
		if service.Protocol == protocol {
			return service, true
		}
	}
	return routeport.TraefikService{}, false
}

func formatObservedRule(routers []routeport.TraefikRouter, services []routeport.TraefikService) string {
	if len(routers) == 0 && len(services) == 0 {
		return ""
	}
	if len(routers) == 0 {
		svc := services[0]
		return fmt.Sprintf("[%s service] %s -> %s", svc.Protocol, svc.Name, strings.Join(svc.Servers, ", "))
	}
	router := routers[0]
	label := router.Protocol
	if router.Protocol == routeProtocolHTTP && router.TLS {
		label = "https"
	} else if router.Protocol == routeProtocolTCP && len(router.Entrypoints) > 0 {
		if port, ok := strings.CutPrefix(router.Entrypoints[0], "tcp"); ok && port != "" {
			label = "tcp:" + port
		}
	}
	target := router.Service
	if svc, ok := findServiceByProtocol(services, router.Protocol); ok && len(svc.Servers) > 0 {
		target = strings.Join(svc.Servers, ", ")
	}
	mwSuffix := ""
	if router.Protocol == routeProtocolHTTP {
		if mws := normalizeMiddlewareNames(router.Middlewares); len(mws) > 0 {
			mwSuffix = " [middlewares: " + strings.Join(mws, ", ") + "]"
		}
	}
	return fmt.Sprintf("[%s] %s%s -> %s", label, router.Rule, mwSuffix, target)
}

func needsHTTPMiddlewares(routes []model.Route, observedRouters map[string][]routeport.TraefikRouter) bool {
	for _, route := range routes {
		if route.Enabled && route.Protocol == routeProtocolHTTP && route.StripPrefix {
			return true
		}
	}
	for _, routers := range observedRouters {
		for _, router := range routers {
			if router.Protocol == routeProtocolHTTP && len(normalizeMiddlewareNames(router.Middlewares)) > 0 {
				return true
			}
		}
	}
	return false
}

func normalizeMiddlewareNames(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSuffix(strings.TrimSpace(value), "@file")
		if trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	return normalized
}

func normalizeStringSlice(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := make([]string, len(values))
	copy(out, values)
	return out
}
