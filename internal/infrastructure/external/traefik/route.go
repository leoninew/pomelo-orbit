package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	localstorage "github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

var _ routeport.RouteConfigPublisher = (*RouteManager)(nil)
var _ routeport.TraefikRouterClient = (*RouteManager)(nil)

const restApiReadyPollInterval = 500 * time.Millisecond

type RouteManager struct {
	targetResolver     environmentport.TargetResolver
	runtime            deploymentport.Runtime
	runningInContainer func() bool
	timeouts           routeport.SyncTimeouts
}

type restRequestFailure struct {
	endpoint          string
	executionLocation string
	err               error
}

func (e *restRequestFailure) Error() string {
	return fmt.Sprintf("request Traefik REST API %s at %s: %v", e.executionLocation, e.endpoint, e.err)
}

func (e *restRequestFailure) Unwrap() error {
	return e.err
}

func (e *restRequestFailure) unavailableMessage() string {
	return fmt.Sprintf("Traefik REST API is unavailable %s at %s.", e.executionLocation, e.endpoint)
}

func NewRouteManager(targetResolver environmentport.TargetResolver, runtime deploymentport.Runtime, timeouts routeport.SyncTimeouts) *RouteManager {
	return newRouteManager(targetResolver, runtime, timeouts, localstorage.IsRunningInContainer)
}

func newRouteManager(targetResolver environmentport.TargetResolver, runtime deploymentport.Runtime, timeouts routeport.SyncTimeouts, runningInContainer func() bool) *RouteManager {
	return &RouteManager{targetResolver: targetResolver, runtime: runtime, runningInContainer: runningInContainer, timeouts: timeouts}
}

func (m *RouteManager) WaitUntilReady(ctx context.Context, projectId string, gateway model.GatewayConfig, timeout time.Duration) error {
	if timeout <= 0 {
		return apperror.New(apperror.KindValidation, "gateway rest_ready_timeout_seconds is required")
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var lastErr error
	for waitCtx.Err() == nil {
		_, lastErr = m.get(waitCtx, projectId, gateway, "/api/overview")
		if waitCtx.Err() != nil {
			break
		}
		if lastErr == nil {
			return nil
		}
		timer := time.NewTimer(restApiReadyPollInterval)
		select {
		case <-waitCtx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	message := "Traefik REST API not ready within timeout"
	if ctx.Err() != nil {
		message = "Traefik REST API readiness canceled"
	}
	return apperror.Wrap(apperror.KindInternal, message, errors.Join(waitCtx.Err(), lastErr))
}

func (m *RouteManager) ListRouters(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]routeport.TraefikRouter, error) {
	httpRouters, err := m.listRouters(ctx, projectId, gateway, "http")
	if err != nil {
		return nil, err
	}
	tcpRouters, err := m.listRouters(ctx, projectId, gateway, "tcp")
	if err != nil {
		return nil, err
	}
	return append(httpRouters, tcpRouters...), nil
}

func (m *RouteManager) listRouters(ctx context.Context, projectId string, gateway model.GatewayConfig, protocol string) ([]routeport.TraefikRouter, error) {
	body, err := m.get(ctx, projectId, gateway, "/api/"+protocol+"/routers")
	if err != nil {
		return nil, err
	}
	var routers []struct {
		Name        string           `json:"name"`
		Provider    string           `json:"provider"`
		Status      string           `json:"status"`
		Rule        string           `json:"rule"`
		Service     string           `json:"service"`
		Entrypoints []string         `json:"entryPoints"`
		Middlewares []string         `json:"middlewares"`
		TLS         *json.RawMessage `json:"tls"`
	}
	if err := json.Unmarshal([]byte(body), &routers); err != nil {
		return nil, fmt.Errorf("decode traefik routers: %w", err)
	}
	items := make([]routeport.TraefikRouter, 0, len(routers))
	for _, router := range routers {
		tlsConfig := normalizeJSON(router.TLS)
		items = append(items, routeport.TraefikRouter{
			Name: router.Name, Protocol: protocol, Provider: router.Provider, Status: router.Status,
			Rule: router.Rule, Service: router.Service,
			Entrypoints: append([]string(nil), router.Entrypoints...),
			Middlewares: append([]string(nil), router.Middlewares...),
			TLS:         tlsConfig != "", TLSConfig: tlsConfig,
		})
	}
	return items, nil
}

func (m *RouteManager) ListHTTPMiddlewares(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]routeport.TraefikHTTPMiddleware, error) {
	body, err := m.get(ctx, projectId, gateway, "/api/http/middlewares")
	if err != nil {
		return nil, err
	}
	var middlewares []struct {
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		Status      string `json:"status"`
		Type        string `json:"type"`
		StripPrefix *struct {
			Prefixes []string `json:"prefixes"`
		} `json:"stripPrefix"`
	}
	if err := json.Unmarshal([]byte(body), &middlewares); err != nil {
		return nil, fmt.Errorf("decode traefik middlewares: %w", err)
	}
	items := make([]routeport.TraefikHTTPMiddleware, 0, len(middlewares))
	for _, mw := range middlewares {
		var prefixes []string
		if mw.StripPrefix != nil {
			prefixes = append([]string(nil), mw.StripPrefix.Prefixes...)
		}
		items = append(items, routeport.TraefikHTTPMiddleware{
			Name:                mw.Name,
			Provider:            mw.Provider,
			Status:              mw.Status,
			Type:                mw.Type,
			StripPrefixPrefixes: prefixes,
		})
	}
	return items, nil
}

func (m *RouteManager) ListServices(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]routeport.TraefikService, error) {
	httpServices, err := m.listServices(ctx, projectId, gateway, "http")
	if err != nil {
		return nil, err
	}
	tcpServices, err := m.listServices(ctx, projectId, gateway, "tcp")
	if err != nil {
		return nil, err
	}
	return append(httpServices, tcpServices...), nil
}

