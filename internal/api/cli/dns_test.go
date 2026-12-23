package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type dnsServiceFake struct {
	config      dnsdto.ConfigStatus
	zones       []dnsdto.Zone
	domains     []dnsdto.ManagedDomain
	domain      dnsdto.ManagedDomain
	recordsPage repository.Page[dnsdto.Record]
	record      dnsdto.Record
	err         error

	actorId     string
	projectId   string
	tokenInput  string
	zoneId      string
	enabled     bool
	recordId    string
	recordTypes []string
	search      string
	page        int
	perPage     int
	createInput dnsdto.CreateRecordInput
	updateInput dnsdto.UpdateRecordInput
	cleared     bool
	deleted     bool
}

func (f *dnsServiceFake) GetConfig(_ context.Context, actorId, projectId string) (dnsdto.ConfigStatus, error) {
	f.actorId, f.projectId = actorId, projectId
	if f.err != nil {
		return dnsdto.ConfigStatus{}, f.err
	}
	return f.config, nil
}

func (f *dnsServiceFake) UpdateToken(_ context.Context, actorId, projectId, rawToken string) (dnsdto.ConfigStatus, error) {
	f.actorId, f.projectId, f.tokenInput = actorId, projectId, rawToken
	if f.err != nil {
		return dnsdto.ConfigStatus{}, f.err
	}
	return f.config, nil
}

func (f *dnsServiceFake) ClearToken(_ context.Context, actorId, projectId string) (dnsdto.ConfigStatus, error) {
	f.actorId, f.projectId = actorId, projectId
	if f.err != nil {
		return dnsdto.ConfigStatus{}, f.err
	}
	f.cleared = true
	return f.config, nil
}

func (f *dnsServiceFake) ListZones(_ context.Context, actorId, projectId string) ([]dnsdto.Zone, error) {
	f.actorId, f.projectId = actorId, projectId
	if f.err != nil {
		return nil, f.err
	}
	return f.zones, nil
}

func (f *dnsServiceFake) ListManagedDomains(_ context.Context, actorId, projectId string) ([]dnsdto.ManagedDomain, error) {
	f.actorId, f.projectId = actorId, projectId
	if f.err != nil {
		return nil, f.err
	}
	return f.domains, nil
}

func (f *dnsServiceFake) SetDomainEnabled(_ context.Context, actorId, projectId, zoneId string, enabled bool) (dnsdto.ManagedDomain, error) {
	f.actorId, f.projectId, f.zoneId, f.enabled = actorId, projectId, zoneId, enabled
	if f.err != nil {
		return dnsdto.ManagedDomain{}, f.err
	}
	return f.domain, nil
}

func (f *dnsServiceFake) ListRecords(_ context.Context, actorId, projectId, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	f.actorId, f.projectId, f.zoneId = actorId, projectId, zoneId
	f.recordTypes, f.search, f.page, f.perPage = recordTypes, search, page, perPage
	if f.err != nil {
		return repository.Page[dnsdto.Record]{}, f.err
	}
	return f.recordsPage, nil
}

func (f *dnsServiceFake) CreateRecord(_ context.Context, actorId, projectId, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	f.actorId, f.projectId, f.zoneId, f.createInput = actorId, projectId, zoneId, input
	if f.err != nil {
		return dnsdto.Record{}, f.err
	}
	return f.record, nil
}

func (f *dnsServiceFake) UpdateRecord(_ context.Context, actorId, projectId, zoneId, recordId string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	f.actorId, f.projectId, f.zoneId, f.recordId, f.updateInput = actorId, projectId, zoneId, recordId, input
	if f.err != nil {
		return dnsdto.Record{}, f.err
	}
	return f.record, nil
}

func (f *dnsServiceFake) DeleteRecord(_ context.Context, actorId, projectId, zoneId, recordId string) error {
	f.actorId, f.projectId, f.zoneId, f.recordId = actorId, projectId, zoneId, recordId
	if f.err != nil {
		return f.err
	}
	f.deleted = true
	return nil
}

type projectResolverFake struct {
	ids map[string]string
	err error
}

func (f projectResolverFake) ProjectIdByCode(_ context.Context, code string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	id, ok := f.ids[code]
	if !ok {
		return "", apperror.New(apperror.KindNotFound, "Project not found")
	}
	return id, nil
}

