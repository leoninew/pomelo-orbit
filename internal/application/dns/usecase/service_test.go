package dnssvc

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnsport "github.com/leoninew/pomelo-orbit/internal/application/dns/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testZoneId = "11111111111111111111111111111111"
const testOtherZoneId = "33333333333333333333333333333333"
const testStaleZoneId = "44444444444444444444444444444444"
const testRecordId = "22222222222222222222222222222222"

type projectStub struct{ member bool }

func (p projectStub) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project"}, nil
}
func (p projectStub) IsProjectMember(context.Context, string, string) (bool, error) {
	return p.member, nil
}

type gatewayStub struct {
	calls       int
	acmeProfile string
	err         error
}

func (g *gatewayStub) GatewayConfigByProject(_ context.Context, projectId string) (model.GatewayConfig, error) {
	g.calls++
	if g.err != nil {
		return model.GatewayConfig{}, g.err
	}
	return model.GatewayConfig{ApplicationId: projectId, AcmeProfile: g.acmeProfile}, nil
}

type configStoreStub struct {
	calls         int
	lastProjectId string
	token         string
	provider      string
	updatedAt     time.Time
	err           error
	upsertCalls   int
	deleteCalls   int
}

func (c *configStoreStub) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	c.calls++
	c.lastProjectId = projectId
	if c.err != nil {
		return model.ProjectDNSConfig{}, c.err
	}
	if strings.TrimSpace(c.token) == "" {
		return model.ProjectDNSConfig{}, repository.ErrNotFound
	}
	provider := c.provider
	if provider == "" {
		provider = "cloudflare"
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: provider, ApiToken: c.token, UpdatedAt: c.updatedAt}, nil
}

func (c *configStoreStub) UpsertDNSConfig(_ context.Context, cfg model.ProjectDNSConfig) error {
	c.upsertCalls++
	c.lastProjectId = cfg.ProjectId
	c.provider = cfg.Provider
	c.token = cfg.ApiToken
	c.updatedAt = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	c.err = nil
	return nil
}

func (c *configStoreStub) DeleteDNSConfig(_ context.Context, projectId string) error {
	c.deleteCalls++
	c.lastProjectId = projectId
	c.token = ""
	c.err = repository.ErrNotFound
	return nil
}

type zoneStoreStub struct {
	enabled map[string]map[string]model.ProjectDNSZone
	listErr error
	hasErr  error
	saveErr error
	delErr  error
}

func newZoneStoreStub(projectId string, zones ...model.ProjectDNSZone) *zoneStoreStub {
	store := &zoneStoreStub{enabled: make(map[string]map[string]model.ProjectDNSZone)}
	if projectId != "" && len(zones) > 0 {
		store.enabled[projectId] = make(map[string]model.ProjectDNSZone, len(zones))
		for _, z := range zones {
			z.ProjectId = projectId
			store.enabled[projectId][z.ZoneId] = z
		}
	}
	return store
}

func (z *zoneStoreStub) ListEnabledZones(_ context.Context, projectId string) ([]model.ProjectDNSZone, error) {
	if z.listErr != nil {
		return nil, z.listErr
	}
	items := make([]model.ProjectDNSZone, 0, len(z.enabled[projectId]))
	for _, item := range z.enabled[projectId] {
		items = append(items, item)
	}
	return items, nil
}

func (z *zoneStoreStub) HasEnabledZone(_ context.Context, projectId, zoneId string) (bool, error) {
	if z.hasErr != nil {
		return false, z.hasErr
	}
	_, ok := z.enabled[projectId][zoneId]
	return ok, nil
}

func (z *zoneStoreStub) EnableZone(_ context.Context, projectId, zoneId, zoneName string) error {
	if z.saveErr != nil {
		return z.saveErr
	}
	if z.enabled[projectId] == nil {
		z.enabled[projectId] = make(map[string]model.ProjectDNSZone)
	}
	z.enabled[projectId][zoneId] = model.ProjectDNSZone{ProjectId: projectId, ZoneId: zoneId, ZoneName: zoneName}
	return nil
}

func (z *zoneStoreStub) DisableZone(_ context.Context, projectId, zoneId string) error {
	if z.delErr != nil {
		return z.delErr
	}
	delete(z.enabled[projectId], zoneId)
	return nil
}

