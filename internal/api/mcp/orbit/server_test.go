package orbit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestToolListIncludesFlatCollectionSchemas(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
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
	for _, schema := range []struct {
		tool     string
		property string
	}{
		{"orbit_update_version_component_identity", "group_add"},
		{"orbit_update_version_component_endpoints", "endpoints"},
		{"orbit_update_version_component_env", "env"},
		{"orbit_update_version_component_mounts", "mounts"},
		{"orbit_update_version_component_dependencies", "dependencies"},
		{"orbit_update_version_component_devices", "devices"},
		{"orbit_update_version_component_advanced", "tmpfs"},
		{"orbit_update_version_component_advanced", "ulimits"},
		{"orbit_update_service_env", "env"},
	} {
		assertFlatArrayProperty(t, byName[schema.tool], schema.property)
	}
	assertFlatObjectProperty(t, byName["orbit_update_version_component_advanced"], "resources")
}

func TestServerReportsPomeloMCPImplementation(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}

	serverInfo := connectInMemory(t, server).InitializeResult().ServerInfo
	if serverInfo == nil || serverInfo.Name != "pomelo-orbit-mcp" {
		t.Fatalf("InitializeResult().ServerInfo = %#v, want name pomelo-orbit-mcp", serverInfo)
	}
}

func TestProjectEnvironmentToolsUseProjectScopeWithoutInitializationCredentials(t *testing.T) {
	revision := int64(3)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	activeId := "access-ssh-1"
	environment := &environmentToolService{environment: environmentdto.View{
		Id: "environment-1", ProjectId: "project-1", Code: "project",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
		TargetRevision: 3, CurrentNodeId: "node-a", ActiveAccessId: &activeId,
		LocalDisplay: environmentdto.LocalDisplaySnapshot{NodeId: "node-a", Platform: model.EnvironmentPlatformLinux, Host: "orbit-host", Username: "orbit"},
		Accesses: []environmentdto.AccessView{{
			Id: activeId, EnvironmentId: "environment-1", Name: "ssh-primary",
			TargetType: model.EnvironmentTargetTypeSSH, IsActiveOnNode: true, CanActivateOnNode: true,
			Revision: 3, LastProbeRevision: &revision, LastProbeStatus: &probeStatus,
			SSH: &environmentdto.SSHAccessView{
				Host: "host.example.test", Port: 22, Username: "orbit", HasCredential: true,
				HostKeyFingerprint: "SHA256:abc",
				HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable,
			},
		}},
	}}
	server, err := NewServer(withReadyScope(Dependencies{Environment: environment}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)

	getResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_project_environment"})
	if err != nil || getResult.IsError {
		t.Fatalf("CallTool(get environment) result=%#v err=%v", getResult, err)
	}
	getOutput := structuredOutput(t, getResult)
	if getOutput["project_id"] != "project-1" || environment.userId != "actor" || environment.projectId != "project-1" {
		t.Fatalf("get environment scope = output %#v service %#v", getOutput, environment)
	}
	envMap := getOutput["environment"].(map[string]any)
	accesses := envMap["accesses"].([]any)
	sshOutput := accesses[0].(map[string]any)["ssh"].(map[string]any)
	if sshOutput["host_identity_policy"] != model.EnvironmentHostIdentityPolicyStable {
		t.Fatalf("SSH policy output = %#v", sshOutput)
	}

	updateResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_update_project_environment",
		Arguments: map[string]any{"platform": "linux", "workspace_root": "/srv/orbit-next"},
	})
	if err != nil || updateResult.IsError {
		t.Fatalf("CallTool(update environment) result=%#v err=%v", updateResult, err)
	}
	if environment.updateEnv.Platform != "linux" || environment.updateEnv.WorkspaceRoot != "/srv/orbit-next" {
		t.Fatalf("update env input = %#v", environment.updateEnv)
	}

	createResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "orbit_create_environment_access",
		Arguments: map[string]any{
			"name": "ssh-backup", "target_type": "ssh", "activate": true,
			"ssh": map[string]any{"host": "backup.example.test", "port": 2222, "username": "orbit", "host_identity_policy": model.EnvironmentHostIdentityPolicyStable},
		},
	})
	if err != nil || createResult.IsError {
		t.Fatalf("CallTool(create access) result=%#v err=%v", createResult, err)
	}
	if environment.createAccess.Name != "ssh-backup" || environment.createAccess.SSH == nil ||
		environment.createAccess.SSH.HostIdentityPolicy == nil || *environment.createAccess.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable ||
		environment.createAccess.Activate == nil || !*environment.createAccess.Activate {
		t.Fatalf("create access input = %#v", environment.createAccess)
	}

	updateAccessResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "orbit_update_environment_access",
		Arguments: map[string]any{
			"access_id": activeId, "name": "ssh-renamed", "bind_to_node": true,
			"ssh": map[string]any{"host": "host.example.test", "port": 22, "username": "orbit"},
		},
	})
	if err != nil || updateAccessResult.IsError {
		t.Fatalf("CallTool(update access) result=%#v err=%v", updateAccessResult, err)
	}
	if environment.accessId != activeId || environment.updateAccess.Name != "ssh-renamed" || !environment.updateAccess.BindToNode || environment.updateAccess.SSH.HostIdentityPolicy != nil {
		t.Fatalf("update access input = %#v accessId=%q", environment.updateAccess, environment.accessId)
	}

	activateResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_activate_environment_access",
		Arguments: map[string]any{"access_id": activeId},
	})
	if err != nil || activateResult.IsError || environment.accessId != activeId {
		t.Fatalf("CallTool(activate access) result=%#v err=%v", activateResult, err)
	}

	deleteResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_delete_environment_access",
		Arguments: map[string]any{"access_id": activeId},
	})
	if err != nil || deleteResult.IsError || environment.accessId != activeId {
		t.Fatalf("CallTool(delete access) result=%#v err=%v", deleteResult, err)
	}

	encodedUpdate, err := json.Marshal(structuredOutput(t, updateResult))
	if err != nil {
		t.Fatalf("marshal update output: %v", err)
	}
	if strings.Contains(string(encodedUpdate), "PRIVATE KEY") || strings.Contains(strings.ToLower(string(encodedUpdate)), "private_key") {
		t.Fatalf("update output exposed private key: %s", encodedUpdate)
	}
	getEncoded, err := json.Marshal(getOutput)
	if err != nil {
		t.Fatalf("marshal get output: %v", err)
	}
	if strings.Contains(string(getEncoded), "authorized_keys") || strings.Contains(strings.ToLower(string(getEncoded)), "private_key") {
		t.Fatalf("get output exposed initialization credentials: %s", getEncoded)
	}

	probeResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_probe_project_environment",
		Arguments: map[string]any{"access_id": activeId},
	})
	if err != nil || probeResult.IsError {
		t.Fatalf("CallTool(probe environment) result=%#v err=%v", probeResult, err)
	}
	if environment.probeCalls != 1 || environment.probeAccessId != activeId || environment.projectId != "project-1" || environment.userId != "actor" {
		t.Fatalf("probe scope = service %#v", environment)
	}
}