func (m *RouteManager) listServices(ctx context.Context, projectId string, gateway model.GatewayConfig, protocol string) ([]routeport.TraefikService, error) {
	body, err := m.get(ctx, projectId, gateway, "/api/"+protocol+"/services")
	if err != nil {
		return nil, err
	}
	var services []struct {
		Name         string `json:"name"`
		Provider     string `json:"provider"`
		Status       string `json:"status"`
		LoadBalancer *struct {
			Servers []struct {
				URL     string `json:"url"`
				Address string `json:"address"`
			} `json:"servers"`
		} `json:"loadBalancer"`
	}
	if err := json.Unmarshal([]byte(body), &services); err != nil {
		return nil, fmt.Errorf("decode traefik services: %w", err)
	}
	items := make([]routeport.TraefikService, 0, len(services))
	for _, service := range services {
		servers := make([]string, 0)
		if service.LoadBalancer != nil {
			for _, server := range service.LoadBalancer.Servers {
				value := server.URL
				if value == "" {
					value = server.Address
				}
				servers = append(servers, value)
			}
		}
		items = append(items, routeport.TraefikService{Name: service.Name, Provider: service.Provider, Status: service.Status, Protocol: protocol, Servers: servers})
	}
	return items, nil
}

func (m *RouteManager) get(ctx context.Context, projectId string, gateway model.GatewayConfig, endpoint string) (string, error) {
	return m.request(ctx, projectId, gateway, nil, []string{"-fsS", "--max-time", strconv.FormatFloat(m.timeouts.ApiRequest.Seconds(), 'f', -1, 64)}, endpoint)
}

func (m *RouteManager) request(ctx context.Context, projectId string, gateway model.GatewayConfig, input []byte, curlArgs []string, endpoint string) (output string, resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Traefik API", "request", m.timeouts.ApiRequest, "endpoint", endpoint)
	defer func() { resultErr = finish(resultErr) }()
	target, err := m.resolveTarget(ctx, projectId)
	if err != nil {
		return "", err
	}
	return m.requestAtTarget(ctx, target, gateway, input, curlArgs, endpoint)
}

func (m *RouteManager) requestAtTarget(ctx context.Context, target environmentport.Target, gateway model.GatewayConfig, input []byte, curlArgs []string, endpoint string) (string, error) {
	base, err := m.traefikBaseUrl(target, gateway)
	if err != nil {
		return "", err
	}
	args := append(append([]string(nil), curlArgs...), base+endpoint)
	var output string
	if input == nil {
		output, err = m.runtime.QueryAtEnvironmentRoot(ctx, target, "curl", args...)
	} else {
		output, err = m.runtime.QueryAtEnvironmentRootInput(ctx, target, input, "curl", args...)
	}
	if err != nil {
		return output, &restRequestFailure{endpoint: base, executionLocation: m.traefikExecutionLocation(target), err: err}
	}
	return output, nil
}

func (m *RouteManager) resolveTarget(ctx context.Context, projectId string) (environmentport.Target, error) {
	if m == nil || m.targetResolver == nil || m.runtime == nil {
		return environmentport.Target{}, apperror.New(apperror.KindInternal, "remote Traefik client is not configured")
	}
	target, err := m.targetResolver.ResolveProjectTarget(ctx, projectId)
	if err == nil {
		if session := m.session(ctx); session != nil && (session.target.Environment.Id != target.Environment.Id || session.target.Environment.TargetRevision != target.Environment.TargetRevision || session.target.Access.Id != target.Access.Id || session.target.Access.Revision != target.Access.Revision) {
			return target, apperror.NewWithCode(apperror.KindConflict, "route_sync_preview_expired", "Route target changed during synchronization. Preview again.")
		}
	}
	return target, err
}

func (m *RouteManager) TraefikUnavailableMessage(err error) (string, bool) {
	var failure *restRequestFailure
	if !errors.As(err, &failure) {
		return "", false
	}
	return failure.unavailableMessage(), true
}

