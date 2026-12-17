package orbit

import (
	"context"
	"strings"
	"testing"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type routeSecurityRecorder struct {
	RouteService
	portCall
	httpsMode string
	pem       string
}

func (rec *routeSecurityRecorder) DeleteRoute(ctx context.Context, actor, project, route string) error {
	rec.record(ctx, actor, project, route)
	return nil
}

func (rec *routeSecurityRecorder) CreateRoute(ctx context.Context, actor, project string, input routedto.RouteCreateInput) (model.RouteView, error) {
	rec.record(ctx, actor, project, input.Name, input.HTTPSMode)
	rec.httpsMode = input.HTTPSMode
	rec.pem = input.PEMContent
	return model.RouteView{
		Route: model.Route{
			Id: "route", Name: input.Name, HTTPSEnabled: input.HTTPSMode != "" && input.HTTPSMode != "http",
			CertType: "manual", AcmeChallenge: "http", HTTP01Available: true, DNS01Available: false, ACMEChallengeHint: "Use HTTP",
		},
		SyncStatus: model.RouteSyncStatusNotSynced,
	}, nil
}

func (rec *routeSecurityRecorder) UpdateRoute(ctx context.Context, actor, project, route string, input routedto.RouteUpdateInput) (model.RouteView, error) {
	mode := ""
	if input.HTTPSMode != nil {
		mode = *input.HTTPSMode
	}
	rec.record(ctx, actor, project, route, mode)
	rec.httpsMode = mode
	if input.PEMContent != nil {
		rec.pem = *input.PEMContent
	}
	return model.RouteView{
		Route: model.Route{
			Id: route, HTTPSEnabled: mode != "http", CertType: "letsencrypt", AcmeChallenge: "dns",
			HTTP01Available: false, DNS01Available: true, ACMEChallengeHint: "Use DNS",
		},
		SyncStatus: model.RouteSyncStatusPending,
	}, nil
}

func (rec *routeSecurityRecorder) CheckRouteStatus(ctx context.Context, actor, project string) (routedto.RouteStatusCheckResult, error) {
	rec.record(ctx, actor, project)
	return routedto.RouteStatusCheckResult{
		CheckedAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC),
		Items: []routedto.RouteStatusCheckItem{{
			RouteId: "route", RouteName: "api", Protocol: "https", RecordedEnabled: true,
			SyncStatus: "synced", RuntimeStatus: "consistent", ExpectedRule: "[https] Host(`api.example.test`) -> http://app:8080",
			ObservedRule: "[https] Host(`api.example.test`) -> http://app:8080", Differences: []string{},
		}},
	}, nil
}

func (rec *routeSecurityRecorder) ListTraefikRoutes(ctx context.Context, actor, project string) ([]routeport.TraefikRouter, error) {
	rec.record(ctx, actor, project)
	return []routeport.TraefikRouter{{Name: "api@file", Protocol: "http", Service: "api", TLS: true}}, nil
}

func (rec *routeSecurityRecorder) TraefikRouteConfig(ctx context.Context, actor, project string) (routedto.TraefikConfigView, error) {
	rec.record(ctx, actor, project)
	return routedto.TraefikConfigView{
		DashboardDomain: "dashboard.example.test", HTTPSEnabled: true,
		InternalDomain: "internal.test", ExternalDomain: "example.test",
		HTTP01Available: true, DNS01Available: false, ACMEChallengeHint: "DNS token missing",
	}, nil
}