type providerStub struct {
	dnsport.Provider
	calls       int
	zones       []dnsdto.Zone
	zoneResult  dnsdto.Zone
	zoneErr     error
	token       string
	zoneId      string
	recordTypes []string
	recordId    string
	current     dnsdto.Record
	input       dnsdto.UpdateRecordInput
	readErr     error
}

func (p *providerStub) ListZones(_ context.Context, token string) ([]dnsdto.Zone, error) {
	p.calls++
	p.token = token
	if p.zones != nil {
		return p.zones, nil
	}
	return []dnsdto.Zone{{Id: testZoneId, Name: "example.test", Status: "active", AccountId: "acct-1"}}, nil
}

func (p *providerStub) Zone(_ context.Context, token, zoneId string) (dnsdto.Zone, error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	if p.zoneErr != nil {
		return dnsdto.Zone{}, p.zoneErr
	}
	if p.zoneResult.Id != "" {
		return p.zoneResult, nil
	}
	return dnsdto.Zone{Id: zoneId, Name: "example.test", Status: "active", AccountId: "acct-1"}, nil
}
func (p *providerStub) ListRecords(_ context.Context, token, zoneId string, recordTypes []string, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.recordTypes = slices.Clone(recordTypes)
	return repository.Page[dnsdto.Record]{Items: []dnsdto.Record{p.current}, Page: page, PerPage: perPage, Total: 1}, nil
}
func (p *providerStub) Record(_ context.Context, token, zoneId, recordId string) (dnsdto.Record, error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.recordId = recordId
	return p.current, p.readErr
}
func (p *providerStub) UpdateRecord(_ context.Context, token, zoneId, recordId, name, recordType string, input dnsdto.UpdateRecordInput) (dnsdto.Record, error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.recordId = recordId
	p.input = input
	return dnsdto.Record{Id: recordId, Name: name, Type: recordType, Content: input.Content, TTL: input.TTL, Proxied: input.Proxied, Proxiable: p.current.Proxiable}, nil
}

func TestDNSRequiresProjectMembershipBeforeReadingToken(t *testing.T) {
	configs := &configStoreStub{token: "secret"}
	provider := &providerStub{}
	svc := New(projectStub{}, &gatewayStub{}, configs, newZoneStoreStub("project"), provider)
	_, err := svc.ListZones(context.Background(), "outsider", "project")
	if !apperror.IsKind(err, apperror.KindForbidden) || configs.calls != 0 || provider.calls != 0 {
		t.Fatalf("err=%v config calls=%d provider calls=%d", err, configs.calls, provider.calls)
	}
}

func TestDNSReportsMissingToken(t *testing.T) {
	provider := &providerStub{}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{}, newZoneStoreStub("project"), provider)
	_, err := svc.ListZones(context.Background(), "actor", "project")
	if got := apperror.Classify(err); got.Code != "dns_not_configured" || provider.calls != 0 {
		t.Fatalf("error=%#v provider calls=%d", got, provider.calls)
	}
}

func TestDNSListsZonesAndARecordsWithProjectToken(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Type: "A", Content: "192.0.2.1"}}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: " environment-token "}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId, ZoneName: "example.test"}), provider)
	zones, err := svc.ListZones(context.Background(), "actor", "project")
	if err != nil || len(zones) != 1 || zones[0].Id != testZoneId {
		t.Fatalf("zones=%#v err=%v", zones, err)
	}
	records, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, []string{"A"}, "", 2, 10)
	if err != nil || records.Page != 2 || records.PerPage != 10 || records.Total != 1 || len(records.Items) != 1 || provider.token != "environment-token" || provider.zoneId != testZoneId || !slices.Equal(provider.recordTypes, []string{"A"}) {
		t.Fatalf("records=%#v token=%q zone=%q types=%#v err=%v", records, provider.token, provider.zoneId, provider.recordTypes, err)
	}
	multiRecords, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, []string{" A ", "CNAME", "TXT", "A"}, "", 1, 20)
	if err != nil || len(multiRecords.Items) != 1 || !slices.Equal(provider.recordTypes, []string{"A", "CNAME", "TXT"}) {
		t.Fatalf("multiRecords=%#v types=%#v err=%v", multiRecords, provider.recordTypes, err)
	}
	allRecords, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, nil, "", 1, 20)
	if err != nil || len(allRecords.Items) != 1 || len(provider.recordTypes) != 0 {
		t.Fatalf("allRecords=%#v types=%#v err=%v", allRecords, provider.recordTypes, err)
	}
	if _, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, []string{"UNKNOWN"}, "", 1, 20); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for unsupported filter type, got %v", err)
	}
	if _, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, []string{"A", ""}, "", 1, 20); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for empty filter type item, got %v", err)
	}
}