func TestProjectEnvironmentToolsReturnLocalAccessWithoutSSHFields(t *testing.T) {
	environment := &environmentToolService{environment: readyEnvironmentView("project-1")}
	server, err := NewServer(withReadyScope(Dependencies{Environment: environment}), SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "orbit_get_project_environment",
	})
	if err != nil || result.IsError {
		t.Fatalf("CallTool(get local environment) result=%#v err=%v", result, err)
	}
	output := structuredOutput(t, result)
	envMap, ok := output["environment"].(map[string]any)
	if !ok || envMap["workspace_root"] != "/srv/orbit" {
		t.Fatalf("environment output = %#v", output["environment"])
	}
	accesses := envMap["accesses"].([]any)
	localAccess := accesses[0].(map[string]any)
	if localAccess["target_type"] != model.EnvironmentTargetTypeLocal {
		t.Fatalf("local access = %#v", localAccess)
	}
	if _, found := localAccess["ssh"]; found {
		t.Fatalf("local access exposed SSH fields: %#v", localAccess)
	}
}

func TestCreateVersionComponentPassesPolicies(t *testing.T) {
	application := &versionComponentApplicationService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: application}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_create_version_component",
		Arguments: map[string]any{"version_id": "version-1", "component": map[string]any{"name": "api", "image": "nginx:1.27", "pull_policy": "missing", "restart_policy": "unless-stopped"}},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %#v", result.Content)
	}
	if application.input.PullPolicy != "missing" || application.input.RestartPolicy == nil || *application.input.RestartPolicy != "unless-stopped" {
		t.Fatalf("component input policies = pull %q, restart %#v; want submitted values", application.input.PullPolicy, application.input.RestartPolicy)
	}
}

func TestVersionComponentIdentityToolReplacesAndClearsIdentity(t *testing.T) {
	application := &versionComponentApplicationService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: application}), SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session := connectInMemory(t, server)
	for _, arguments := range []map[string]any{
		{"version_id": "version-1", "component_id": "component-1", "user": "1000:1000", "group_add": []string{"988"}},
		{"version_id": "version-1", "component_id": "component-1", "group_add": []string{}},
	} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_version_component_identity", Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("identity tool failed: %#v", result.Content)
		}
		if user, ok := arguments["user"].(string); ok {
			if application.identityInput.User == nil || *application.identityInput.User != user || len(application.identityInput.GroupAdd) != 1 || application.identityInput.GroupAdd[0] != "988" {
				t.Fatalf("identity request was lost: %+v", application.identityInput)
			}
		} else if application.identityInput.User != nil || len(application.identityInput.GroupAdd) != 0 {
			t.Fatalf("identity clear was lost: %+v", application.identityInput)
		}
	}
}

func TestServerInstructionsAndRuntimeConfigToolsDocumentStatefulServiceBoundary(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	instructions := session.InitializeResult().Instructions
	for _, term := range []string{"${KEY}", "orbit_update_service_env", "empty data volume", "in-place rotation", "volume reset"} {
		if !strings.Contains(instructions, term) {
			t.Errorf("instructions do not document %q: %s", term, instructions)
		}
	}

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	byName := make(map[string]*mcp.Tool, len(tools.Tools))
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	for name, term := range map[string]string{
		"orbit_update_version_component_env": "${KEY}",
		"orbit_update_service_env":           "empty data volume",
	} {
		if tool := byName[name]; tool == nil || !strings.Contains(tool.Description, term) {
			t.Errorf("tool %q does not document %q", name, term)
		}
	}
}

