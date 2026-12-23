package orbit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestListProjectsReturnsNameCodeAndActiveState(t *testing.T) {
	server := newScopedServer(t, Dependencies{Project: &readyProjectService{projects: []model.Project{
		{Id: "project-1", Name: "Demo", Code: "demo", IsActive: true},
		{Id: "project-2", Name: "Demo", Code: "demo-b", IsActive: false},
	}}})
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_projects"})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(list projects) result=%#v err=%v", result, err)
	}
	output := structuredOutput(t, result)
	projects, ok := output["projects"].([]any)
	if !ok || len(projects) != 2 {
		t.Fatalf("projects = %#v", output["projects"])
	}
	first, ok := projects[0].(map[string]any)
	if !ok || first["id"] != "project-1" || first["name"] != "Demo" || first["code"] != "demo" || first["is_active"] != true {
		t.Fatalf("first project = %#v", projects[0])
	}
}

func TestProjectLevelToolsRequireSelection(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatal("CallTool() IsError = false, want true")
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(content.Text, "project_not_selected") {
		t.Fatalf("error text = %#v", result.Content)
	}
}

func TestSelectProjectConfirmsReadyScope(t *testing.T) {
	server := newReadyServer(t, Dependencies{SelectedProjectId: ""})
	session := connectInMemory(t, server)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_select_project", Arguments: map[string]any{"project_id": "project-1"}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(select project) result=%#v err=%v", result, err)
	}
	output := structuredOutput(t, result)
	project, ok := output["project"].(map[string]any)
	if !ok || project["id"] != "project-1" || project["code"] != "demo" {
		t.Fatalf("select project = %#v", output["project"])
	}
	if _, ok := output["environment"].(map[string]any); !ok {
		t.Fatalf("select environment = %#v", output["environment"])
	}
	if _, ok := output["gateway"].(map[string]any); !ok {
		t.Fatalf("select gateway = %#v", output["gateway"])
	}
	current, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
	if err != nil || current.IsError {
		t.Fatalf("CallTool(current project) result=%#v err=%v", current, err)
	}
	currentOutput := structuredOutput(t, current)
	currentProject, ok := currentOutput["project"].(map[string]any)
	if !ok || currentProject["id"] != "project-1" {
		t.Fatalf("current project = %#v", currentOutput["project"])
	}
}

func TestProjectScopeDoesNotRequireSuccessfulProbe(t *testing.T) {
	failed := model.EnvironmentProbeStatusFailed
	for _, probeStatus := range []*string{nil, &failed} {
		environment := readyEnvironmentView("project-1")
		environment.TargetRevision++
		environment.Accesses[0].LastProbeStatus = probeStatus
		c := core{deps: Dependencies{
			ActorUserId: "actor", Project: &readyProjectService{},
			Environment: &environmentToolService{environment: environment}, Gateway: &readyGatewayService{},
		}}
		if _, err := c.selectProject(context.Background(), "project-1"); err != nil {
			t.Fatal(err)
		}
		if projectId, _, err := c.requireReadyEnvironment(context.Background()); err != nil || projectId != "project-1" {
			t.Fatalf("project scope = %q, %v", projectId, err)
		}
	}
}

func TestProjectSummaryMarksEnvironmentReadyOnlyWhenNodeHasActiveAccess(t *testing.T) {
	env := readyEnvironmentView("project-1")
	env.ActiveAccessId = nil
	env.Accesses[0].IsActiveOnNode = false
	session := connectInMemory(t, newScopedServer(t, Dependencies{
		Environment: &environmentToolService{environment: env},
	}))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(current project) = %+v, %v", result, err)
	}
	out := structuredOutput(t, result)
	if out["environment_ready"] != false || out["current_node_id"] != "node-a" || out["active_access_id"] != nil {
		t.Fatalf("summary without active access = %#v", out)
	}
}