func TestDNSRejectsInvalidRecordChangesBeforeProviderCall(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		ttl           int
	}{
		{"missing content", " ", 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &providerStub{}
			svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
			_, err := svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: tc.content, TTL: tc.ttl})
			if !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, provider.calls)
			}
		})
	}
}

func TestDNSOnlyUpdatesSupportedRecords(t *testing.T) {
	for _, recordType := range []string{"AAAA", "TXT"} {
		t.Run(recordType, func(t *testing.T) {
			provider := &providerStub{current: dnsdto.Record{Type: recordType}}
			svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
			_, err := svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300})
			if !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 1 {
				t.Fatalf("err=%v calls=%d", err, provider.calls)
			}
		})
	}
}

func TestDNSUpdatesAddressAndNormalizesProxiedTTL(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Name: "api.example.test", Type: "A", Proxiable: true}}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	result, err := svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: " 192.0.2.2 ", TTL: 300, Proxied: true})
	if err != nil || result.Content != "192.0.2.2" || result.Name != "api.example.test" || result.TTL != 1 || !result.Proxied || provider.calls != 2 || provider.recordId != testRecordId || provider.input.TTL != 1 {
		t.Fatalf("record=%#v input=%#v calls=%d err=%v", result, provider.input, provider.calls, err)
	}
	provider.readErr = apperror.New(apperror.KindNotFound, "record gone")
	provider.calls = 0
	_, err = svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: "192.0.2.2", TTL: 1})
	if !apperror.IsKind(err, apperror.KindNotFound) || provider.calls != 1 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
}

func (p *providerStub) CreateRecord(_ context.Context, token, zoneId string, input dnsdto.CreateRecordInput) (dnsdto.Record, error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.input = input.UpdateRecordInput
	return dnsdto.Record{Name: input.Name, Type: input.Type, Content: input.Content, TTL: input.TTL, Proxied: input.Proxied}, nil
}
func TestCreateARecordAuthorizationAndValidation(t *testing.T) {
	provider := &providerStub{}
	input := dnsdto.CreateRecordInput{Name: " api.example.test ", Type: "A", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: " 192.0.2.1 ", TTL: 300, Proxied: true}}
	denied := New(projectStub{}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	if _, err := denied.CreateRecord(context.Background(), "outsider", "project", testZoneId, input); !apperror.IsKind(err, apperror.KindForbidden) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	invalid := input
	invalid.Name = "  "
	if _, err := svc.CreateRecord(context.Background(), "actor", "project", testZoneId, invalid); !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	invalid = input
	invalid.Content = " "
	if _, err := svc.CreateRecord(context.Background(), "actor", "project", testZoneId, invalid); !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	result, err := svc.CreateRecord(context.Background(), "actor", "project", testZoneId, input)
	if err != nil || result.Name != "api.example.test" || result.Content != "192.0.2.1" || result.TTL != 1 || !result.Proxied || provider.calls != 1 {
		t.Fatalf("result=%#v err=%v calls=%d", result, err, provider.calls)
	}
}