func TestApplicationErrorBecomesClassifiedMCPToolError(t *testing.T) {
	server, err := NewServer(withReadyScope(Dependencies{Application: errorApplicationService{}}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_application", Arguments: map[string]any{"application_id": "missing"}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatalf("CallTool() IsError = false, want true")
	}
	if len(result.Content) != 1 {
		t.Fatalf("error content count = %d, want 1", len(result.Content))
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("error content = %T, want *mcp.TextContent", result.Content[0])
	}
	if !strings.Contains(content.Text, "not_found: Application missing not found") {
		t.Fatalf("error text = %q, want classified not_found error", content.Text)
	}
}

func TestToolErrorSanitizesRawNonAppErrors(t *testing.T) {
	raw := toolError(errors.New("sql: secret db password rejected"))
	if raw == nil || raw.Error() != "internal_error: Internal server error." {
		t.Fatalf("toolError(raw) = %v, want sanitized internal_error", raw)
	}
	if strings.Contains(raw.Error(), "secret db password") {
		t.Fatalf("toolError leaked raw error: %v", raw)
	}

	server, err := NewServer(withReadyScope(Dependencies{Application: rawErrorApplicationService{}}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_application", Arguments: map[string]any{"application_id": "boom"}})
	if err != nil || !result.IsError || len(result.Content) != 1 {
		t.Fatalf("CallTool() result=%#v err=%v", result, err)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || content.Text != "internal_error: Internal server error." {
		t.Fatalf("error content = %#v, want sanitized internal_error", result.Content[0])
	}
}

func TestServiceCodeMCPContract(t *testing.T) {
	projectId := "project-1"
	application := &serviceApplicationToolService{application: model.Application{Id: "application-1", ProjectId: &projectId, Code: "ragflow"}}
	service := &serviceToolService{services: []model.Service{{Id: "service-1", ApplicationId: "application-1", Code: "ragflow-default", VersionId: "version-1", Status: "stopped"}}}
	server, err := NewServer(withReadyScope(Dependencies{Application: application, Service: service}), SessionOptions{})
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
	createTool := byName["orbit_create_service"]
	if createTool == nil {
		t.Fatal("create service tool not found")
		return
	}
	var createSchema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	encodedSchema, err := json.Marshal(createTool.InputSchema)
	if err != nil {
		t.Fatalf("marshal create schema: %v", err)
	}
	if err := json.Unmarshal(encodedSchema, &createSchema); err != nil {
		t.Fatalf("unmarshal create schema: %v", err)
	}
	if _, ok := createSchema.Properties["code"]; !ok || !containsString(createSchema.Required, "code") {
		t.Fatalf("create schema must require code: %s", encodedSchema)
	}
	if _, ok := createSchema.Properties["instance_key"]; ok {
		t.Fatalf("create schema must not contain instance_key: %s", encodedSchema)
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_create_service", Arguments: map[string]any{
		"application_id": "application-1", "version_id": "version-1", "code": "ragflow-default",
	}})
	if err != nil {
		t.Fatalf("CallTool(create service) error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool(create service) returned tool error: %#v", result.Content)
	}
	if service.createInput.Code != "ragflow-default" {
		t.Fatalf("create input code = %q", service.createInput.Code)
	}
	created := structuredOutput(t, result)
	createdService, ok := created["service"].(map[string]any)
	if !ok || createdService["code"] != "ragflow-default" {
		t.Fatalf("create output service = %#v", created["service"])
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_application_services", Arguments: map[string]any{"application_id": "application-1"}})
	if err != nil {
		t.Fatalf("CallTool(list services) error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool(list services) returned tool error: %#v", result.Content)
	}
	listed := structuredOutput(t, result)
	services, ok := listed["services"].([]any)
	if !ok || len(services) != 1 {
		t.Fatalf("list output services = %#v", listed["services"])
	}
	listedService, ok := services[0].(map[string]any)
	if !ok || listedService["code"] != "ragflow-default" {
		t.Fatalf("list output service = %#v", services[0])
	}
}

func TestServiceComponentOverlayToolMapsRuntimeAndHostPathFields(t *testing.T) {
	service := &serviceOverlayToolService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: &serviceApplicationToolService{application: model.Application{Id: "application-1", ProjectId: readyProjectId(), Code: "ragflow"}}, Service: service}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	hostPath := true
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_service_component_overlay", Arguments: map[string]any{
		"service_id":   "service-1",
		"component_id": "component-1",
		"overlay": map[string]any{
			"entrypoint":     "/custom-entrypoint",
			"command":        "--serve",
			"pull_policy":    "always",
			"restart_policy": "no",
			"mounts": []any{map[string]any{
				"target":              "/data",
				"source":              "D:/data",
				"source_is_host_path": hostPath,
				"state":               string(model.ServiceComponentOverlayOverride),
			}},
		},
	}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %#v", result.Content)
	}
	input := service.overlayInput
	if input.Entrypoint == nil || *input.Entrypoint != "/custom-entrypoint" || input.Command == nil || *input.Command != "--serve" {
		t.Fatalf("runtime command input = %#v", input)
	}
	if input.PullPolicy == nil || *input.PullPolicy != "always" || input.RestartPolicy == nil || *input.RestartPolicy != "no" {
		t.Fatalf("runtime policy input = %#v", input)
	}
	if len(input.Mounts) != 1 || input.Mounts[0].SourceIsHostPath == nil || !*input.Mounts[0].SourceIsHostPath {
		t.Fatalf("mount host path input = %#v", input.Mounts)
	}
	output := structuredOutput(t, result)
	component, ok := output["component"].(map[string]any)
	if !ok || component["entrypoint"] != "/custom-entrypoint" || component["command"] != "--serve" || component["pull_policy"] != "always" || component["restart_policy"] != "no" {
		t.Fatalf("component output = %#v", output["component"])
	}
}