func (m *RouteManager) traefikBaseUrl(target environmentport.Target, gateway model.GatewayConfig) (string, error) {
	if target.IsLocal() && m.runningInContainer != nil && m.runningInContainer() {
		return normalizeTraefikBaseUrl(gateway.RestApiUrl, "rest_api_url")
	}
	return normalizeTraefikBaseUrl(gateway.RestApiHostUrl, "rest_api_host_url")
}

func (m *RouteManager) traefikExecutionLocation(target environmentport.Target) string {
	if !target.IsLocal() {
		return "on the remote host"
	}
	if m.runningInContainer != nil && m.runningInContainer() {
		return "in the Orbit container"
	}
	return "on the local host"
}

func normalizeTraefikBaseUrl(value string, field string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(value), "/")
	if base == "" {
		return "", apperror.New(apperror.KindValidation, "gateway "+field+" is required")
	}
	return base, nil
}

func normalizeJSON(raw *json.RawMessage) string {
	if raw == nil {
		return ""
	}
	var value any
	if err := json.Unmarshal(*raw, &value); err != nil || value == nil {
		return ""
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// buildRouteSnapshot assembles the complete dynamic configuration loaded at
// startup and on file changes by Traefik's file provider.
func buildRouteSnapshot(routes []model.Route) map[string]any {
	httpRouters := map[string]any{}
	httpServices := map[string]any{}
	httpMiddlewares := map[string]any{}
	tcpRouters := map[string]any{}
	tcpServices := map[string]any{}
	tlsCertificates := make([]map[string]string, 0)
	for _, route := range routes {
		if !route.Enabled {
			continue
		}
		if route.Protocol == "tcp" {
			if route.ListenPort == nil || route.TargetAddress == "" || route.TargetPort < 1 {
				continue
			}
			serviceName := model.GatewayRouteResourceName(route.Name) + "-service"
			routerName := model.GatewayRouteResourceName(route.Name) + "-route"
			tcpRouters[routerName] = map[string]any{
				"rule": "HostSNI(`*`)", "service": serviceName,
				"entryPoints": []string{"tcp" + strconv.Itoa(*route.ListenPort)},
			}
			tcpServices[serviceName] = map[string]any{
				"loadBalancer": map[string]any{
					"servers": []map[string]string{{"address": net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))}},
				},
			}
			continue
		}
		targetUrl := route.TargetUrl
		if route.TargetAddress != "" && route.TargetPort > 0 {
			targetUrl = "http://" + net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))
		}
		if strings.TrimSpace(targetUrl) == "" {
			continue
		}
		if routeHasStoredCertificate(route) {
			tlsCertificates = append(tlsCertificates, map[string]string{
				"certFile": "/etc/traefik/certs/" + model.GatewayRouteCertificateDirectory(route.Id) + "/" + certificateRevision(route) + "/cert.pem",
				"keyFile":  "/etc/traefik/certs/" + model.GatewayRouteCertificateDirectory(route.Id) + "/" + certificateRevision(route) + "/key.pem",
			})
		}
		serviceName := model.GatewayRouteResourceName(route.Name) + "-service"
		routerName := model.GatewayRouteResourceName(route.Name) + "-route"
		rule := model.HTTPRouteMatchRule(route.Domain, route.PathPrefix)
		router := map[string]any{
			"rule":    rule,
			"service": serviceName,
		}
		if route.StripPrefix && route.PathPrefix != "/" && route.PathPrefix != "" {
			middlewareName := model.RouteStripPrefixMiddlewareName(route.Name)
			router["middlewares"] = []string{middlewareName}
			httpMiddlewares[middlewareName] = map[string]any{
				"stripPrefix": map[string]any{
					"prefixes": []string{route.PathPrefix},
				},
			}
		}
		if route.HTTPSEnabled {
			router["entryPoints"] = []string{"websecure"}
			if route.CertType == "letsencrypt" {
				router["tls"] = map[string]any{"certResolver": model.RouteCertResolver(route.AcmeChallenge)}
			} else {
				router["tls"] = map[string]any{}
			}
		} else {
			router["entryPoints"] = []string{"web"}
		}
		httpRouters[routerName] = router
		httpServices[serviceName] = map[string]any{
			"loadBalancer": map[string]any{
				"servers": []map[string]string{{"url": targetUrl}},
			},
		}
	}
	config := map[string]any{}
	if len(httpRouters) != 0 {
		httpConfig := map[string]any{"routers": httpRouters, "services": httpServices}
		if len(httpMiddlewares) != 0 {
			httpConfig["middlewares"] = httpMiddlewares
		}
		config["http"] = httpConfig
	}
	if len(tcpRouters) != 0 {
		config["tcp"] = map[string]any{"routers": tcpRouters, "services": tcpServices}
	}
	if len(tlsCertificates) != 0 {
		config["tls"] = map[string]any{"certificates": tlsCertificates}
	}
	return config
}

func routeHasStoredCertificate(route model.Route) bool {
	return route.HTTPSEnabled && route.CertPEM != nil && route.CertKey != nil && strings.TrimSpace(*route.CertPEM) != "" && strings.TrimSpace(*route.CertKey) != ""
}