func (p *providerStub) DeleteRecord(_ context.Context, token, zoneId, recordId string) error {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.recordId = recordId
	return nil
}
func TestDeleteARecordChecksMembershipAndType(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Type: "A"}}
	denied := New(projectStub{}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	if err := denied.DeleteRecord(context.Background(), "outsider", "project", testZoneId, testRecordId); !apperror.IsKind(err, apperror.KindForbidden) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	provider.current.Type = "TXT"
	if err := svc.DeleteRecord(context.Background(), "actor", "project", testZoneId, testRecordId); !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 1 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	provider.current.Type = "A"
	provider.calls = 0
	if err := svc.DeleteRecord(context.Background(), "actor", "project", testZoneId, testRecordId); err != nil || provider.calls != 2 || provider.recordId != testRecordId {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
}

func TestCNAMEManagementDoesNotValidateContent(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Type: "CNAME", Name: "alias.example.test", Proxiable: true}}
	svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)
	input := dnsdto.CreateRecordInput{Name: "alias", Type: "CNAME", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "target.example.test", TTL: 300}}
	created, err := svc.CreateRecord(context.Background(), "actor", "project", testZoneId, input)
	if err != nil || created.Type != "CNAME" || created.Content != input.Content {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	updated, err := svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: "  invalid target  ", TTL: 29})
	if err != nil || updated.Type != "CNAME" || updated.Content != "invalid target" || updated.TTL != 29 {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	if err := svc.DeleteRecord(context.Background(), "actor", "project", testZoneId, testRecordId); err != nil {
		t.Fatal(err)
	}
}

type projectLookupStub struct {
	lastProjectId string
	projectErr    error
	member        bool
}

func (p *projectLookupStub) Project(_ context.Context, projectId string) (model.Project, error) {
	p.lastProjectId = projectId
	if p.projectErr != nil {
		return model.Project{}, p.projectErr
	}
	return model.Project{Id: projectId}, nil
}

func (p *projectLookupStub) IsProjectMember(_ context.Context, projectId, _ string) (bool, error) {
	p.lastProjectId = projectId
	return p.member, nil
}

func TestDNSServiceValidationTrimAndFailClosed(t *testing.T) {
	ctx := t.Context()

	t.Run("zero-value service fails closed with KindInternal", func(t *testing.T) {
		var zero Service
		if _, err := zero.ListZones(ctx, "actor", "project"); !apperror.IsKind(err, apperror.KindInternal) {
			t.Fatalf("zero service err = %v, want KindInternal", err)
		}
	})

	t.Run("empty and padded projectId, missing project, and missing dns config", func(t *testing.T) {
		projects := &projectLookupStub{member: true}
		configs := &configStoreStub{token: "tok"}
		provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Type: "A", Proxiable: true}}
		svc := New(projects, &gatewayStub{}, configs, newZoneStoreStub("proj-1", model.ProjectDNSZone{ZoneId: testZoneId}), provider)

		if _, err := svc.ListZones(ctx, "actor", "   "); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("blank projectId err = %v, want KindValidation", err)
		}

		if _, err := svc.ListZones(ctx, "actor", "  proj-1  "); err != nil {
			t.Fatalf("padded projectId err = %v", err)
		}
		if projects.lastProjectId != "proj-1" || configs.lastProjectId != "proj-1" {
			t.Fatalf("expected trimmed projectId proj-1, got project=%q config=%q", projects.lastProjectId, configs.lastProjectId)
		}

		projects.projectErr = repository.ErrNotFound
		if _, err := svc.ListZones(ctx, "actor", "proj-missing"); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("missing project err = %v, want KindNotFound", err)
		}
		projects.projectErr = nil

		configs.err = repository.ErrNotFound
		if _, err := svc.ListZones(ctx, "actor", "proj-1"); apperror.Classify(err).Code != "dns_not_configured" {
			t.Fatalf("missing dns config err = %v, want dns_not_configured", err)
		}
	})

	t.Run("trims zoneId/recordId/type and rejects invalid IDs, pagination, non-proxiable, and unsupported create type", func(t *testing.T) {
		provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Name: "api.example.test", Type: "A", Proxiable: false}}
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testZoneId}), provider)

		if _, err := svc.ListRecords(ctx, "actor", "project", "bad-zone", nil, "", 1, 20); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid zoneId err = %v", err)
		}
		for _, tc := range [][2]int{{0, 20}, {1, 0}, {1, 101}} {
			if _, err := svc.ListRecords(ctx, "actor", "project", testZoneId, nil, "", tc[0], tc[1]); !apperror.IsKind(err, apperror.KindValidation) {
				t.Fatalf("page=%d perPage=%d err = %v, want KindValidation", tc[0], tc[1], err)
			}
		}
		if _, err := svc.ListRecords(ctx, "actor", "project", " "+testZoneId+" ", []string{" A "}, "", 1, 20); err != nil || provider.zoneId != testZoneId || !slices.Equal(provider.recordTypes, []string{"A"}) {
			t.Fatalf("trimmed ListRecords zone=%q types=%#v err=%v", provider.zoneId, provider.recordTypes, err)
		}

		if _, err := svc.CreateRecord(ctx, "actor", "project", testZoneId, dnsdto.CreateRecordInput{
			Name: "a", Type: "TXT", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "v=1", TTL: 1},
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("unsupported create type err = %v", err)
		}
		if _, err := svc.CreateRecord(ctx, "actor", "project", " "+testZoneId+" ", dnsdto.CreateRecordInput{
			Name: "a", Type: " A ", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300},
		}); err != nil || provider.zoneId != testZoneId {
			t.Fatalf("trimmed CreateRecord err = %v", err)
		}

		if _, err := svc.UpdateRecord(ctx, "actor", "project", testZoneId, "bad-rec", dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid recordId update err = %v", err)
		}
		if _, err := svc.UpdateRecord(ctx, "actor", "project", " "+testZoneId+" ", " "+testRecordId+" ", dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300, Proxied: true}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("non-proxiable update err = %v, want KindValidation", err)
		}

		if err := svc.DeleteRecord(ctx, "actor", "project", testZoneId, "bad-rec"); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid recordId delete err = %v", err)
		}
		if err := svc.DeleteRecord(ctx, "actor", "project", " "+testZoneId+" ", " "+testRecordId+" "); err != nil || provider.zoneId != testZoneId || provider.recordId != testRecordId {
			t.Fatalf("trimmed DeleteRecord zone=%q rec=%q err=%v", provider.zoneId, provider.recordId, err)
		}
	})
}