func TestGetServiceComponentToolReturnsDeclarationAndOverlay(t *testing.T) {
	service := &serviceOverlayToolService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: &serviceApplicationToolService{application: model.Application{Id: "application-1", ProjectId: readyProjectId()}}, Service: service}), SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_get_service_component", Arguments: map[string]any{"service_id": "service-1", "component_id": "component-1"}})
	if err != nil || result.IsError {
		t.Fatalf("read component: result=%#v error=%v", result, err)
	}
	output := structuredOutput(t, result)
	component := output["service_component"].(map[string]any)
	mount := component["mounts"].([]any)[0].(map[string]any)
	declaration := output["version_component"].(map[string]any)
	versionMount := declaration["mounts"].([]any)[0].(map[string]any)
	if mount["content"] != "" || mount["ignore_if_exists"] != false || versionMount["content"] != "version" || versionMount["mode"] != "0644" {
		t.Fatalf("component output = %#v", output)
	}
}

func TestActorAuthenticatorRunsOnlyForToolCallsAndRevalidatesTheSession(t *testing.T) {
	project := &actorProjectService{}
	authentications := 0
	server, err := NewServer(Dependencies{
		ActorAuthenticator: func(context.Context) (string, error) {
			authentications++
			return "current-user", nil
		},
		Project: project,
	}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	if _, err := session.ListTools(context.Background(), nil); err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if authentications != 0 {
		t.Fatalf("authentications after ListTools() = %d, want 0", authentications)
	}
	for range 2 {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_projects"})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if result.IsError {
			t.Fatalf("CallTool() returned tool error: %#v", result.Content)
		}
	}
	if authentications != 2 {
		t.Fatalf("authentications after tool calls = %d, want 2", authentications)
	}
	if project.actorUserId != "current-user" || project.calls != 2 {
		t.Fatalf("project calls = actor %q, count %d; want current-user, 2", project.actorUserId, project.calls)
	}
}

func TestActorAuthenticationFailureStopsToolExecution(t *testing.T) {
	project := &actorProjectService{}
	server, err := NewServer(Dependencies{
		ActorAuthenticator: func(context.Context) (string, error) {
			return "", apperror.New(apperror.KindUnauthorized, "Invalid token")
		},
		Project: project,
	}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_projects"})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatal("CallTool() IsError = false, want true")
	}
	if project.calls != 0 {
		t.Fatalf("project calls = %d, want 0", project.calls)
	}
}

func TestActorAuthenticationErrorClassificationAndRedaction(t *testing.T) {
	dsnErr := errors.New("dial tcp 10.0.0.5:5432: postgres://orbit:s3cr3t-dsn-pass@db.internal:5432/orbit: connection refused")
	cases := []struct {
		name           string
		authErr        error
		wantText       string
		forbiddenParts []string
	}{
		{
			name:     "invalid token maps to unauthorized",
			authErr:  apperror.New(apperror.KindUnauthorized, "Invalid MCP access token"),
			wantText: "unauthorized: MCP authentication is required before tools can be used",
		},
		{
			name:     "expired token maps to unauthorized",
			authErr:  apperror.New(apperror.KindUnauthorized, "MCP access token has expired"),
			wantText: "unauthorized: MCP authentication is required before tools can be used",
		},
		{
			name:           "database connection failure maps to service_unavailable without leaking DSN",
			authErr:        apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", dsnErr),
			wantText:       "service_unavailable: Database is unavailable while authenticating MCP access token",
			forbiddenParts: []string{"s3cr3t-dsn-pass", "db.internal", "10.0.0.5", "connection refused"},
		},
		{
			name:     "database timeout maps to service_unavailable",
			authErr:  apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", context.DeadlineExceeded),
			wantText: "service_unavailable: Database is unavailable while authenticating MCP access token",
		},
		{
			name:           "unknown non-unavailable error maps to internal_error",
			authErr:        apperror.New(apperror.KindInternal, "sensitive internal trace"),
			wantText:       "internal_error: MCP authentication is unavailable",
			forbiddenParts: []string{"sensitive internal trace"},
		},
		{
			name:           "unclassified error maps to internal_error",
			authErr:        errors.New("unexpected credential store panic"),
			wantText:       "internal_error: MCP authentication is unavailable",
			forbiddenParts: []string{"unexpected credential store panic"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := &actorProjectService{}
			server, err := NewServer(Dependencies{
				ActorAuthenticator: func(context.Context) (string, error) {
					return "", tc.authErr
				},
				Project: project,
			}, SessionOptions{})
			if err != nil {
				t.Fatalf("NewServer() error = %v", err)
			}
			result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_projects"})
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			if !result.IsError || len(result.Content) != 1 {
				t.Fatalf("CallTool() result = %#v, want 1 error content item", result)
			}
			textContent, ok := result.Content[0].(*mcp.TextContent)
			if !ok || textContent.Text != tc.wantText {
				t.Fatalf("CallTool() error text = %#v, want %q", result.Content[0], tc.wantText)
			}
			for _, forbidden := range tc.forbiddenParts {
				if strings.Contains(textContent.Text, forbidden) {
					t.Fatalf("error text %q leaked forbidden substring %q", textContent.Text, forbidden)
				}
			}
			if project.calls != 0 {
				t.Fatalf("project calls = %d, want 0", project.calls)
			}
		})
	}
}