func TestRouteHTTPSAndTraefikContracts(t *testing.T) {
	recorder := &routeSecurityRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Route: recorder, TransactionRunner: markedTransaction{}}))
	ids := map[string]any{"route_id": "route"}

	created := callToolOutput(t, session, "orbit_create_route", map[string]any{
		"name": "api", "protocol": "http", "domain": "api.example.test", "target_url": "http://app:8080", "https_mode": "mkcert",
	})
	recorder.check(t, false, "api", "mkcert")
	checkWriteOutput(t, created, "create_route", ids)
	if route := created["route"].(map[string]any); route["https_enabled"] != true || route["sync_status"] != "not_synced" {
		t.Fatalf("create_route = %v", route)
	}

	updated := callToolOutput(t, session, "orbit_update_route", map[string]any{
		"route_id": "route", "https_mode": "letsencrypt_dns",
	})
	recorder.check(t, false, "route", "letsencrypt_dns")
	checkWriteOutput(t, updated, "update_route", ids)
	route := updated["route"].(map[string]any)
	if route["cert_type"] != "letsencrypt" || route["acme_challenge"] != "dns" || route["http01_available"] != false || route["dns01_available"] != true || route["acme_challenge_hint"] != "Use DNS" {
		t.Fatalf("ACME settings = %v", route)
	}

	deleted := callToolOutput(t, session, "orbit_delete_route", ids)
	recorder.check(t, true, "route")
	checkWriteOutput(t, deleted, "delete_route", ids)

	routes := callToolOutput(t, session, "orbit_list_traefik_routes", nil)["routes"].([]any)
	recorder.check(t, false)
	if len(routes) != 1 {
		t.Fatalf("Traefik routes = %v", routes)
	}
	router := routes[0].(map[string]any)
	if router["name"] != "api@file" || router["protocol"] != "http" || router["service"] != "api" || router["tls"] != true {
		t.Fatalf("Traefik router = %v", router)
	}

	config := callToolOutput(t, session, "orbit_get_traefik_route_config", nil)
	recorder.check(t, false)
	if config["dashboard_domain"] != "dashboard.example.test" || config["https_enabled"] != true || config["internal_domain"] != "internal.test" || config["external_domain"] != "example.test" || config["http01_available"] != true || config["dns01_available"] != false || config["acme_challenge_hint"] != "DNS token missing" {
		t.Fatalf("Traefik config = %v", config)
	}

	status := callToolOutput(t, session, "orbit_check_route_status", nil)
	recorder.check(t, false)
	items := status["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["runtime_status"] != "consistent" {
		t.Fatalf("check route status = %v", status)
	}
}

func TestRouteCreateAndUpdateForwardPEMWithoutEchoingIt(t *testing.T) {
	recorder := &routeSecurityRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Route: recorder, TransactionRunner: markedTransaction{}}))
	const pemBundle = "-----BEGIN CERTIFICATE-----\nsample cert\n-----END CERTIFICATE-----\n-----BEGIN PRIVATE KEY-----\nsample secret key\n-----END PRIVATE KEY-----"
	args := map[string]any{
		"route_id": "route", "https_mode": "manual", "pem_content": pemBundle,
	}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_update_route", Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("orbit_update_route rejected PEM: err=%v res=%+v", err, result)
	}
	recorder.check(t, false, "route", "manual")
	if recorder.pem != pemBundle {
		t.Fatal("PEM bundle was not forwarded intact")
	}
	output := structuredOutput(t, result)
	checkWriteOutput(t, output, "update_route", map[string]any{"route_id": "route"})
	route := output["route"].(map[string]any)
	for _, field := range []string{"cert_key", "cert_pem"} {
		if _, found := route[field]; found {
			t.Fatalf("update returned %s", field)
		}
	}
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && (strings.Contains(text.Text, "sample secret key") || strings.Contains(text.Text, "sample cert")) {
			t.Fatal("update exposed certificate material in text output")
		}
	}
}

func TestUpdateRouteRejectsEmptyUpdate(t *testing.T) {
	recorder := &routeSecurityRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Route: recorder, TransactionRunner: markedTransaction{}}))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "orbit_update_route",
		Arguments: map[string]any{"route_id": "route-1"},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "at least one Route field") {
		t.Fatalf("expected validation error for empty route update, got %#v", result)
	}
	if recorder.arguments != nil {
		t.Fatalf("Route.UpdateRoute must not be invoked on empty update: %v", recorder.arguments)
	}
}
