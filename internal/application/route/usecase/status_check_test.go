package routesvc

import (
	"errors"
	"strings"
	"testing"

	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestCheckRouteStatusClassifiesAllStatesInOneAPIRound(t *testing.T) {
	service, _, client, facts := newRouteRuleService()
	projectId := routeTestProjectId
	facts.routes = map[string]model.Route{
		"consistent-http": {
			Id: "consistent-http", ProjectId: &projectId, Name: "consistent-http", Protocol: "http",
			Domain: "http.example.test", PathPrefix: "/v1", TargetUrl: "http://app:8080", Enabled: true,
			CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"consistent-https": {
			Id: "consistent-https", ProjectId: &projectId, Name: "consistent-https", Protocol: "http",
			Domain: "https.example.test", PathPrefix: "/", TargetUrl: "http://app:8443", Enabled: true,
			HTTPSEnabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"disabled-clean": {
			Id: "disabled-clean", ProjectId: &projectId, Name: "disabled-clean", Protocol: "http",
			Domain: "off.example.test", PathPrefix: "/", TargetUrl: "http://app:8080", Enabled: false,
			CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"disabled-residual": {
			Id: "disabled-residual", ProjectId: &projectId, Name: "disabled-residual", Protocol: "http",
			Domain: "staleoff.example.test", PathPrefix: "/", TargetUrl: "http://app:8080", Enabled: false,
			CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"not-effective": {
			Id: "not-effective", ProjectId: &projectId, Name: "not-effective", Protocol: "http",
			Domain: "missing.example.test", PathPrefix: "/", TargetUrl: "http://app:8080", Enabled: true,
			CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"drifted-cross-proto": {
			Id: "drifted-cross-proto", ProjectId: &projectId, Name: "drifted-cross-proto", Protocol: "http",
			Domain: "cross.example.test", PathPrefix: "/", TargetUrl: "http://app:8080", Enabled: true,
			CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"invalid-managed": {
			Id: "invalid-managed", ProjectId: &projectId, Name: "invalid-managed", Protocol: "http",
			Domain: "broken.example.test", PathPrefix: "/", ServiceId: strPtr("deleted-svc"),
			ComponentName: strPtr("web"), EndpointProtocol: strPtr("http"), EndpointContainerPort: numPtr(8080),
			Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
	}

	client.routers = []routeport.TraefikRouter{
		// Non-file and non-managed resources must be ignored.
		{Name: "web-app@docker", Provider: "docker", Protocol: "http", Status: "enabled", Rule: "Host(`docker.test`)"},
		{Name: "custom-static@file", Provider: "file", Protocol: "http", Status: "enabled", Rule: "Host(`static.test`)"},
		{
			Name: "route-consistent-http-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`http.example.test`) && PathPrefix(`/v1`)", Service: "route-consistent-http-service@file",
			Entrypoints: []string{"web"},
		},
		{
			Name: "route-consistent-https-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`https.example.test`)", Service: "route-consistent-https-service@file",
			Entrypoints: []string{"websecure"}, TLS: true, TLSConfig: `{"options":"default"}`,
		},
		{
			Name: "route-disabled-residual-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`staleoff.example.test`)", Service: "route-disabled-residual-service@file",
			Entrypoints: []string{"web"},
		},
		{
			Name: "route-drifted-cross-proto-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`cross.example.test`)", Service: "route-drifted-cross-proto-service@file",
			Entrypoints: []string{"web"},
		},
		{
			Name: "route-drifted-cross-proto-route@file", Provider: "file", Protocol: "tcp", Status: "enabled",
			Rule: "HostSNI(`*`)", Service: "route-drifted-cross-proto-service@file",
			Entrypoints: []string{"tcp5432"},
		},
		{
			Name: "route-orphan-gw-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`orphan.example.test`)", Service: "route-orphan-gw-service@file",
			Entrypoints: []string{"websecure"}, TLS: true,
		},
	}
	client.services = []routeport.TraefikService{
		{Name: "route-consistent-http-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-consistent-https-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8443"}},
		{Name: "route-disabled-residual-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-drifted-cross-proto-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-drifted-cross-proto-service@file", Provider: "file", Protocol: "tcp", Status: "enabled", Servers: []string{"db:5432"}},
		{Name: "route-orphan-gw-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://orphan:8080"}},
	}

	result, err := service.CheckRouteStatus(t.Context(), routeTestUserId, routeTestProjectId)
	if err != nil {
		t.Fatalf("CheckRouteStatus error = %v", err)
	}
	if client.queries != 2 {
		t.Fatalf("expected exactly 1 ListRouters + 1 ListServices round (2 calls), got %d", client.queries)
	}

	byName := make(map[string]string, len(result.Items))
	itemMap := make(map[string]int, len(result.Items))
	for i, item := range result.Items {
		byName[item.RouteName] = item.RuntimeStatus
		itemMap[item.RouteName] = i
	}
	want := map[string]string{
		"consistent-http":     routeRuntimeConsistent,
		"consistent-https":    routeRuntimeConsistent,
		"disabled-clean":      routeRuntimeConsistent,
		"disabled-residual":   routeRuntimeDrifted,
		"not-effective":       routeRuntimeNotEffective,
		"drifted-cross-proto": routeRuntimeDrifted,
		"invalid-managed":     routeRuntimeInvalidConfig,
		"orphan-gw":           routeRuntimeOrphan,
	}
	if len(result.Items) != len(want) {
		t.Fatalf("items count = %d, want %d: %+v", len(result.Items), len(want), result.Items)
	}
	for name, status := range want {
		if byName[name] != status {
			t.Fatalf("%s runtime_status = %q, want %q (item=%+v)", name, byName[name], status, result.Items[itemMap[name]])
		}
	}
	httpsItem := result.Items[itemMap["consistent-https"]]
	if httpsItem.Protocol != "https" || !strings.HasPrefix(httpsItem.ExpectedRule, "[https]") {
		t.Fatalf("https item protocol/rule = %+v", httpsItem)
	}
	crossItem := result.Items[itemMap["drifted-cross-proto"]]
	if !strings.Contains(strings.Join(crossItem.Differences, "; "), "Unexpected tcp @file router") {
		t.Fatalf("expected cross-protocol residual diff, got %+v", crossItem.Differences)
	}
	orphanItem := result.Items[itemMap["orphan-gw"]]
	if orphanItem.RouteId != "" || orphanItem.Protocol != "https" || orphanItem.ObservedRule == "" {
		t.Fatalf("orphan item = %+v", orphanItem)
	}
}

func TestCheckRouteStatusReturnsUnavailableWhenTraefikFails(t *testing.T) {
	service, _, client, _ := newRouteRuleService("api")
	client.err = errors.New("connection refused")
	client.unavailableMessage = "Traefik REST API is unavailable"

	_, err := service.CheckRouteStatus(t.Context(), routeTestUserId, routeTestProjectId)
	if !apperror.IsKind(err, apperror.KindUnavailable) {
		t.Fatalf("expected KindUnavailable, got %v", err)
	}
}

func TestCheckRouteStatusVerifiesStripPrefixMiddlewares(t *testing.T) {
	service, _, client, facts := newRouteRuleService()
	projectId := routeTestProjectId
	facts.routes = map[string]model.Route{
		"strip-ok": {
			Id: "strip-ok", ProjectId: &projectId, Name: "strip-ok", Protocol: "http",
			Domain: "ok.example.test", PathPrefix: "/v1", StripPrefix: true,
			TargetUrl: "http://app:8080", Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"strip-prefix-drift": {
			Id: "strip-prefix-drift", ProjectId: &projectId, Name: "strip-prefix-drift", Protocol: "http",
			Domain: "drift.example.test", PathPrefix: "/v2", StripPrefix: true,
			TargetUrl: "http://app:8080", Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"strip-off-residual": {
			Id: "strip-off-residual", ProjectId: &projectId, Name: "strip-off-residual", Protocol: "http",
			Domain: "off.example.test", PathPrefix: "/v3", StripPrefix: false,
			TargetUrl: "http://app:8080", Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
		"plain-empty-mws": {
			Id: "plain-empty-mws", ProjectId: &projectId, Name: "plain-empty-mws", Protocol: "http",
			Domain: "plain.example.test", PathPrefix: "/plain", StripPrefix: false,
			TargetUrl: "http://app:8080", Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
		},
	}

	client.routers = []routeport.TraefikRouter{
		{
			Name: "route-strip-ok-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`ok.example.test`) && PathPrefix(`/v1`)", Service: "route-strip-ok-service@file",
			Entrypoints: []string{"web"}, Middlewares: []string{"route-strip-ok-strip-prefix@file"},
		},
		{
			Name: "route-strip-prefix-drift-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`drift.example.test`) && PathPrefix(`/v2`)", Service: "route-strip-prefix-drift-service@file",
			Entrypoints: []string{"web"}, Middlewares: []string{"route-strip-prefix-drift-strip-prefix@file"},
		},
		{
			Name: "route-strip-off-residual-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`off.example.test`) && PathPrefix(`/v3`)", Service: "route-strip-off-residual-service@file",
			Entrypoints: []string{"web"}, Middlewares: []string{"route-strip-off-residual-strip-prefix@file"},
		},
		{
			Name: "route-plain-empty-mws-route@file", Provider: "file", Protocol: "http", Status: "enabled",
			Rule: "Host(`plain.example.test`) && PathPrefix(`/plain`)", Service: "route-plain-empty-mws-service@file",
			Entrypoints: []string{"web"}, Middlewares: []string{},
		},
	}
	client.services = []routeport.TraefikService{
		{Name: "route-strip-ok-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-strip-prefix-drift-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-strip-off-residual-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
		{Name: "route-plain-empty-mws-service@file", Provider: "file", Protocol: "http", Status: "enabled", Servers: []string{"http://app:8080"}},
	}
	client.middlewares = []routeport.TraefikHTTPMiddleware{
		{Name: "route-strip-ok-strip-prefix@file", Provider: "file", Status: "enabled", Type: "stripprefix", StripPrefixPrefixes: []string{"/v1"}},
		{Name: "route-strip-prefix-drift-strip-prefix@file", Provider: "file", Status: "enabled", Type: "stripprefix", StripPrefixPrefixes: []string{"/v1"}},
	}

	result, err := service.CheckRouteStatus(t.Context(), routeTestUserId, routeTestProjectId)
	if err != nil {
		t.Fatalf("CheckRouteStatus error = %v", err)
	}
	if client.queries != 3 {
		t.Fatalf("expected 3 API queries (routers + services + middlewares), got %d", client.queries)
	}
	byName := make(map[string]string, len(result.Items))
	for _, item := range result.Items {
		byName[item.RouteName] = item.RuntimeStatus
	}
	want := map[string]string{
		"strip-ok":           routeRuntimeConsistent,
		"strip-prefix-drift": routeRuntimeDrifted,
		"strip-off-residual": routeRuntimeDrifted,
		"plain-empty-mws":    routeRuntimeConsistent,
	}
	for name, status := range want {
		if byName[name] != status {
			t.Fatalf("%s runtime_status = %q, want %q", name, byName[name], status)
		}
	}
}

func strPtr(v string) *string { return &v }
func numPtr(v int) *int       { return &v }