func TestActorAuthenticatorRejectsActorChangesWithinOneSession(t *testing.T) {
	project := &actorProjectService{}
	actorUserIds := []string{"current-user", "other-user"}
	server, err := NewServer(Dependencies{
		ActorAuthenticator: func(context.Context) (string, error) {
			actorUserId := actorUserIds[0]
			actorUserIds = actorUserIds[1:]
			return actorUserId, nil
		},
		Project: project,
	}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	for index := range 2 {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_list_projects"})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if index == 0 && result.IsError {
			t.Fatalf("first CallTool() returned tool error: %#v", result.Content)
		}
		if index == 1 && !result.IsError {
			t.Fatal("second CallTool() IsError = false, want true")
		}
	}
	if project.calls != 1 || project.actorUserId != "current-user" {
		t.Fatalf("project calls = actor %q, count %d; want current-user, 1", project.actorUserId, project.calls)
	}
}

type environmentToolService struct {
	EnvironmentService
	environment   environmentdto.View
	userId        string
	projectId     string
	accessId      string
	probeAccessId string
	updateEnv     environmentdto.UpdateEnvironmentInput
	createAccess  environmentdto.CreateAccessInput
	updateAccess  environmentdto.UpdateAccessInput
	probeCalls    int
}

func (s *environmentToolService) EnvironmentForUser(_ context.Context, userId, projectId string) (environmentdto.View, error) {
	s.userId, s.projectId = userId, projectId
	return s.environment, nil
}

func (s *environmentToolService) UpdateEnvironmentForUser(_ context.Context, userId, projectId string, input environmentdto.UpdateEnvironmentInput) (environmentdto.View, error) {
	s.userId, s.projectId, s.updateEnv = userId, projectId, input
	return s.environment, nil
}

func (s *environmentToolService) CreateAccessForUser(_ context.Context, userId, projectId string, input environmentdto.CreateAccessInput) (environmentdto.View, error) {
	s.userId, s.projectId, s.createAccess = userId, projectId, input
	return s.environment, nil
}

func (s *environmentToolService) UpdateAccessForUser(_ context.Context, userId, projectId, accessId string, input environmentdto.UpdateAccessInput) (environmentdto.View, error) {
	s.userId, s.projectId, s.accessId, s.updateAccess = userId, projectId, accessId, input
	return s.environment, nil
}

func (s *environmentToolService) DeleteAccessForUser(_ context.Context, userId, projectId, accessId string) (environmentdto.View, error) {
	s.userId, s.projectId, s.accessId = userId, projectId, accessId
	return s.environment, nil
}

func (s *environmentToolService) ActivateAccessForUser(_ context.Context, userId, projectId, accessId string) (environmentdto.View, error) {
	s.userId, s.projectId, s.accessId = userId, projectId, accessId
	return s.environment, nil
}

func (s *environmentToolService) ProbeForUser(_ context.Context, userId, projectId, accessId string) (environmentdto.View, error) {
	s.userId, s.projectId, s.probeAccessId, s.probeCalls = userId, projectId, accessId, s.probeCalls+1
	return s.environment, nil
}

type actorProjectService struct {
	ProjectService
	actorUserId string
	calls       int
}

func (s *actorProjectService) ListByMember(_ context.Context, actorUserId string) ([]model.Project, error) {
	s.actorUserId = actorUserId
	s.calls++
	return []model.Project{}, nil
}

func TestFlatMountToolMapsCollectionToApplicationInput(t *testing.T) {
	application := &mountApplicationService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: application}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_version_component_mounts", Arguments: map[string]any{
		"version_id": "version-1", "component_id": "component-1",
		"mounts": []any{map[string]any{"source_type": "directory", "source": "./data", "target": "/var/lib/app"}},
	}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %#v", result.Content)
	}
	if len(application.mounts) != 1 || application.mounts[0].Target != "/var/lib/app" {
		t.Fatalf("mapped mounts = %#v", application.mounts)
	}
	if application.versionId != "version-1" || application.componentId != "component-1" {
		t.Fatalf("mapped Ids = %q, %q", application.versionId, application.componentId)
	}
}

