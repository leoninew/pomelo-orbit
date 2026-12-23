package orbit

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type dnsToolService struct {
	userId, projectId, zoneId, recordId string
	enabled                             bool
	recordTypes                         []string
	input                               dnsdto.UpdateRecordInput
	err                                 error
}

func (s *dnsToolService) GetConfig(_ context.Context, userId, projectId string) (dnsdto.ConfigStatus, error) {
	s.userId, s.projectId = userId, projectId
	if s.err != nil {
		return dnsdto.ConfigStatus{}, s.err
	}
	return dnsdto.ConfigStatus{
		Provider:         "cloudflare",
		Configured:       true,
		GatewayUsesDNS01: true,
		UpdatedAt:        time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC),
		ApiToken:         "cf-secret-must-never-leak",
	}, nil
}

func (s *dnsToolService) ListZones(_ context.Context, userId, projectId string) ([]dnsdto.Zone, error) {
	s.userId, s.projectId = userId, projectId
	return []dnsdto.Zone{{Id: "zone", Name: "example.test", Status: "active", UpdatedAt: time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC)}}, nil
}

func (s *dnsToolService) ListManagedDomains(_ context.Context, userId, projectId string) ([]dnsdto.ManagedDomain, error) {
	s.userId, s.projectId = userId, projectId
	if s.err != nil {
		return nil, s.err
	}
	return []dnsdto.ManagedDomain{{
		Id:        "zone",
		Name:      "example.test",
		Status:    "active",
		AccountId: "acct-1",
		UpdatedAt: time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC),
		Enabled:   true,
		Available: true,
	}}, nil
}

func (s *dnsToolService) SetDomainEnabled(_ context.Context, userId, projectId, zoneId string, enabled bool) (dnsdto.ManagedDomain, error) {
	s.userId, s.projectId, s.zoneId, s.enabled = userId, projectId, zoneId, enabled
	if s.err != nil {
		return dnsdto.ManagedDomain{}, s.err
	}
	return dnsdto.ManagedDomain{Id: zoneId, Name: "example.test", Status: "active", Enabled: enabled, Available: enabled}, nil
}

func (s *dnsToolService) ListRecords(_ context.Context, userId, projectId, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	s.userId, s.projectId, s.zoneId, s.recordTypes = userId, projectId, zoneId, slices.Clone(recordTypes)
	if s.err != nil {
		return repository.Page[dnsdto.Record]{}, s.err
	}
	return repository.Page[dnsdto.Record]{Items: []dnsdto.Record{{Id: "record", Type: "A", Content: "192.0.2.1"}}, Page: page, PerPage: perPage, Total: 1}, nil
}

func (s *dnsToolService) CreateRecord(_ context.Context, userId, projectId, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	s.userId, s.projectId, s.zoneId = userId, projectId, zoneId
	return dnsdto.Record{Id: "record", Name: input.Name}, nil
}

func (s *dnsToolService) DeleteRecord(_ context.Context, userId, projectId, zoneId, recordId string) error {
	s.userId, s.projectId, s.zoneId, s.recordId = userId, projectId, zoneId, recordId
	return nil
}

func (s *dnsToolService) UpdateRecord(_ context.Context, userId, projectId, zoneId, recordId string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	s.userId, s.projectId, s.zoneId, s.recordId, s.input = userId, projectId, zoneId, recordId, input
	return dnsdto.Record{Id: recordId, Type: "A", Content: input.Content, TTL: input.TTL, Proxied: input.Proxied}, nil
}