func TestDNSZoneWhitelistAndManagedDomains(t *testing.T) {
	ctx := t.Context()

	t.Run("ListZones returns empty without calling provider when whitelist is empty", func(t *testing.T) {
		provider := &providerStub{}
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project"), provider)
		zones, err := svc.ListZones(ctx, "actor", "project")
		if err != nil || len(zones) != 0 || zones == nil || provider.calls != 0 {
			t.Fatalf("zones=%#v err=%v calls=%d", zones, err, provider.calls)
		}
	})

	t.Run("ListZones intersects enabled zones with Cloudflare zones and preserves metadata", func(t *testing.T) {
		provider := &providerStub{zones: []dnsdto.Zone{
			{Id: testZoneId, Name: "enabled.test", Status: "active", AccountId: "acct-1"},
			{Id: testOtherZoneId, Name: "other.test", Status: "pending", AccountId: "acct-2"},
		}}
		store := newZoneStoreStub("project",
			model.ProjectDNSZone{ZoneId: testZoneId, ZoneName: "enabled.test"},
			model.ProjectDNSZone{ZoneId: testStaleZoneId, ZoneName: "stale.test"},
		)
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, store, provider)
		zones, err := svc.ListZones(ctx, "actor", "project")
		if err != nil || len(zones) != 1 || zones[0].Id != testZoneId || zones[0].Status != "active" || zones[0].AccountId != "acct-1" {
			t.Fatalf("zones=%#v err=%v", zones, err)
		}
	})

	t.Run("ListManagedDomains merges Cloudflare zones and stale enabled entries sorted deterministically", func(t *testing.T) {
		provider := &providerStub{zones: []dnsdto.Zone{
			{Id: testOtherZoneId, Name: "zeta.test", Status: "pending", AccountId: "acct-2"},
			{Id: testZoneId, Name: "alpha.test", Status: "active", AccountId: "acct-1"},
		}}
		store := newZoneStoreStub("project",
			model.ProjectDNSZone{ZoneId: testZoneId, ZoneName: "old-alpha.test"},
			model.ProjectDNSZone{ZoneId: testStaleZoneId, ZoneName: "gone.test"},
		)
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, store, provider)
		domains, err := svc.ListManagedDomains(ctx, "actor", "project")
		if err != nil || len(domains) != 3 {
			t.Fatalf("domains=%#v err=%v", domains, err)
		}
		if domains[0].Id != testZoneId || !domains[0].Enabled || !domains[0].Available || domains[0].Name != "alpha.test" {
			t.Fatalf("domains[0]=%#v", domains[0])
		}
		if domains[1].Id != testOtherZoneId || domains[1].Enabled || !domains[1].Available {
			t.Fatalf("domains[1]=%#v", domains[1])
		}
		if domains[2].Id != testStaleZoneId || !domains[2].Enabled || domains[2].Available || domains[2].Name != "gone.test" {
			t.Fatalf("domains[2]=%#v", domains[2])
		}
	})

	t.Run("SetDomainEnabled validates upstream on enable and disables idempotently without token", func(t *testing.T) {
		provider := &providerStub{
			zoneResult: dnsdto.Zone{Id: testZoneId, Name: "authoritative.test", Status: "active", AccountId: "acct-9"},
		}
		store := newZoneStoreStub("project", model.ProjectDNSZone{ZoneId: testStaleZoneId, ZoneName: "stale.test"})
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, store, provider)

		enabled, err := svc.SetDomainEnabled(ctx, "actor", "project", " "+testZoneId+" ", true)
		if err != nil || !enabled.Enabled || !enabled.Available || enabled.Name != "authoritative.test" || enabled.AccountId != "acct-9" {
			t.Fatalf("enabled=%#v err=%v", enabled, err)
		}
		if got := store.enabled["project"][testZoneId]; got.ZoneName != "authoritative.test" {
			t.Fatalf("stored zone=%#v", got)
		}

		// Provider failure does not persist.
		provider.zoneErr = apperror.New(apperror.KindNotFound, "not found")
		if _, err := svc.SetDomainEnabled(ctx, "actor", "project", testOtherZoneId, true); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("expected not found on enable, got %v", err)
		}
		if _, exists := store.enabled["project"][testOtherZoneId]; exists {
			t.Fatal("failed enable must not persist zone")
		}

		// Disable works even when project DNS token is empty and zone is stale.
		noTokenSvc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{}, store, provider)
		disabled, err := noTokenSvc.SetDomainEnabled(ctx, "actor", "project", testStaleZoneId, false)
		if err != nil || disabled.Enabled || disabled.Available {
			t.Fatalf("disabled=%#v err=%v", disabled, err)
		}
		if _, exists := store.enabled["project"][testStaleZoneId]; exists {
			t.Fatal("expected stale zone removed on disable")
		}
		// Idempotent second disable.
		if _, err := noTokenSvc.SetDomainEnabled(ctx, "actor", "project", testStaleZoneId, false); err != nil {
			t.Fatalf("second disable err=%v", err)
		}
	})

	t.Run("record operations reject non-whitelisted zone before provider calls", func(t *testing.T) {
		provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Type: "A", Content: "192.0.2.1"}}
		svc := New(projectStub{member: true}, &gatewayStub{}, &configStoreStub{token: "secret"}, newZoneStoreStub("project"), provider)

		if _, err := svc.ListRecords(ctx, "actor", "project", testZoneId, nil, "", 1, 20); apperror.Classify(err).Code != "dns_zone_not_enabled" {
			t.Fatalf("ListRecords err=%v", err)
		}
		if _, err := svc.CreateRecord(ctx, "actor", "project", testZoneId, dnsdto.CreateRecordInput{
			Name: "a", Type: "A", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 1},
		}); apperror.Classify(err).Code != "dns_zone_not_enabled" {
			t.Fatalf("CreateRecord err=%v", err)
		}
		if _, err := svc.UpdateRecord(ctx, "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 1}); apperror.Classify(err).Code != "dns_zone_not_enabled" {
			t.Fatalf("UpdateRecord err=%v", err)
		}
		if err := svc.DeleteRecord(ctx, "actor", "project", testZoneId, testRecordId); apperror.Classify(err).Code != "dns_zone_not_enabled" {
			t.Fatalf("DeleteRecord err=%v", err)
		}
		if provider.calls != 0 {
			t.Fatalf("provider must not be called for disabled zone, calls=%d", provider.calls)
		}
	})
}