func TestScopesWithoutEnvironmentOrGateway(t *testing.T) {
	for _, tc := range []struct {
		name        string
		environment EnvironmentService
		gateway     GatewayService
		ready       bool
	}{
		{"no environment", missingEnvironmentService{}, nil, false},
		{"environment without gateway", &environmentToolService{environment: readyEnvironmentView("project-1")}, missingGatewayService{}, true},
		{"gateway without service", &environmentToolService{environment: readyEnvironmentView("project-1")}, &readyGatewayService{gateway: gatewaydto.GatewayView{Application: model.Application{Id: "gateway-1"}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := connectInMemory(t, newReadyServer(t, Dependencies{
				Environment: tc.environment, Gateway: tc.gateway, Application: &mountApplicationService{},
				Service: &serviceOverlayToolService{}, Deployment: &deploymentListRecorder{},
				ServiceStatusCheck: &statusCheckRecorder{},
			}))
			call := func(name string, args map[string]any) *mcp.CallToolResult {
				t.Helper()
				r, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			for _, name := range []string{"orbit_select_project", "orbit_get_current_project"} {
				var args map[string]any
				if name == "orbit_select_project" {
					args = map[string]any{"project_id": "project-1"}
				}
				r := call(name, args)
				if r.IsError {
					t.Fatal(r.Content)
				}
				out := structuredOutput(t, r)
				if out["environment_ready"] != tc.ready || out["gateway_ready"] != false {
					t.Fatalf("summary = %#v", out)
				}
			}
			if r := call("orbit_get_application", map[string]any{"application_id": "app"}); r.IsError {
				t.Fatal(r.Content)
			}
			if r := call("orbit_get_version", map[string]any{"version_id": "version-1"}); r.IsError {
				t.Fatal(r.Content)
			}
			if r := call("orbit_get_service", map[string]any{"service_id": "service-1"}); r.IsError {
				t.Fatal(r.Content)
			}
			for name, args := range map[string]map[string]any{
				"orbit_get_project_environment":      nil,
				"orbit_preview_service_status_check": nil,
				"orbit_confirm_service_status_check": {"service_id": "service-1", "token": "reviewed"},
				"orbit_list_deployments":             nil,
			} {
				r := call(name, args)
				if tc.ready && r.IsError {
					t.Fatalf("%s: %v", name, r.Content)
				}
				if !tc.ready && (!r.IsError || !strings.HasPrefix(r.Content[0].(*mcp.TextContent).Text, "project_not_ready:")) {
					t.Fatalf("%s: want project_not_ready, got %+v", name, r)
				}
			}
			if r := call("orbit_list_routes", nil); !r.IsError || !strings.Contains(r.Content[0].(*mcp.TextContent).Text, "project_not_ready") {
				t.Fatalf("gateway result = %+v", r)
			}
			if r := call("orbit_select_project", map[string]any{"project_id": "not-a-member"}); !r.IsError {
				t.Fatal("selected unauthorized project")
			}
			if r := call("orbit_get_current_project", nil); r.IsError || structuredOutput(t, r)["project"].(map[string]any)["id"] != "project-1" {
				t.Fatal("failed selection changed current project")
			}
		})
	}
}

func TestSelectProjectCanSwitchConnectionScope(t *testing.T) {
	projects := &readyProjectService{projects: []model.Project{
		{Id: "project-1", Name: "Demo", Code: "demo", IsActive: true},
		{Id: "project-2", Name: "Other", Code: "other", IsActive: true},
	}}
	server := newReadyServer(t, Dependencies{SelectedProjectId: "", Project: projects})
	session := connectInMemory(t, server)
	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_select_project", Arguments: map[string]any{"project_id": "project-1"}}); err != nil {
		t.Fatalf("select project-1: %v", err)
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_select_project", Arguments: map[string]any{"project_id": "project-2"}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(select project-2) result=%#v err=%v", result, err)
	}
	output := structuredOutput(t, result)
	project, ok := output["project"].(map[string]any)
	if !ok || project["id"] != "project-2" {
		t.Fatalf("switched project = %#v", output["project"])
	}
}

func TestFixedDialogueScopeRejectsProjectSwitch(t *testing.T) {
	projects := &readyProjectService{projects: []model.Project{
		{Id: "project-1", Name: "Demo", Code: "demo", IsActive: true},
		{Id: "project-2", Name: "Other", Code: "other", IsActive: true},
	}}
	server := newScopedServer(t, Dependencies{SelectedProjectId: "project-1", ScopeFixed: true, Project: projects})
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_select_project", Arguments: map[string]any{"project_id": "project-2"}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatal("CallTool() IsError = false, want true")
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(content.Text, "project_scope_fixed") {
		t.Fatalf("error text = %#v", result.Content)
	}
}

func TestProjectLevelToolSchemasOmitProjectId(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	tools, err := connectInMemory(t, server).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	selectSchema := toolInputSchema(t, byName["orbit_select_project"])
	if _, ok := selectSchema.Properties["project_id"]; !ok {
		t.Fatal("orbit_select_project must require project_id")
	}
	for _, name := range []string{
		"orbit_list_applications", "orbit_create_application", "orbit_list_routes", "orbit_create_route",
		"orbit_list_gateways", "orbit_provision_gateway", "orbit_get_project_environment",
		"orbit_create_environment_access", "orbit_update_environment_access", "orbit_delete_environment_access", "orbit_activate_environment_access",
		"orbit_get_dns_config", "orbit_list_dns_domains", "orbit_set_dns_domain_enabled",
	} {
		schema := toolInputSchema(t, byName[name])
		if _, ok := schema.Properties["project_id"]; ok {
			t.Fatalf("%s schema still has project_id", name)
		}
	}
}

func TestApplicationUsesSelectedProjectScope(t *testing.T) {
	application := &selectedProjectApplicationService{}
	server := newScopedServer(t, Dependencies{Application: application})
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_application", Arguments: map[string]any{"application_id": "application-1"}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() IsError = true, result = %#v", result)
	}
	if application.projectId != "project-1" {
		t.Fatalf("ApplicationForUser project_id = %q, want project-1", application.projectId)
	}
}

