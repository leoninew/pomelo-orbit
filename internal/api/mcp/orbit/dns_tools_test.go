package orbit

import (
	"context"
	"slices"
	"strings"
	"testing"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type dnsToolService struct {
	userId, projectId, zoneId, recordId string
	recordTypes                         []string
	input                               dnsdto.UpdateRecordInput
	err                                 error
}

func (s *dnsToolService) ListZones(_ context.Context, userId, projectId string) ([]dnsdto.Zone, error) {
	s.userId, s.projectId = userId, projectId
	return []dnsdto.Zone{{Id: "zone", Name: "example.test"}}, nil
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

func TestDNSToolsUseSelectedProjectWithoutRuntimeOrTransaction(t *testing.T) {
	service := &dnsToolService{}
	deps := withReadyScope(Dependencies{DNS: service})
	server, err := NewServer(deps, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session := connectInMemory(t, server)
	for _, tc := range []struct {
		name      string
		arguments map[string]any
	}{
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
