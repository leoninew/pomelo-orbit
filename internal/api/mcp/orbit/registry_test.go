package orbit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSessionRegistersOnlySelectedTools(t *testing.T) {
	catalog := map[Toolset]struct{ read, write []string }{
		ToolsetCore: {
			read: []string{"orbit_list_projects", "orbit_select_project", "orbit_get_current_project", "orbit_get_project_environment"},
			write: []string{
				"orbit_update_project_environment",
				"orbit_create_environment_access",
				"orbit_update_environment_access",
				"orbit_delete_environment_access",
				"orbit_activate_environment_access",
				"orbit_probe_project_environment",
			},
		},
		ToolsetCIConfig: {
			read: []string{
				"orbit_list_repositories", "orbit_get_repository", "orbit_list_credentials", "orbit_get_credential", "orbit_list_artifact_registries", "orbit_get_artifact_registry",
				"orbit_list_pipeline_stages", "orbit_get_pipeline_stage", "orbit_list_pipelines", "orbit_get_pipeline", "orbit_get_pipeline_snapshot",
				"orbit_preview_pipeline_template_update", "orbit_preview_pipeline_stage_template_update",
			},
			write: []string{
				"orbit_create_repository", "orbit_update_repository", "orbit_delete_repository", "orbit_create_artifact_registry", "orbit_update_artifact_registry", "orbit_delete_artifact_registry",
				"orbit_create_pipeline_stage", "orbit_update_pipeline_stage", "orbit_delete_pipeline_stage", "orbit_create_pipeline", "orbit_update_pipeline", "orbit_delete_pipeline",
				"orbit_instantiate_pipeline", "orbit_import_pipeline_stage", "orbit_update_pipeline_stage_node", "orbit_delete_pipeline_stage_node", "orbit_apply_pipeline_template_update", "orbit_apply_pipeline_stage_template_update",
			},
		},
		ToolsetCIRun: {
			read:  []string{"orbit_list_pipeline_runs", "orbit_get_pipeline_run", "orbit_list_pipeline_run_artifacts", "orbit_list_artifacts", "orbit_get_artifact", "orbit_wait_pipeline_run", "orbit_pipeline_stage_log"},
			write: []string{"orbit_delete_pipeline_run", "orbit_trigger_pipeline", "orbit_retry_pipeline_run", "orbit_cancel_pipeline_run"},
		},
		ToolsetCDConfig: {
			read: []string{
				"orbit_list_applications", "orbit_get_application", "orbit_list_versions", "orbit_get_version", "orbit_preview_version",
				"orbit_list_application_services", "orbit_list_services", "orbit_get_service", "orbit_preview_service", "orbit_preview_service_status_check", "orbit_get_service_component",
			},
			write: []string{
				"orbit_create_application", "orbit_update_application", "orbit_delete_application", "orbit_create_version", "orbit_update_version", "orbit_fork_version", "orbit_unpublish_version", "orbit_publish_version", "orbit_delete_version",
				"orbit_create_version_component", "orbit_delete_version_component", "orbit_update_version_component_basic", "orbit_update_version_component_identity", "orbit_update_version_component_runtime", "orbit_update_version_component_endpoints", "orbit_update_version_component_env", "orbit_update_version_component_mounts", "orbit_update_version_component_dependencies", "orbit_update_version_component_devices", "orbit_update_version_component_advanced",
				"orbit_create_service", "orbit_update_service_basic", "orbit_update_service_component_overlay", "orbit_update_service_env", "orbit_copy_service", "orbit_delete_service", "orbit_confirm_service_status_check",
			},
		},
		ToolsetCDDeploy: {
			read: []string{
				"orbit_list_deployments", "orbit_deployment_status", "orbit_deployment_logs", "orbit_wait_deployment", "orbit_verify_deployment",
				"orbit_runtime_doctor", "orbit_runtime_compose_config", "orbit_runtime_compose_ps", "orbit_runtime_compose_logs", "orbit_runtime_container_inspect", "orbit_runtime_network_inspect", "orbit_runtime_http_probe",
			},
			write: []string{"orbit_deploy", "orbit_stop", "orbit_restart", "orbit_cancel_deployment"},
		},
		ToolsetCDIngress: {
			read: []string{
				"orbit_list_gateways", "orbit_get_gateway", "orbit_list_routes", "orbit_get_route", "orbit_preview_route_sync", "orbit_check_route_status", "orbit_list_traefik_routes", "orbit_get_traefik_route_config",
				"orbit_get_dns_config", "orbit_list_dns_domains", "orbit_list_dns_zones", "orbit_list_dns_records",
			},
			write: []string{
				"orbit_provision_gateway", "orbit_update_gateway", "orbit_create_route", "orbit_update_route", "orbit_enable_route", "orbit_disable_route", "orbit_delete_route", "orbit_confirm_route_sync",
				"orbit_set_dns_domain_enabled", "orbit_create_dns_record", "orbit_delete_dns_record", "orbit_update_dns_record",
			},
		},
	}
	for _, tc := range []struct {
		name    string
		options SessionOptions
	}{
		{"default", SessionOptions{}},
		{"explicit empty", SessionOptions{Toolsets: []Toolset{}}},
		{"read only", SessionOptions{ReadOnly: true}},
		{"core", SessionOptions{Toolsets: []Toolset{ToolsetCore}}},
		{"CI config", SessionOptions{Toolsets: []Toolset{ToolsetCIConfig}}},
		{"read only CI config", SessionOptions{Toolsets: []Toolset{ToolsetCIConfig}, ReadOnly: true}},
		{"CI run", SessionOptions{Toolsets: []Toolset{ToolsetCIRun}}},
		{"read only CI run", SessionOptions{Toolsets: []Toolset{ToolsetCIRun}, ReadOnly: true}},
		{"CD config", SessionOptions{Toolsets: []Toolset{ToolsetCDConfig}}},
		{"CD deploy", SessionOptions{Toolsets: []Toolset{ToolsetCDDeploy}}},
		{"CD ingress", SessionOptions{Toolsets: []Toolset{ToolsetCDIngress}}},
		{"read only mixed", SessionOptions{Toolsets: []Toolset{ToolsetCore, ToolsetCDIngress}, ReadOnly: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, err := NewServer(Dependencies{ActorUserId: "actor"}, tc.options)
			if err != nil {
				t.Fatal(err)
			}
			session := connectInMemory(t, server)
			result, err := session.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			listed := map[string]bool{}
			for _, tool := range result.Tools {
				listed[tool.Name] = true
			}
			for set, tools := range catalog {
				enabled := tc.options.Toolsets == nil || slices.Contains(tc.options.Toolsets, set)
				for _, name := range slices.Concat(tools.read, tools.write) {
					want := enabled && (!tc.options.ReadOnly || slices.Contains(tools.read, name))
					if listed[name] != want {
						t.Fatalf("%s listed = %t, want %t", name, listed[name], want)
					}
					delete(listed, name)
					if !want {
						_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
						if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("unknown tool %q", name)) {
							t.Fatalf("calling filtered %s: %v", name, err)
						}
					}
				}
			}
			if len(listed) > 0 {
				t.Errorf("unexpected tools: %v", slices.Sorted(maps.Keys(listed)))
			}
		})
	}
}

func TestNewServerRejectsUnknownToolset(t *testing.T) {
	server, err := NewServer(Dependencies{ActorUserId: "actor"}, SessionOptions{Toolsets: []Toolset{ToolsetCore, "cd_typo"}})
	if server != nil || err == nil || !strings.Contains(err.Error(), "cd_typo") {
		t.Fatalf("unknown toolset: server=%v, err=%v", server, err)
	}
}