func TestProvisionGatewayDoesNotCreateMissingGateway(t *testing.T) {
	view := readyGatewayView("project-1")
	gateway := &readyGatewayService{provision: gatewaydto.ProvisionGatewayResult{
		Gateway: view, Service: *view.Service, GatewayCreated: false, ServiceCreated: false,
	}}
	server := newScopedServer(t, Dependencies{Gateway: gateway})
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_provision_gateway"})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(provision gateway) result=%#v err=%v", result, err)
	}
	output := structuredOutput(t, result)
	created, _ := output["created"].(map[string]any)
	if created["gateway"] == true || created["service"] == true {
		t.Fatalf("provision created resources: %#v", output)
	}
}

func TestUpdateGatewayPassesBothDomainsAndCanClearExternalDomain(t *testing.T) {
	gateway := &readyGatewayService{gateway: readyGatewayView("project-1")}
	server := newScopedServer(t, Dependencies{Gateway: gateway})
	session := connectInMemory(t, server)

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "orbit_update_gateway",
		Arguments: map[string]any{
			"gateway_id": "gateway-1", "internal_domain": "internal.example.test", "external_domain": "example.com",
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(update gateway) result=%#v err=%v", result, err)
	}
	if gateway.update.InternalDomain == nil || *gateway.update.InternalDomain != "internal.example.test" || gateway.update.ExternalDomain == nil || *gateway.update.ExternalDomain != "example.com" {
		t.Fatalf("gateway update input = %#v", gateway.update)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_update_gateway",
		Arguments: map[string]any{"gateway_id": "gateway-1", "external_domain": ""},
	})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(clear external domain) result=%#v err=%v", result, err)
	}
	if gateway.update.ExternalDomain == nil || *gateway.update.ExternalDomain != "" || gateway.gateway.Config.InternalDomain != "internal.example.test" {
		t.Fatalf("gateway clear input or state = %#v, %#v", gateway.update, gateway.gateway.Config)
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "orbit_get_gateway", Arguments: map[string]any{"gateway_id": "gateway-1"},
	})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(get gateway) result=%#v err=%v", result, err)
	}
	output, ok := structuredOutput(t, result)["gateway"].(map[string]any)
	if !ok || output["internal_domain"] != "internal.example.test" || output["external_domain"] != "" {
		t.Fatalf("gateway output = %#v", output)
	}
}

func TestGatewayOutputIncludesSafeReadbackFieldsWithoutRawToken(t *testing.T) {
	view := readyGatewayView("project-1")
	view.Config.RestReadyTimeoutSeconds = 45
	view.Config.AcmeProfile = "dns"
	view.Config.AcmeEmail = "ops@example.com"
	view.HasDNSApiToken = true

	out := gatewayOutput(view)
	encoded, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"dns_api_token"`) {
		t.Fatalf("gatewayOutput must not expose dns_api_token field: %s", encoded)
	}
	if out["rest_ready_timeout_seconds"] != 45 || out["acme_profile"] != "dns" || out["acme_email"] != "ops@example.com" || out["has_dns_api_token"] != true {
		t.Fatalf("gatewayOutput safe readback fields = %#v", out)
	}

	view.HasDNSApiToken = false
	if gatewayOutput(view)["has_dns_api_token"] != false {
		t.Fatal("expected has_dns_api_token=false when project DNS token is unset")
	}

	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := connectInMemory(t, server).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "orbit_update_gateway" {
			schema := toolInputSchema(t, tool)
			if _, ok := schema.Properties["dns_api_token"]; ok {
				t.Fatal("orbit_update_gateway schema must omit dns_api_token")
			}
			return
		}
	}
	t.Fatal("orbit_update_gateway tool not found")
}

type missingEnvironmentService struct{ EnvironmentService }

type missingGatewayService struct{ GatewayService }

func (missingGatewayService) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	return repository.Page[gatewaydto.GatewayView]{}, nil
}

func (missingEnvironmentService) EnvironmentForUser(context.Context, string, string) (environmentdto.View, error) {
	return environmentdto.View{}, apperror.New(apperror.KindNotFound, "Environment not found")
}

type selectedProjectApplicationService struct {
	ApplicationService
	projectId string
}

func (s *selectedProjectApplicationService) ApplicationForUser(_ context.Context, _, projectId, applicationId string) (model.Application, error) {
	s.projectId = projectId
	return model.Application{Id: applicationId, ProjectId: &projectId}, nil
}

func toolInputSchema(t *testing.T, tool *mcp.Tool) (schema struct {
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
}) {
	t.Helper()
	if tool == nil {
		t.Fatal("tool is nil")
		return schema
	}
	encoded, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	if err := json.Unmarshal(encoded, &schema); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	return schema
}