func TestDNSConfigLifecycleAndGatewayGuard(t *testing.T) {
	ctx := t.Context()
	gateway := &gatewayStub{acmeProfile: "dns"}
	configs := &configStoreStub{}
	svc := New(projectStub{member: true}, gateway, configs, newZoneStoreStub("project"), &providerStub{})

	// Outsider is rejected before reading config.
	outsiderSvc := New(projectStub{member: false}, gateway, configs, newZoneStoreStub("project"), &providerStub{})
	if _, err := outsiderSvc.GetConfig(ctx, "outsider", "project"); !apperror.IsKind(err, apperror.KindForbidden) || configs.calls != 0 {
		t.Fatalf("outsider GetConfig err=%v calls=%d", err, configs.calls)
	}
	if _, err := outsiderSvc.UpdateToken(ctx, "outsider", "project", "tok"); !apperror.IsKind(err, apperror.KindForbidden) || configs.upsertCalls != 0 {
		t.Fatalf("outsider UpdateToken err=%v calls=%d", err, configs.upsertCalls)
	}
	if _, err := outsiderSvc.ClearToken(ctx, "outsider", "project"); !apperror.IsKind(err, apperror.KindForbidden) || configs.deleteCalls != 0 {
		t.Fatalf("outsider ClearToken err=%v calls=%d", err, configs.deleteCalls)
	}

	// Initially unconfigured, reports GatewayUsesDNS01.
	initial, err := svc.GetConfig(ctx, "actor", "project")
	if err != nil || initial.Configured || initial.ApiToken != "" || initial.Provider != "cloudflare" || !initial.GatewayUsesDNS01 {
		t.Fatalf("initial config = %+v err=%v", initial, err)
	}

	// Token validation rejects blank, newline, and oversized inputs.
	for _, bad := range []string{"", "   ", "abc\ndef", "abc\rdef", strings.Repeat("a", maxAPITokenLen+1)} {
		if _, err := svc.UpdateToken(ctx, "actor", "project", bad); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error for bad token len=%d, got %v", len(bad), err)
		}
	}

	// Saving valid trimmed token succeeds and returns GatewayUsesDNS01=true and the stored token.
	saved, err := svc.UpdateToken(ctx, "actor", "project", "  cf-token-ok  ")
	if err != nil || !saved.Configured || saved.ApiToken != "cf-token-ok" || !saved.GatewayUsesDNS01 || saved.UpdatedAt.IsZero() || configs.token != "cf-token-ok" {
		t.Fatalf("saved config = %+v token=%q err=%v", saved, configs.token, err)
	}

	// Clearing while gateway uses dns or http-dns returns conflict dns_token_in_use_by_gateway.
	for _, profile := range []string{"dns", "http-dns"} {
		gateway.acmeProfile = profile
		if _, err := svc.ClearToken(ctx, "actor", "project"); apperror.Classify(err).Code != "dns_token_in_use_by_gateway" {
			t.Fatalf("profile=%s ClearToken err=%v, want dns_token_in_use_by_gateway", profile, err)
		}
	}
	if configs.deleteCalls != 0 {
		t.Fatalf("DeleteDNSConfig must not be called while gateway uses DNS-01")
	}

	// Switching gateway away from DNS-01 allows clearing idempotently.
	gateway.acmeProfile = "http"
	cleared, err := svc.ClearToken(ctx, "actor", "project")
	if err != nil || cleared.Configured || cleared.ApiToken != "" || cleared.GatewayUsesDNS01 || configs.deleteCalls != 1 {
		t.Fatalf("cleared config = %+v deleteCalls=%d err=%v", cleared, configs.deleteCalls, err)
	}
	if _, err := svc.ClearToken(ctx, "actor", "project"); err != nil || configs.deleteCalls != 2 {
		t.Fatalf("idempotent second clear deleteCalls=%d err=%v", configs.deleteCalls, err)
	}

	// Missing gateway config is treated as not using DNS-01.
	gateway.err = repository.ErrNotFound
	status, err := svc.GetConfig(ctx, "actor", "project")
	if err != nil || status.GatewayUsesDNS01 {
		t.Fatalf("missing gateway GetConfig = %+v err=%v", status, err)
	}
}