func TestDNSToolsUseSelectedProjectWithoutEnvironmentOrGateway(t *testing.T) {
	service := &dnsToolService{}
	deps := Dependencies{
		ActorUserId:       "actor",
		SelectedProjectId: "project-1",
		Project:           &readyProjectService{},
		Environment:       missingEnvironmentService{},
		Gateway:           missingGatewayService{},
		DNS:               service,
	}
	server, err := NewServer(deps, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session := connectInMemory(t, server)
	for _, tc := range []struct {
		name      string
		arguments map[string]any
	}{
		{"orbit_get_dns_config", map[string]any{}},
		{"orbit_list_dns_domains", map[string]any{}},
		{"orbit_set_dns_domain_enabled", map[string]any{"zone_id": "zone", "enabled": false}},
		{"orbit_list_dns_zones", map[string]any{}},
		{"orbit_list_dns_records", map[string]any{"zone_id": "zone", "type": "A,CNAME", "page": 2, "per_page": 10}},
		{"orbit_create_dns_record", map[string]any{"zone_id": "zone", "type": "CNAME", "name": "api.example.test", "content": "target.example.test", "ttl": 1, "proxied": false}},
		{"orbit_delete_dns_record", map[string]any{"zone_id": "zone", "record_id": "record"}},
		{"orbit_update_dns_record", map[string]any{"zone_id": "zone", "record_id": "record", "content": "192.0.2.2", "ttl": 300, "proxied": false}},
	} {
		result, callErr := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.arguments})
		if callErr != nil {
			t.Fatal(callErr)
		}
		if result.IsError {
			t.Fatalf("%s failed: %#v", tc.name, result.Content)
		}
		if service.userId != "actor" || service.projectId != "project-1" {
			t.Fatalf("scope=%q/%q", service.userId, service.projectId)
		}
		if tc.name == "orbit_get_dns_config" {
			output := structuredOutput(t, result)
			raw, _ := json.Marshal(output)
			if strings.Contains(string(raw), "cf-secret-must-never-leak") || strings.Contains(string(raw), "api_token") {
				t.Fatalf("orbit_get_dns_config leaked token: %s", raw)
			}
			cfg := output["config"].(map[string]any)
			if cfg["provider"] != "cloudflare" || cfg["configured"] != true || cfg["gateway_uses_dns01"] != true {
				t.Fatalf("config=%#v", cfg)
			}
		}
		if tc.name == "orbit_list_dns_domains" {
			output := structuredOutput(t, result)
			domains := output["domains"].([]any)
			if len(domains) != 1 || domains[0].(map[string]any)["enabled"] != true || domains[0].(map[string]any)["available"] != true {
				t.Fatalf("domains=%#v", domains)
			}
		}
		if tc.name == "orbit_set_dns_domain_enabled" {
			output := structuredOutput(t, result)
			if service.zoneId != "zone" || service.enabled || output["domain"].(map[string]any)["enabled"] != false {
				t.Fatalf("set domain output=%#v enabled=%v", output, service.enabled)
			}
		}
		if tc.name == "orbit_list_dns_records" && !slices.Equal(service.recordTypes, []string{"A", "CNAME"}) {
			t.Fatalf("recordTypes=%#v", service.recordTypes)
		}
		if tc.name == "orbit_update_dns_record" {
			output := structuredOutput(t, result)
			if output["record"].(map[string]any)["content"] != "192.0.2.2" || service.zoneId != "zone" || service.recordId != "record" || service.input.Content != "192.0.2.2" || service.input.TTL != 300 || service.input.Proxied {
				t.Fatalf("output=%#v input=%#v", output, service.input)
			}
		}
	}

	// Missing enabled must be rejected instead of silently disabling.
	service.zoneId = ""
	missingEnabled, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_set_dns_domain_enabled",
		Arguments: map[string]any{"zone_id": "zone"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !missingEnabled.IsError || len(missingEnabled.Content) == 0 || !strings.Contains(missingEnabled.Content[0].(*mcp.TextContent).Text, "enabled") || service.zoneId != "" {
		var text string
		if len(missingEnabled.Content) > 0 {
			if tc, ok := missingEnabled.Content[0].(*mcp.TextContent); ok {
				text = tc.Text
			}
		}
		t.Fatalf("expected missing enabled error without invoking service, isError=%v text=%q zoneId=%q", missingEnabled.IsError, text, service.zoneId)
	}
}

func TestDNSToolsSurfaceDisabledZoneError(t *testing.T) {
	service := &dnsToolService{err: apperror.NewWithCode(apperror.KindValidation, "dns_zone_not_enabled", "This DNS zone is not enabled for the current project; enable it in Domain Management first")}
	deps := withReadyScope(Dependencies{DNS: service})
	server, err := NewServer(deps, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session := connectInMemory(t, server)
	result, callErr := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "orbit_list_dns_records",
		Arguments: map[string]any{"zone_id": "zone"},
	})
	if callErr != nil {
		t.Fatal(callErr)
	}
	if !result.IsError || len(result.Content) == 0 {
		t.Fatalf("expected MCP tool error, got %#v", result)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, "not enabled") {
		t.Fatalf("unexpected error content: %#v", result.Content[0])
	}
}
