package orbit

import (
	"context"
	"strings"
	"testing"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type routeSecurityRecorder struct {
	RouteService
	portCall
	cert, key string
}

func (rec *routeSecurityRecorder) DeleteRoute(ctx context.Context, actor, project, route string) error {
	rec.record(ctx, actor, project, route)
	return nil
}

func (rec *routeSecurityRecorder) UploadRouteCert(ctx context.Context, actor, project, route, cert, key string) (model.RouteView, error) {
	rec.record(ctx, actor, project, route)
	rec.cert, rec.key = cert, key
	return model.RouteView{Route: model.Route{Id: route, HTTPSEnabled: true, CertType: "manual", CertPEM: &cert, CertKey: &key}}, nil
}

func (rec *routeSecurityRecorder) EnableRouteLetsEncrypt(ctx context.Context, actor, project, route, challenge string) (model.RouteView, error) {
	rec.record(ctx, actor, project, route, challenge)
	return model.RouteView{Route: model.Route{Id: route, HTTPSEnabled: true, CertType: "letsencrypt", AcmeChallenge: challenge, HTTP01Available: false, DNS01Available: true, ACMEChallengeHint: "Use DNS"}}, nil
}

func (rec *routeSecurityRecorder) EnableRouteMkcert(ctx context.Context, actor, project, route string) (model.RouteView, error) {
	rec.record(ctx, actor, project, route)
	return model.RouteView{Route: model.Route{Id: route, HTTPSEnabled: true, CertType: "mkcert"}}, nil
}

func (rec *routeSecurityRecorder) DisableRouteHTTPS(ctx context.Context, actor, project, route string) (model.RouteView, error) {
	rec.record(ctx, actor, project, route)
	return model.RouteView{Route: model.Route{Id: route}}, nil
}

func (rec *routeSecurityRecorder) ListTraefikRoutes(ctx context.Context, actor, project string) ([]routeport.TraefikRouter, error) {
	rec.record(ctx, actor, project)
	return []routeport.TraefikRouter{{Name: "api@file", Protocol: "http", Service: "api", TLS: true}}, nil
}

func (rec *routeSecurityRecorder) TraefikRouteConfig(ctx context.Context, actor, project string) (routedto.TraefikConfigView, error) {
	rec.record(ctx, actor, project)
	return routedto.TraefikConfigView{DashboardDomain: "dashboard.example.test", HTTPSEnabled: true, InternalDomain: "internal.test", ExternalDomain: "example.test"}, nil
}

func TestRouteHTTPSAndTraefikContracts(t *testing.T) {
	recorder := &routeSecurityRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Route: recorder, TransactionRunner: markedTransaction{}}))
	ids := map[string]any{"route_id": "route"}
	for _, tc := range []struct {
		operation     string
		args          map[string]any
		portArguments []string
		inTransaction bool
		certType      string
	}{
		{"enable_route_letsencrypt", map[string]any{"route_id": "route", "challenge": "dns"}, []string{"route", "dns"}, true, "letsencrypt"},
		{"enable_route_mkcert", ids, []string{"route"}, false, "mkcert"},
		{"disable_route_https", ids, []string{"route"}, true, ""},
	} {
		out := callToolOutput(t, session, "orbit_"+tc.operation, tc.args)
		recorder.check(t, tc.inTransaction, tc.portArguments...)
		checkWriteOutput(t, out, tc.operation, ids)
		route := out["route"].(map[string]any)
		if route["https_enabled"] != (tc.certType != "") || route["cert_type"] != tc.certType {
			t.Fatalf("%s route = %v", tc.operation, route)
		}
		if tc.operation == "enable_route_letsencrypt" && (route["acme_challenge"] != "dns" || route["http01_available"] != false || route["dns01_available"] != true || route["acme_challenge_hint"] != "Use DNS") {
			t.Fatalf("ACME settings = %v", route)
		}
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
	if config["dashboard_domain"] != "dashboard.example.test" || config["https_enabled"] != true || config["internal_domain"] != "internal.test" || config["external_domain"] != "example.test" {
		t.Fatalf("Traefik config = %v", config)
	}
}

func TestRouteCertificateUploadForwardsPairWithoutEchoingIt(t *testing.T) {
	recorder := &routeSecurityRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Route: recorder, TransactionRunner: markedTransaction{}}))
	const cert, key = "sample certificate contents", "sample private key contents"
	args := map[string]any{"route_id": "route", "cert_pem": cert, "cert_key": key}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_upload_route_cert", Arguments: args})
	if err != nil || result.IsError {
		t.Fatal("matching key pair was rejected", err)
	}
	recorder.check(t, true, "route")
	if recorder.cert != cert || recorder.key != key {
		t.Fatal("certificate pair was not forwarded intact")
	}
	output := structuredOutput(t, result)
	checkWriteOutput(t, output, "upload_route_cert", map[string]any{"route_id": "route"})
	route := output["route"].(map[string]any)
	if route["cert_type"] != "manual" || route["https_enabled"] != true {
		t.Fatal("manual HTTPS state missing from upload result")
	}
	for _, field := range []string{"cert_key", "cert_pem"} {
		if _, found := route[field]; found {
			t.Fatalf("upload returned %s", field)
		}
	}
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && (strings.Contains(text.Text, key) || strings.Contains(text.Text, cert)) {
			t.Fatal("upload exposed certificate material in text output")
		}
	}
}