func TestDNSZonesAndRecordsCommands(t *testing.T) {
	zoneId := "0123456789abcdef0123456789abcdef"
	recordId := "fedcba9876543210fedcba9876543210"
	sampleRecord := dnsdto.Record{
		Id: recordId, Name: "api.example.test", Type: "A", Content: "203.0.113.10", TTL: 1, Proxied: true, Proxiable: true,
	}

	openWith := func(dns *dnsServiceFake, closed *bool) func(context.Context) (Services, func(), error) {
		return func(context.Context) (Services, func(), error) {
			return Services{
				ActorId:  "actor-1",
				DNS:      dns,
				Projects: projectResolverFake{ids: map[string]string{"demo": "proj-1"}},
			}, func() { *closed = true }, nil
		}
	}

	t.Run("dns zones text and json", func(t *testing.T) {
		dns := &dnsServiceFake{zones: []dnsdto.Zone{{Id: zoneId, Name: "example.test"}}}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "zones", "--project", "demo"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || dns.actorId != "actor-1" || dns.projectId != "proj-1" || out.String() != zoneId+"\texample.test\n" {
			t.Fatalf("closed=%v actor=%q project=%q out=%q", closed, dns.actorId, dns.projectId, out.String())
		}

		out.Reset()
		closed = false
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "zones", "--project", "demo", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Zones []map[string]string `json:"zones"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil || len(payload.Zones) != 1 || payload.Zones[0]["id"] != zoneId || payload.Zones[0]["name"] != "example.test" {
			t.Fatalf("zones json = %q err=%v", out.String(), err)
		}
	})

	t.Run("dns records list defaults, multi-type parsing, text and json", func(t *testing.T) {
		dns := &dnsServiceFake{recordsPage: repository.Page[dnsdto.Record]{
			Items: []dnsdto.Record{sampleRecord}, Total: 1, Page: 1, PerPage: 50,
		}}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "list", "--project", "demo", "--zone", zoneId, "--type", "A, CNAME", "--type", "TXT", "--search", "api"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		wantTypes := []string{"A", "CNAME", "TXT"}
		if !closed || !reflect.DeepEqual(dns.recordTypes, wantTypes) || dns.search != "api" || dns.page != 1 || dns.perPage != 50 {
			t.Fatalf("list args types=%#v search=%q page=%d perPage=%d closed=%v", dns.recordTypes, dns.search, dns.page, dns.perPage, closed)
		}
		wantLine := recordId + "\tapi.example.test\tA\t203.0.113.10\t1\ttrue\ttrue\n"
		if out.String() != wantLine {
			t.Fatalf("records list text = %q, want %q", out.String(), wantLine)
		}

		out.Reset()
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "list", "--project", "demo", "--zone", zoneId, "--page", "2", "--per-page", "25", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if dns.recordTypes != nil || dns.page != 2 || dns.perPage != 25 {
			t.Fatalf("list json args types=%#v page=%d perPage=%d", dns.recordTypes, dns.page, dns.perPage)
		}
		var payload map[string]any
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		records, ok := payload["records"].([]any)
		if !ok || len(records) != 1 || payload["total"] != float64(1) || payload["page"] != float64(1) || payload["per_page"] != float64(50) {
			t.Fatalf("records list json = %+v", payload)
		}
	})

	t.Run("dns records create and update text and json", func(t *testing.T) {
		dns := &dnsServiceFake{record: sampleRecord}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "create", "--project", "demo", "--zone", zoneId, "--name", "api.example.test", "--type", "A", "--content", "203.0.113.10", "--ttl", "120", "--proxied=true", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || dns.createInput.Name != "api.example.test" || dns.createInput.Type != "A" || dns.createInput.Content != "203.0.113.10" || dns.createInput.TTL != 120 || !dns.createInput.Proxied {
			t.Fatalf("create input = %+v closed=%v", dns.createInput, closed)
		}
		var createPayload struct {
			Record map[string]any `json:"record"`
		}
		if err := json.Unmarshal(out.Bytes(), &createPayload); err != nil || createPayload.Record["id"] != recordId {
			t.Fatalf("create json = %q err=%v", out.String(), err)
		}

		out.Reset()
		closed = false
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "update", "--project", "demo", "--zone", zoneId, "--record", recordId, "--content", "203.0.113.20"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || dns.recordId != recordId || dns.updateInput.Content != "203.0.113.20" || dns.updateInput.TTL != 1 || dns.updateInput.Proxied {
			t.Fatalf("update input = %+v recordId=%q closed=%v", dns.updateInput, dns.recordId, closed)
		}
		if !strings.HasPrefix(out.String(), recordId+"\tapi.example.test\t") {
			t.Fatalf("update text = %q", out.String())
		}
	})

	t.Run("dns records delete text and json", func(t *testing.T) {
		dns := &dnsServiceFake{}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "delete", "--project", "demo", "--zone", zoneId, "--record", recordId})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || !dns.deleted || out.String() != "Deleted DNS record "+recordId+" in zone "+zoneId+".\n" {
			t.Fatalf("delete text out=%q deleted=%v closed=%v", out.String(), dns.deleted, closed)
		}

		out.Reset()
		dns.deleted = false
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "records", "delete", "--project", "demo", "--zone", zoneId, "--record", recordId, "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var deletePayload map[string]any
		if err := json.Unmarshal(out.Bytes(), &deletePayload); err != nil || deletePayload["deleted"] != true || deletePayload["zone_id"] != zoneId || deletePayload["record_id"] != recordId {
			t.Fatalf("delete json = %q err=%v", out.String(), err)
		}
	})

	t.Run("dns config get, set, and clear never expose plaintext token", func(t *testing.T) {
		updatedAt := time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC)
		dns := &dnsServiceFake{config: dnsdto.ConfigStatus{
			Provider: "cloudflare", Configured: true, GatewayUsesDNS01: true, UpdatedAt: updatedAt, ApiToken: "cf-super-secret",
		}}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "config", "get", "--project", "demo"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || out.String() != "cloudflare\ttrue\ttrue\t2026-10-06T09:32:49Z\n" || strings.Contains(out.String(), "cf-super-secret") {
			t.Fatalf("config get text = %q closed=%v", out.String(), closed)
		}

		out.Reset()
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "config", "get", "--project", "demo", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "cf-super-secret") || strings.Contains(out.String(), "api_token") {
			t.Fatalf("config get json leaked token: %s", out.String())
		}

		out.Reset()
		closed = false
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetIn(strings.NewReader("  cf-from-stdin \n"))
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "config", "set", "--project", "demo", "--token-stdin"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !closed || dns.tokenInput != "cf-from-stdin" || !strings.Contains(out.String(), "redeploy the Gateway") || strings.Contains(out.String(), "cf-from-stdin") {
			t.Fatalf("config set stdin token=%q out=%q closed=%v", dns.tokenInput, out.String(), closed)
		}

		out.Reset()
		dns.config = dnsdto.ConfigStatus{Provider: "cloudflare", Configured: false}
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "config", "clear", "--project", "demo", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var clearedPayload struct {
			Config map[string]any `json:"config"`
		}
		if err := json.Unmarshal(out.Bytes(), &clearedPayload); err != nil || !dns.cleared || clearedPayload.Config["configured"] != false {
			t.Fatalf("config clear json = %q err=%v", out.String(), err)
		}
	})

	t.Run("dns domains list, enable, and disable text and json", func(t *testing.T) {
		updatedAt := time.Date(2026, 10, 6, 9, 32, 49, 0, time.UTC)
		sampleDomain := dnsdto.ManagedDomain{
			Id: zoneId, Name: "example.test", Status: "active", AccountId: "acct-1", UpdatedAt: updatedAt, Enabled: true, Available: true,
		}
		dns := &dnsServiceFake{domains: []dnsdto.ManagedDomain{sampleDomain}, domain: sampleDomain}
		closed := false
		cmd := NewCommand(Dependencies{Open: openWith(dns, &closed)})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "domains", "list", "--project", "demo"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		wantLine := zoneId + "\texample.test\tactive\ttrue\ttrue\t2026-10-06T09:32:49Z\n"
		if !closed || out.String() != wantLine {
			t.Fatalf("domains list text = %q, want %q", out.String(), wantLine)
		}

		out.Reset()
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "domains", "enable", "--project", "demo", "--zone", zoneId, "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !dns.enabled || dns.zoneId != zoneId || !strings.Contains(out.String(), `"enabled":true`) {
			t.Fatalf("domains enable enabled=%v zone=%q out=%s", dns.enabled, dns.zoneId, out.String())
		}

		out.Reset()
		dns.domain.Enabled = false
		dns.domain.Available = false
		cmd = NewCommand(Dependencies{Open: openWith(dns, &closed)})
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"dns", "domains", "disable", "--project", "demo", "--zone", zoneId})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if dns.enabled || !strings.Contains(out.String(), "\tfalse\tfalse\t") {
			t.Fatalf("domains disable enabled=%v out=%q", dns.enabled, out.String())
		}
	})
}

func TestDNSCommandValidationAndFailureMapping(t *testing.T) {
	t.Run("missing required flags reject before opening services", func(t *testing.T) {
		for _, args := range [][]string{
			{"dns", "config", "get"},
			{"dns", "config", "set", "--project", "demo"},
			{"dns", "config", "set", "--project", "demo", "--token", "a", "--token-stdin"},
			{"dns", "config", "clear"},
			{"dns", "domains", "list"},
			{"dns", "domains", "enable", "--project", "demo"},
			{"dns", "domains", "disable", "--project", "demo"},
			{"dns", "zones"},
			{"dns", "records", "list", "--project", "demo"},
			{"dns", "records", "create", "--project", "demo", "--zone", "z1", "--name", "a", "--type", "A"},
			{"dns", "records", "update", "--project", "demo", "--zone", "z1", "--content", "1.2.3.4"},
			{"dns", "records", "delete", "--project", "demo", "--zone", "z1"},
		} {
			cmd := NewCommand(Dependencies{Open: func(context.Context) (Services, func(), error) {
				t.Fatalf("opened services despite missing required flag for %v", args)
				return Services{}, nil, nil
			}})
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err == nil {
				t.Fatalf("args %v succeeded, want required flag error", args)
			}
		}
	})

	t.Run("resolver and service errors map to expected exit codes and JSON error envelope", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			resolver    projectResolverFake
			dnsErr      error
			args        []string
			wantCode    int
			wantMessage string
		}{
			{
				name:        "unknown project returns 255",
				resolver:    projectResolverFake{ids: map[string]string{}},
				args:        []string{"dns", "zones", "--project", "missing", "--json"},
				wantCode:    255,
				wantMessage: "Project not found",
			},
			{
				name:        "validation error returns 2",
				resolver:    projectResolverFake{ids: map[string]string{"demo": "proj-1"}},
				dnsErr:      apperror.New(apperror.KindValidation, "type must be A or CNAME"),
				args:        []string{"dns", "records", "create", "--project", "demo", "--zone", "z1", "--name", "a", "--type", "TXT", "--content", "v", "--json"},
				wantCode:    2,
				wantMessage: "type must be A or CNAME",
			},
			{
				name:        "disabled zone error returns 2",
				resolver:    projectResolverFake{ids: map[string]string{"demo": "proj-1"}},
				dnsErr:      apperror.NewWithCode(apperror.KindValidation, "dns_zone_not_enabled", "This DNS zone is not enabled for the current project; enable it in Domain Management first"),
				args:        []string{"dns", "records", "list", "--project", "demo", "--zone", "z1", "--json"},
				wantCode:    2,
				wantMessage: "This DNS zone is not enabled for the current project; enable it in Domain Management first",
			},
			{
				name:        "forbidden error returns 255",
				resolver:    projectResolverFake{ids: map[string]string{"demo": "proj-1"}},
				dnsErr:      apperror.New(apperror.KindForbidden, "Permission denied"),
				args:        []string{"dns", "records", "delete", "--project", "demo", "--zone", "z1", "--record", "r1"},
				wantCode:    255,
				wantMessage: "Permission denied",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				closed := false
				cmd := NewCommand(Dependencies{Open: func(context.Context) (Services, func(), error) {
					return Services{
						ActorId:  "actor-1",
						DNS:      &dnsServiceFake{err: tc.dnsErr},
						Projects: tc.resolver,
					}, func() { closed = true }, nil
				}})
				var out bytes.Buffer
				cmd.SetOut(&out)
				cmd.SetErr(io.Discard)
				cmd.SetArgs(tc.args)
				err := cmd.Execute()
				var exit *ExitError
				if !errors.As(err, &exit) || exit.Code != tc.wantCode {
					t.Fatalf("err = %v, want exit code %d", err, tc.wantCode)
				}
				if !closed {
					t.Fatal("expected services closer to run on error")
				}
				if strings.HasSuffix(tc.args[len(tc.args)-1], "--json") {
					var errPayload map[string]string
					if jsonErr := json.Unmarshal(out.Bytes(), &errPayload); jsonErr != nil || errPayload["state"] != "platform_error" || errPayload["error"] != tc.wantMessage {
						t.Fatalf("json error output = %q err=%v", out.String(), jsonErr)
					}
				} else if !strings.Contains(err.Error(), tc.wantMessage) {
					t.Fatalf("error = %q, want %q", err.Error(), tc.wantMessage)
				}
			})
		}
	})
}
