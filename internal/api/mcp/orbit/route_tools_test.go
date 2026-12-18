package orbit

import (
	"context"
	"testing"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRouteToolsMapCustomRouteFormFields(t *testing.T) {
	routeService := &routeToolService{}
	server, err := NewServer(withReadyScope(Dependencies{Route: routeService}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	byName := make(map[string]*mcp.Tool, len(tools.Tools))
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	for _, name := range []string{"orbit_list_routes", "orbit_get_route", "orbit_create_route", "orbit_update_route", "orbit_enable_route", "orbit_disable_route", "orbit_preview_route_sync", "orbit_confirm_route_sync", "orbit_check_route_status"} {
		if byName[name] == nil {
			t.Errorf("missing route tool %q", name)
		}
	}
	for _, removed := range []string{"orbit_upload_route_cert", "orbit_enable_route_letsencrypt", "orbit_enable_route_mkcert", "orbit_disable_route_https"} {
		if byName[removed] != nil {
			t.Errorf("removed route tool %q still registered", removed)
		}
	}

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_create_route", Arguments: map[string]any{
		"name": "api-route", "protocol": "http", "domain": "api.example.test",
		"path_prefix": "/api", "strip_prefix": true, "target_url": "https://origin.example.test:8443", "enabled": false,
		"https_mode": "manual", "pem_content": "PEM-DATA",
	}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(create route) err=%v res=%#v", err, result)
	}
	if routeService.createUserId != "actor" || routeService.createProjectId != "project-1" {
		t.Fatalf("create actor/project = %q/%q", routeService.createUserId, routeService.createProjectId)
	}
	created := routeService.createInput
	if created.Protocol != "http" || created.PathPrefix != "/api" || !created.StripPrefix || created.TargetUrl != "https://origin.example.test:8443" || created.ServiceId != "" || created.Enabled || created.HTTPSMode != "manual" || created.PEMContent != "PEM-DATA" {
		t.Fatalf("create input = %#v", created)
	}
	output := structuredOutput(t, result)
	route, ok := output["route"].(map[string]any)
	if !ok || route["strip_prefix"] != true || route["target_url"] != "https://origin.example.test:8443" || route["sync_status"] != "synced" || route["cert_summary"] == nil {
		t.Fatalf("create output route = %#v", output["route"])
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_route", Arguments: map[string]any{
		"route_id": "route-1", "protocol": "tcp", "domain": "redis.example.test", "path_prefix": "", "strip_prefix": false, "target_url": "",
		"listen_port": 16379, "service_id": "service-1", "component_name": "redis", "endpoint_protocol": "tcp",
		"endpoint_container_port": 6379, "enabled": true, "https_mode": "mkcert", "regenerate_cert": true,
	}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(update route) err=%v res=%#v", err, result)
	}
	updated := routeService.updateInput
	if updated.Protocol == nil || *updated.Protocol != "tcp" || updated.StripPrefix == nil || *updated.StripPrefix || updated.ListenPort == nil || *updated.ListenPort != 16379 || updated.ServiceId == nil || *updated.ServiceId != "service-1" || updated.ComponentName == nil || *updated.ComponentName != "redis" || updated.EndpointProtocol == nil || *updated.EndpointProtocol != "tcp" || updated.EndpointContainerPort == nil || *updated.EndpointContainerPort != 6379 || updated.Enabled == nil || !*updated.Enabled || updated.HTTPSMode == nil || *updated.HTTPSMode != "mkcert" || updated.RegenerateCert == nil || !*updated.RegenerateCert {
		t.Fatalf("update input = %#v", updated)
	}
	if updated.PathPrefix == nil || *updated.PathPrefix != "" || updated.TargetUrl == nil || *updated.TargetUrl != "" {
		t.Fatalf("update clearing fields = %#v", updated)
	}

	for _, toolName := range []string{"orbit_enable_route", "orbit_disable_route"} {
		result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: toolName, Arguments: map[string]any{"route_id": "route-1"}})
		if err != nil || result.IsError {
			t.Fatalf("CallTool(%s) err=%v res=%#v", toolName, err, result)
		}
	}
	if routeService.enableRouteId != "route-1" || routeService.disableRouteId != "route-1" {
		t.Fatalf("enable/disable Ids = %q/%q", routeService.enableRouteId, routeService.disableRouteId)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_preview_route_sync", Arguments: map[string]any{
		"route_id": "route-1",
	}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(preview route sync) err=%v res=%#v", err, result)
	}
	if routeService.previewUserId != "actor" || routeService.previewProjectId != "project-1" || routeService.previewInput.RouteId != "route-1" || routeService.previewInput.OrphanRouteName != "" {
		t.Fatalf("preview input = %q/%q/%#v", routeService.previewUserId, routeService.previewProjectId, routeService.previewInput)
	}
	previewOutput := structuredOutput(t, result)
	item, ok := previewOutput["item"].(map[string]any)
	if !ok || item["route_id"] != "route-1" || item["business_hash"] != "business-hash" || item["publication_hash"] != "publication-hash" {
		t.Fatalf("preview output = %#v", previewOutput)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_preview_route_sync", Arguments: map[string]any{
		"orphan_route_name": "stale-api",
	}})
	if err != nil || result.IsError || routeService.previewInput.OrphanRouteName != "stale-api" || routeService.previewInput.RouteId != "" {
		t.Fatalf("CallTool(preview orphan route sync) err=%v input=%#v res=%#v", err, routeService.previewInput, result)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_confirm_route_sync", Arguments: map[string]any{
		"route_id": "route-1", "business_hash": "business-hash", "publication_hash": "publication-hash", "force_overwrite": true,
	}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(confirm route sync) err=%v res=%#v", err, result)
	}
	if routeService.confirmUserId != "actor" || routeService.confirmProjectId != "project-1" || routeService.confirmInput.RouteId != "route-1" || routeService.confirmInput.BusinessHash != "business-hash" || routeService.confirmInput.PublicationHash != "publication-hash" || !routeService.confirmInput.ForceOverwrite {
		t.Fatalf("confirm input = %q/%q/%#v", routeService.confirmUserId, routeService.confirmProjectId, routeService.confirmInput)
	}
	confirmOutput := structuredOutput(t, result)
	resourceIds, _ := confirmOutput["resource_ids"].(map[string]any)
	if resourceIds["route_id"] != "route-1" || confirmOutput["code"] != "route_sync_incomplete" || confirmOutput["result"] == nil {
		t.Fatalf("confirm output = %#v", confirmOutput)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_check_route_status", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(check route status) err=%v res=%#v", err, result)
	}
	statusOut := structuredOutput(t, result)
	if statusOut["checked_at"] == "" || len(statusOut["items"].([]any)) != 1 {
		t.Fatalf("check status output = %#v", statusOut)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_routes", Arguments: map[string]any{}})
	if err != nil || result.IsError || routeService.listProjectId != "project-1" || routeService.listPage != 1 || routeService.listPerPage != 100 {
		t.Fatalf("list result/input = %#v / %q / %d / %d", result, routeService.listProjectId, routeService.listPage, routeService.listPerPage)
	}
	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_route", Arguments: map[string]any{"route_id": "route-1"}})
	if err != nil || result.IsError || routeService.getRouteId != "route-1" {
		t.Fatalf("get result/input = %#v / %q", result, routeService.getRouteId)
	}
}

