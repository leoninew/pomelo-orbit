package dnssvc

import (
	"context"
	"testing"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnsport "github.com/leoninew/pomelo-orbit/internal/application/dns/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testZoneId = "11111111111111111111111111111111"
const testRecordId = "22222222222222222222222222222222"

type projectStub struct{ member bool }

func (p projectStub) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project"}, nil
}
func (p projectStub) IsProjectMember(context.Context, string, string) (bool, error) {
	return p.member, nil
}

type gatewayStub struct {
	calls int
	token string
}

func (g *gatewayStub) GatewayConfigByProject(_ context.Context, projectId string) (model.GatewayConfig, error) {
	g.calls++
	return model.GatewayConfig{ApplicationId: projectId, DNSApiToken: g.token}, nil
}

type providerStub struct {
	dnsport.Provider
	calls      int
	token      string
	zoneId     string
	recordType string
	recordId   string
	current    dnsdto.Record
	input      dnsdto.UpdateRecordInput
	readErr    error
}

func (p *providerStub) ListZones(_ context.Context, token string) ([]dnsdto.Zone, error) {
	p.calls++
	p.token = token
	return []dnsdto.Zone{{Id: testZoneId, Name: "example.test"}}, nil
}
func (p *providerStub) ListRecords(_ context.Context, token, zoneId, recordType, search string, page, perPage int) (repository.Page[dnsdto.Record], error) {
	p.calls++
	p.token = token
	p.zoneId = zoneId
	p.recordType = recordType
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
	gateway := &gatewayStub{token: "secret"}
	provider := &providerStub{}
	svc := New(projectStub{}, gateway, provider)
	_, err := svc.ListZones(context.Background(), "outsider", "project")
	if !apperror.IsKind(err, apperror.KindForbidden) || gateway.calls != 0 || provider.calls != 0 {
		t.Fatalf("err=%v gateway calls=%d provider calls=%d", err, gateway.calls, provider.calls)
	}
}

func TestDNSReportsMissingToken(t *testing.T) {
	provider := &providerStub{}
	svc := New(projectStub{member: true}, &gatewayStub{}, provider)
	_, err := svc.ListZones(context.Background(), "actor", "project")
	if got := apperror.Classify(err); got.Code != "dns_not_configured" || provider.calls != 0 {
		t.Fatalf("error=%#v provider calls=%d", got, provider.calls)
	}
}

func TestDNSListsZonesAndARecordsWithEnvironmentToken(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Type: "A", Content: "192.0.2.1"}}
	svc := New(projectStub{member: true}, &gatewayStub{token: " environment-token "}, provider)
	zones, err := svc.ListZones(context.Background(), "actor", "project")
	if err != nil || len(zones) != 1 || zones[0].Id != testZoneId {
		t.Fatalf("zones=%#v err=%v", zones, err)
	}
	records, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, "A", "", 2, 10)
	if err != nil || records.Page != 2 || records.PerPage != 10 || records.Total != 1 || len(records.Items) != 1 || provider.token != "environment-token" || provider.zoneId != testZoneId || provider.recordType != "A" {
		t.Fatalf("records=%#v token=%q zone=%q type=%q err=%v", records, provider.token, provider.zoneId, provider.recordType, err)
	}
	allRecords, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, "", "", 1, 20)
	if err != nil || len(allRecords.Items) != 1 || provider.recordType != "" {
		t.Fatalf("allRecords=%#v type=%q err=%v", allRecords, provider.recordType, err)
	}
	if _, err := svc.ListRecords(context.Background(), "actor", "project", testZoneId, "TXT", "", 1, 20); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("expected validation error for unsupported filter type, got %v", err)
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
			svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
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
			svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
			_, err := svc.UpdateRecord(context.Background(), "actor", "project", testZoneId, testRecordId, dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300})
			if !apperror.IsKind(err, apperror.KindValidation) || provider.calls != 1 {
				t.Fatalf("err=%v calls=%d", err, provider.calls)
			}
		})
	}
}

func TestDNSUpdatesAddressAndNormalizesProxiedTTL(t *testing.T) {
	provider := &providerStub{current: dnsdto.Record{Id: testRecordId, Name: "api.example.test", Type: "A", Proxiable: true}}
	svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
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
	denied := New(projectStub{}, &gatewayStub{token: "secret"}, provider)
	if _, err := denied.CreateRecord(context.Background(), "outsider", "project", testZoneId, input); !apperror.IsKind(err, apperror.KindForbidden) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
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
	denied := New(projectStub{}, &gatewayStub{token: "secret"}, provider)
	if err := denied.DeleteRecord(context.Background(), "outsider", "project", testZoneId, testRecordId); !apperror.IsKind(err, apperror.KindForbidden) || provider.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.calls)
	}
	svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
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
	svc := New(projectStub{member: true}, &gatewayStub{token: "secret"}, provider)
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
