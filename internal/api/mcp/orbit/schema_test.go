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
		Required   []string         `json:"required"`
		Properties map[string]*node `json:"properties"`
		Items      *node            `json:"items"`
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
			if schema == nil {
				break
			}
			schema = schema.Properties[field]
			if schema != nil && schema.Items != nil {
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