func TestMountToolDocumentsAndMapsControlledFile(t *testing.T) {
	application := &mountApplicationService{}
	server, err := NewServer(withReadyScope(Dependencies{Application: application}), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	session := connectInMemory(t, server)
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	var mountTool *mcp.Tool
	for _, tool := range tools.Tools {
		if tool.Name == "orbit_update_version_component_mounts" {
			mountTool = tool
			break
		}
	}
	if mountTool == nil {
		t.Fatal("mount tool not found")
	}
	for _, term := range []string{"controlled_file", "source_is_host_path", "./", "absolute path", "bare relative", "named_volume", "262144", "four-digit Unix octal", "empty string"} {
		if !strings.Contains(mountTool.Description, term) {
			t.Errorf("mount description does not document %q: %s", term, mountTool.Description)
		}
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_version_component_mounts", Arguments: map[string]any{
		"version_id": "version-1", "component_id": "component-1",
		"mounts": []any{map[string]any{"source_type": "controlled_file", "source": "./config/app.env", "target": "/app/.env", "content": "", "mode": "0644", "source_is_host_path": false, "ignore_if_exists": true}},
	}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %#v", result.Content)
	}
	if len(application.mounts) != 1 {
		t.Fatalf("mounts = %#v", application.mounts)
	}
	mount := application.mounts[0]
	if mount.SourceType != "controlled_file" || mount.Source != "./config/app.env" || mount.Content != "" || mount.Mode != "0644" || mount.SourceIsHostPath || !mount.IgnoreIfExists {
		t.Fatalf("controlled file mount = %#v", mount)
	}
	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "orbit_update_version_component_mounts", Arguments: map[string]any{
		"version_id": "version-1", "component_id": "component-1",
		"mounts": []any{map[string]any{"source_type": "controlled_file", "source": "/etc/orbit/app.env", "target": "/app/.env", "content": "", "mode": "0644", "source_is_host_path": false, "ignore_if_exists": true}},
	}})
	if err != nil {
		t.Fatalf("CallTool() error for absolute controlled file: %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error for absolute controlled file: %#v", result.Content)
	}
	if application.mounts[0].Source != "/etc/orbit/app.env" || application.mounts[0].SourceIsHostPath {
		t.Fatalf("absolute controlled file mount = %#v", application.mounts[0])
	}
}

func TestDeployToolDocumentsConfirmedDirectoryAndOptionalVersion(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	tools, err := connectInMemory(t, server).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "orbit_deploy" {
			if !strings.Contains(tool.Description, "confirmed full deployment directory") || !strings.Contains(tool.Description, "Optionally select a Version") {
				t.Fatalf("deploy description = %q", tool.Description)
			}
			return
		}
	}
	t.Fatal("deploy tool not found")
}

func connectInMemory(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "delivery-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func assertFlatArrayProperty(t *testing.T, tool *mcp.Tool, property string) {
	t.Helper()
	if tool == nil {
		return
	}
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshal input schema: %v", err)
	}
	var schema struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("unmarshal input schema: %v", err)
	}
	field, ok := schema.Properties[property]
	if !ok {
		t.Fatalf("schema property %q missing: %s", property, raw)
	}
	if !schemaTypeIncludes(field["type"], "array") {
		t.Fatalf("schema property %q type = %#v, want array: %s", property, field["type"], raw)
	}
	if properties, _ := field["properties"].(map[string]any); properties != nil {
		if _, nested := properties[property]; nested {
			t.Fatalf("schema property %q retains a nested %q wrapper: %s", property, property, raw)
		}
	}
	if strings.Contains(string(raw), `"`+property+`":{"properties":{"`+property+`"`) {
		t.Fatalf("schema property %q retains a nested %q wrapper: %s", property, property, raw)
	}
}

func assertFlatObjectProperty(t *testing.T, tool *mcp.Tool, property string) {
	t.Helper()
	if tool == nil {
		return
	}
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshal input schema: %v", err)
	}
	var schema struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("unmarshal input schema: %v", err)
	}
	field, ok := schema.Properties[property]
	if !ok {
		t.Fatalf("schema property %q missing: %s", property, raw)
	}
	if !schemaTypeIncludes(field["type"], "object") {
		t.Fatalf("schema property %q type = %#v, want object: %s", property, field["type"], raw)
	}
	if properties, _ := field["properties"].(map[string]any); properties != nil {
		if _, nested := properties[property]; nested {
			t.Fatalf("schema property %q retains a nested %q wrapper: %s", property, property, raw)
		}
	}
}

func schemaTypeIncludes(value any, expected string) bool {
	switch value := value.(type) {
	case string:
		return value == expected
	case []any:
		for _, item := range value {
			if item == expected {
				return true
			}
		}
	}
	return false
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func structuredOutput(t *testing.T, result *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured output: %v", err)
	}
	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatalf("unmarshal structured output: %v", err)
	}
	return output
}

type mountApplicationService struct {
	ApplicationService
	versionId   string
	componentId string
	mounts      []model.VersionComponentMount
}

type versionComponentApplicationService struct {
	ApplicationService
	input         applicationdto.VersionComponentInput
	identityInput applicationdto.VersionComponentIdentityUpdateInput
}

func (s *versionComponentApplicationService) UpdateVersionComponentIdentity(_ context.Context, _, _ string, versionId, componentId string, input applicationdto.VersionComponentIdentityUpdateInput) (model.VersionComponent, error) {
	s.identityInput = input
	return model.VersionComponent{Id: componentId, VersionId: versionId, User: input.User, GroupAdd: input.GroupAdd}, nil
}

func (s *versionComponentApplicationService) CreateVersionComponent(_ context.Context, _, _, _ string, input applicationdto.VersionComponentInput) (model.VersionComponent, error) {
	s.input = input
	return model.VersionComponent{Id: "component-1", PullPolicy: input.PullPolicy, RestartPolicy: input.RestartPolicy}, nil
}

type serviceToolService struct {
	ServiceService
	createInput servicedto.ServiceCreateInput
	services    []model.Service
}

