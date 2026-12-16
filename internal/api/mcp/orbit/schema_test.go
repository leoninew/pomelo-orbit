package orbit

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestPublishedInputSchemasDeclareRequiredFields(t *testing.T) {
	type node struct {
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
		Items      *node                      `json:"items"`
	}
	session := connectInMemory(t, newScopedServer(t, Dependencies{}))
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]*node{}
	for _, tool := range tools.Tools {
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"description":"required"`)) {
			t.Errorf("%s describes a field as required instead of declaring it", tool.Name)
		}
		var schema node
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		schemas[tool.Name] = &schema
	}
	for path, want := range map[string]string{
		"orbit_update_project_environment":                         "platform workspace_root",
		"orbit_create_environment_access":                          "name target_type",
		"orbit_update_environment_access":                          "access_id name",
		"orbit_delete_environment_access":                          "access_id",
		"orbit_activate_environment_access":                        "access_id",
		"orbit_probe_project_environment":                          "",
		"orbit_list_pipeline_runs":                                 "",
		"orbit_get_pipeline_run":                                   "run_id",
		"orbit_list_pipeline_run_artifacts":                        "run_id",
		"orbit_list_artifacts":                                     "",
		"orbit_get_artifact":                                       "artifact_id",
		"orbit_delete_pipeline_run":                                "run_id",
		"orbit_trigger_pipeline":                                   "pipeline_id",
		"orbit_retry_pipeline_run":                                 "run_id",
		"orbit_cancel_pipeline_run":                                "run_id",
		"orbit_wait_pipeline_run":                                  "run_id",
		"orbit_pipeline_stage_log":                                 "run_id stage_run_id",
		"orbit_list_repositories":                                  "",
		"orbit_get_repository":                                     "repository_id",
		"orbit_create_repository":                                  "name code repository_url",
		"orbit_update_repository":                                  "repository_id",
		"orbit_delete_repository":                                  "repository_id",
		"orbit_create_repository.variable_overrides":               "name",
		"orbit_update_repository.variable_overrides":               "name",
		"orbit_list_credentials":                                   "",
		"orbit_get_credential":                                     "credential_id",
		"orbit_list_artifact_registries":                           "",
		"orbit_get_artifact_registry":                              "registry_id",
		"orbit_create_artifact_registry":                           "name host credential_id",
		"orbit_update_artifact_registry":                           "registry_id",
		"orbit_delete_artifact_registry":                           "registry_id",
		"orbit_list_pipeline_stages":                               "",
		"orbit_get_pipeline_stage":                                 "stage_id",
		"orbit_create_pipeline_stage":                              "name image",
		"orbit_update_pipeline_stage":                              "stage_id",
		"orbit_delete_pipeline_stage":                              "stage_id",
		"orbit_create_pipeline_stage.artifacts":                    "name collector",
		"orbit_update_pipeline_stage.artifacts":                    "name collector",
		"orbit_list_pipelines":                                     "",
		"orbit_get_pipeline":                                       "pipeline_id",
		"orbit_create_pipeline":                                    "kind name",
		"orbit_update_pipeline":                                    "pipeline_id",
		"orbit_delete_pipeline":                                    "pipeline_id",
		"orbit_create_pipeline.variable_declarations":              "name",
		"orbit_update_pipeline.variable_declarations":              "name",
		"orbit_instantiate_pipeline":                               "pipeline_id name repository_id",
		"orbit_instantiate_pipeline.artifact_bindings":             "stage_id artifact_name component_name",
		"orbit_import_pipeline_stage":                              "pipeline_id source_template_stage_id",
		"orbit_update_pipeline_stage_node":                         "pipeline_id stage_id",
		"orbit_delete_pipeline_stage_node":                         "pipeline_id stage_id",
		"orbit_update_pipeline_stage_node.archive_bindings":        "artifact_name registry_id image_name",
		"orbit_preview_pipeline_stage_template_update":             "pipeline_id stage_id",
		"orbit_apply_pipeline_stage_template_update":               "pipeline_id stage_id expected_source_template_stage_version target_template_stage_version",
		"orbit_preview_pipeline_template_update":                   "pipeline_id",
		"orbit_apply_pipeline_template_update":                     "pipeline_id expected_pipeline_version expected_source_template_version target_source_template_version",
		"orbit_get_pipeline_snapshot":                              "snapshot_id",
		"orbit_copy_service":                                       "service_id target_project_id copy_all_versions deployment_directory environment_target_revision",
		"orbit_update_application":                                 "application_id",
		"orbit_create_version_component":                           "version_id component",
		"orbit_create_version_component.component":                 "name image pull_policy restart_policy",
		"orbit_create_version_component.component.env":             "key",
		"orbit_create_version_component.component.endpoints":       "protocol container_port mode",
		"orbit_create_version_component.component.mounts":          "source_type source target",
		"orbit_create_version_component.component.dependencies":    "name condition",
		"orbit_create_version_component.component.tmpfs":           "target size_bytes mode",
		"orbit_create_version_component.component.ulimits":         "name soft hard",
		"orbit_create_version_component.component.devices":         "driver count capabilities",
		"orbit_update_service_env.env":                             "key",
		"orbit_update_service_component_overlay.overlay.env":       "key state",
		"orbit_update_service_component_overlay.overlay.endpoints": "protocol container_port state",
		"orbit_update_service_component_overlay.overlay.mounts":    "target state",
		"orbit_update_service_component_overlay.overlay.resources": "state",
		"orbit_update_service_component_overlay.overlay.group_add": "values",
	} {
		parts := strings.Split(path, ".")
		schema := schemas[parts[0]]
		for _, field := range parts[1:] {
			if schema == nil || schema.Properties[field] == nil {
				schema = nil
				break
			}
			var property node
			if err := json.Unmarshal(schema.Properties[field], &property); err != nil {
				t.Fatalf("%s at %s: %v", path, field, err)
			}
			schema = &property
			if schema.Items != nil {
				schema = schema.Items
			}
		}
		if schema == nil {
			t.Errorf("missing schema at %s", path)
			continue
		}
		expected := strings.Fields(want)
		slices.Sort(expected)
		slices.Sort(schema.Required)
		if !slices.Equal(schema.Required, expected) {
			t.Errorf("%s required = %v, want %v", path, schema.Required, expected)
		}
	}
}
