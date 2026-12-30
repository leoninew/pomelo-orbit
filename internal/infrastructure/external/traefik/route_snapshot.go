package traefik

import (
	"net"
	"strconv"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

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