type serviceApplicationToolService struct {
	ApplicationService
	application model.Application
}

func (s *serviceApplicationToolService) ApplicationForUser(context.Context, string, string, string) (model.Application, error) {
	return s.application, nil
}

type serviceOverlayToolService struct {
	ServiceService
	overlayInput servicedto.ServiceComponentOverlayInput
}

func (s *serviceToolService) CreateService(_ context.Context, _, _ string, input servicedto.ServiceCreateInput) (servicedto.ServiceView, error) {
	s.createInput = input
	return servicedto.ServiceView{Service: model.Service{Id: "service-1", ApplicationId: input.ApplicationId, VersionId: input.VersionId, Code: input.Code, Status: "stopped"}}, nil
}

func (s *serviceToolService) ListServicesByApplication(context.Context, string, string, string) ([]model.Service, error) {
	return s.services, nil
}

func (s *serviceOverlayToolService) GetService(_ context.Context, _, _ string, serviceId string) (servicedto.ServiceView, error) {
	return servicedto.ServiceView{Service: model.Service{Id: serviceId, ApplicationId: "application-1"}}, nil
}

func (s *serviceOverlayToolService) GetServiceComponent(_ context.Context, _, _, serviceId, componentId string) (servicedto.ServiceComponentDetail, error) {
	empty := ""
	disabled := false
	return servicedto.ServiceComponentDetail{
		ServiceComponent: model.ServiceComponent{Id: componentId, ServiceId: serviceId, Mounts: []model.ServiceComponentMount{{Target: "/config", State: model.ServiceComponentOverlayOverride, Content: &empty, IgnoreIfExists: &disabled}}},
		VersionComponent: model.VersionComponent{Mounts: []model.VersionComponentMount{{Target: "/config", SourceType: "controlled_file", Content: "version", Mode: "0644"}}},
	}, nil
}

func (s *serviceOverlayToolService) UpdateServiceComponentOverlay(_ context.Context, _, _, _, _ string, input servicedto.ServiceComponentOverlayInput) (model.ServiceComponent, error) {
	s.overlayInput = input
	return model.ServiceComponent{
		Id:            "component-1",
		Entrypoint:    []string{"/custom-entrypoint"},
		Command:       []string{"--serve"},
		PullPolicy:    input.PullPolicy,
		RestartPolicy: input.RestartPolicy,
	}, nil
}

type errorApplicationService struct{ ApplicationService }

func (errorApplicationService) ApplicationForUser(context.Context, string, string, string) (model.Application, error) {
	return model.Application{}, apperror.New(apperror.KindNotFound, "Application missing not found")
}

type rawErrorApplicationService struct{ ApplicationService }

func (rawErrorApplicationService) ApplicationForUser(context.Context, string, string, string) (model.Application, error) {
	return model.Application{}, errors.New("dial tcp 10.0.0.8:3306: secret failure")
}

type configurableErrorApplicationService struct {
	ApplicationService
	err error
}

func (s configurableErrorApplicationService) ApplicationForUser(context.Context, string, string, string) (model.Application, error) {
	return model.Application{}, s.err
}

func TestToolErrorLoggingLevelsCauseAndRedaction(t *testing.T) {
	cases := []struct {
		name            string
		err             error
		wantLevel       string
		wantCode        string
		wantClientText  string
		wantLogContains string
		clientForbids   []string
	}{
		{
			name:            "business error logs WARN with code and cause",
			err:             apperror.New(apperror.KindNotFound, "Application missing not found"),
			wantLevel:       "WARN",
			wantCode:        "not_found",
			wantClientText:  "not_found: Application missing not found",
			wantLogContains: "Application missing not found",
		},
		{
			name:            "unavailable error logs ERROR with underlying cause and keeps client redacted",
			err:             apperror.Wrap(apperror.KindUnavailable, "Runtime HTTP probe failed", errors.New("exit status 126\nexec: curl: executable file not found")),
			wantLevel:       "ERROR",
			wantCode:        "service_unavailable",
			wantClientText:  "service_unavailable: Runtime HTTP probe failed",
			wantLogContains: "executable file not found",
			clientForbids:   []string{"exit status 126", "executable file not found"},
		},
		{
			name:            "internal error logs ERROR with cause and redacts client response",
			err:             apperror.Wrap(apperror.KindInternal, "Failed to query database", errors.New("driver: bad connection")),
			wantLevel:       "ERROR",
			wantCode:        "internal_error",
			wantClientText:  "internal_error: Internal server error.",
			wantLogContains: "driver: bad connection",
			clientForbids:   []string{"Failed to query database", "driver: bad connection"},
		},
		{
			name:            "unclassified error logs ERROR with cause and redacts client response",
			err:             errors.New("dial tcp 10.0.0.8:5432: connection refused"),
			wantLevel:       "ERROR",
			wantCode:        "internal_error",
			wantClientText:  "internal_error: Internal server error.",
			wantLogContains: "connection refused",
			clientForbids:   []string{"10.0.0.8", "connection refused"},
		},
	}

	const secretArgValue = "sensitive-application-arg-do-not-log"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf bytes.Buffer
			deps := withReadyScope(Dependencies{
				Logger:      slog.New(slog.NewJSONHandler(&logBuf, nil)),
				Application: configurableErrorApplicationService{err: tc.err},
			})
			server, err := NewServer(deps, SessionOptions{})
			if err != nil {
				t.Fatalf("NewServer() error = %v", err)
			}

			result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "orbit_get_application",
				Arguments: map[string]any{"application_id": secretArgValue},
			})
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			if !result.IsError || len(result.Content) != 1 {
				t.Fatalf("CallTool() result = %#v, want 1 error content item", result)
			}
			text, ok := result.Content[0].(*mcp.TextContent)
			if !ok || text.Text != tc.wantClientText {
				t.Fatalf("client error text = %#v, want %q", result.Content[0], tc.wantClientText)
			}
			for _, forbidden := range tc.clientForbids {
				if strings.Contains(text.Text, forbidden) {
					t.Fatalf("client error text %q leaked %q", text.Text, forbidden)
				}
			}

			rawLog := strings.TrimSpace(logBuf.String())
			if strings.Contains(rawLog, secretArgValue) {
				t.Fatalf("tool error log leaked tool arguments: %s", rawLog)
			}
			var entry map[string]any
			if err := json.Unmarshal([]byte(rawLog), &entry); err != nil {
				t.Fatalf("unmarshal log %q: %v", rawLog, err)
			}
			if entry["level"] != tc.wantLevel || entry["msg"] != "MCP tool call failed" || entry["tool"] != "orbit_get_application" || entry["code"] != tc.wantCode {
				t.Fatalf("unexpected log entry: %#v", entry)
			}
			if errText, _ := entry["error"].(string); !strings.Contains(errText, tc.wantLogContains) {
				t.Fatalf("logged error = %q, want substring %q", errText, tc.wantLogContains)
			}
		})
	}
}