type routeToolService struct {
	RouteService
	createUserId     string
	createProjectId  string
	createInput      routedto.RouteCreateInput
	updateInput      routedto.RouteUpdateInput
	enableRouteId    string
	disableRouteId   string
	listProjectId    string
	listPage         int
	listPerPage      int
	listStatus       string
	getRouteId       string
	previewUserId    string
	previewProjectId string
	previewInput     routedto.RouteSyncPreviewInput
	confirmUserId    string
	confirmProjectId string
	confirmInput     routedto.RouteSyncConfirmInput
}

func (s *routeToolService) ListRoutes(_ context.Context, _ string, projectId string, page, perPage int, _ string, status string) (repository.Page[model.RouteView], error) {
	s.listProjectId, s.listPage, s.listPerPage, s.listStatus = projectId, page, perPage, status
	return repository.Page[model.RouteView]{Items: []model.RouteView{s.route("route-1", false)}, Total: 1, Page: page, PerPage: perPage}, nil
}

func (s *routeToolService) CreateRoute(_ context.Context, userId, projectId string, input routedto.RouteCreateInput) (model.RouteView, error) {
	s.createUserId, s.createProjectId, s.createInput = userId, projectId, input
	route := s.route("route-1", input.Enabled)
	route.Name, route.Protocol, route.Domain, route.PathPrefix, route.StripPrefix, route.TargetUrl = input.Name, input.Protocol, input.Domain, input.PathPrefix, input.StripPrefix, input.TargetUrl
	return route, nil
}