func TestAuthorizeToolCallsLoggingLevelsAndCodeParity(t *testing.T) {
	cases := []struct {
		name            string
		authErr         error
		wantLevel       string
		wantCode        string
		wantClientText  string
		wantLogContains string
	}{
		{
			name:            "unauthorized logs WARN with unauthorized code",
			authErr:         apperror.New(apperror.KindUnauthorized, "Invalid MCP access token"),
			wantLevel:       "WARN",
			wantCode:        "unauthorized",
			wantClientText:  "unauthorized: MCP authentication is required before tools can be used",
			wantLogContains: "Invalid MCP access token",
		},
		{
			name:            "unavailable logs ERROR with service_unavailable code and cause",
			authErr:         apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", errors.New("begin transaction: EOF")),
			wantLevel:       "ERROR",
			wantCode:        "service_unavailable",
			wantClientText:  "service_unavailable: Database is unavailable while authenticating MCP access token",
			wantLogContains: "begin transaction: EOF",
		},
		{
			name:            "unexpected error logs ERROR with internal_error code and cause",
			authErr:         errors.New("credential store unavailable"),
			wantLevel:       "ERROR",
			wantCode:        "internal_error",
			wantClientText:  "internal_error: MCP authentication is unavailable",
			wantLogContains: "credential store unavailable",
		},
	}

	const secretArgValue = "sensitive-auth-call-arg"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf bytes.Buffer
			server, err := NewServer(Dependencies{
				Logger: slog.New(slog.NewJSONHandler(&logBuf, nil)),
				ActorAuthenticator: func(context.Context) (string, error) {
					return "", tc.authErr
				},
				Project: &actorProjectService{},
			}, SessionOptions{})
			if err != nil {
				t.Fatalf("NewServer() error = %v", err)
			}

			result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "orbit_get_application",
				Arguments: map[string]any{"application_id": secretArgValue},
			})
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			if !result.IsError || len(result.Content) != 1 {
				t.Fatalf("CallTool() result = %#v, want 1 error content item", result)
			}
			text, ok := result.Content[0].(*mcp.TextContent)
			if !ok || text.Text != tc.wantClientText {
				t.Fatalf("client error text = %#v, want %q", result.Content[0], tc.wantClientText)
			}
			if !strings.HasPrefix(text.Text, tc.wantCode+": ") {
				t.Fatalf("client error %q does not match logged code %q", text.Text, tc.wantCode)
			}

			rawLog := strings.TrimSpace(logBuf.String())
			if strings.Contains(rawLog, secretArgValue) {
				t.Fatalf("auth error log leaked tool arguments: %s", rawLog)
			}
			var entry map[string]any
			if err := json.Unmarshal([]byte(rawLog), &entry); err != nil {
				t.Fatalf("unmarshal log %q: %v", rawLog, err)
			}
			if entry["level"] != tc.wantLevel || entry["msg"] != "MCP tool authentication failed" || entry["tool"] != "orbit_get_application" || entry["code"] != tc.wantCode {
				t.Fatalf("unexpected auth log entry: %#v", entry)
			}
			if errText, _ := entry["error"].(string); !strings.Contains(errText, tc.wantLogContains) {
				t.Fatalf("logged auth error = %q, want substring %q", errText, tc.wantLogContains)
			}
		})
	}
}

func (s *mountApplicationService) UpdateVersionComponentMounts(_ context.Context, _, _ string, versionId, componentId string, input applicationdto.VersionComponentMountsUpdateInput) (model.VersionComponent, error) {
	s.versionId, s.componentId, s.mounts = versionId, componentId, input.Mounts
	return model.VersionComponent{Id: componentId, VersionId: versionId, Mounts: input.Mounts}, nil
}