func (s *routeToolService) RouteForUser(_ context.Context, _ string, _ string, routeId string) (model.RouteView, error) {
	s.getRouteId = routeId
	return s.route(routeId, false), nil
}

func (s *routeToolService) UpdateRoute(_ context.Context, _ string, _ string, _ string, input routedto.RouteUpdateInput) (model.RouteView, error) {
	s.updateInput = input
	return s.route("route-1", input.Enabled != nil && *input.Enabled), nil
}

func (s *routeToolService) EnableRoute(_ context.Context, _ string, _ string, routeId string) (model.RouteView, error) {
	s.enableRouteId = routeId
	return s.route(routeId, true), nil
}

func (s *routeToolService) DisableRoute(_ context.Context, _ string, _ string, routeId string) (model.RouteView, error) {
	s.disableRouteId = routeId
	return s.route(routeId, false), nil
}

func (s *routeToolService) PreviewRouteSync(_ context.Context, userId, projectId string, input routedto.RouteSyncPreviewInput) (routedto.RouteSyncPreview, error) {
	s.previewUserId, s.previewProjectId, s.previewInput = userId, projectId, input
	routeId, routeName, action := input.RouteId, "api-route", "publish"
	if input.OrphanRouteName != "" {
		routeId, routeName, action = "deleted-route-1", input.OrphanRouteName, "withdraw"
	}
	return routedto.RouteSyncPreview{
		Item: routedto.RouteSyncPlanItem{
			RouteId: routeId, Action: action, RouteName: routeName,
			BusinessHash: "business-hash", PublicationHash: "publication-hash", ExternalFileChanged: true,
			Rule: &routedto.RouteSyncRule{Protocol: "http", Match: "Host(`api.example.test`)", Target: "https://origin.example.test:8443"},
		},
	}, nil
}

func (s *routeToolService) ConfirmRouteSync(_ context.Context, userId, projectId string, input routedto.RouteSyncConfirmInput) (routedto.RouteSyncConfirmResult, error) {
	s.confirmUserId, s.confirmProjectId = userId, projectId
	s.confirmInput = input
	return routedto.RouteSyncConfirmResult{Code: "route_sync_incomplete", Result: routedto.RouteSyncResult{RouteId: input.RouteId, Code: "route_sync_publish_permission_denied"}}, nil
}

func (s *routeToolService) CheckRouteStatus(_ context.Context, _, _ string) (routedto.RouteStatusCheckResult, error) {
	return routedto.RouteStatusCheckResult{
		CheckedAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC),
		Items: []routedto.RouteStatusCheckItem{{
			RouteId: "route-1", RouteName: "api-route", Protocol: "http", RecordedEnabled: true,
			SyncStatus: "synced", RuntimeStatus: "consistent", ExpectedRule: "[http] Host(`api.example.test`) -> https://origin.example.test:8443",
			ObservedRule: "[http] Host(`api.example.test`) -> https://origin.example.test:8443", Differences: []string{},
		}},
	}, nil
}

func (s *routeToolService) route(routeId string, enabled bool) model.RouteView {
	projectId := "project-1"
	syncedAt := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	return model.RouteView{
		Route: model.Route{
			Id: routeId, ProjectId: &projectId, Name: "api-route", Protocol: "http", Domain: "api.example.test",
			PathPrefix: "/", TargetUrl: "https://origin.example.test:8443", Enabled: enabled, CertType: "manual",
			SyncedAt: &syncedAt,
		},
		SyncStatus: model.RouteSyncStatusSynced,
		CertSummary: &model.RouteCertificateSummary{
			Subject: "CN=api.example.test", DNSNames: []string{"api.example.test"}, Issuer: "CN=CA",
			NotBefore: syncedAt.Add(-time.Hour), NotAfter: syncedAt.Add(time.Hour), MatchesDomain: true,
		},
	}
}
