package dto

import (
	"reflect"
	"strings"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestEncodeDecodePreservesStableHostIdentitySnapshot(t *testing.T) {
	revision, status := int64(9), model.EnvironmentProbeStatusSucceeded
	environment := environmentdto.TargetDefinition{
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: revision,
		Accesses: []environmentdto.AccessDefinition{{
			Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 4,
			LastProbeRevision: &revision, LastProbeStatus: &status,
			SSH: &environmentdto.SSHDefinition{
				Host: "host", Port: 22, Username: "orbit", CredentialRevision: 3,
				HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable, HostKeyFingerprint: "SHA256:stable",
			},
		}},
	}
	document, err := Encode(Package{Format: Format, Version: FormatVersion, Environment: environment})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(document), `"host_identity_policy":"stable"`) {
		t.Fatalf("missing wire policy: %s", document)
	}
	decoded, err := Decode(document)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Version != 3 || !reflect.DeepEqual(decoded.Environment, environment) {
		t.Fatalf("snapshot changed during handover: %+v", decoded)
	}
}

func TestEncodeDecodeKeepsInternalReferencesWithoutProjectOwnership(t *testing.T) {
	projectId := "source-project"
	serviceId := "source-service"
	empty := ""
	item := Package{
		Format:  Format,
		Version: FormatVersion,
		Project: projectdto.ProjectDefinition{Name: "Source", Code: "source", IsActive: true},
		Services: []servicedto.ServiceDefinition{{
			Service: model.Service{
				Id: "source-service", ProjectId: projectId, ApplicationId: "source-application",
				VersionId: "source-version", Code: "web", Status: "running",
			},
			Components: []model.ServiceComponent{{
				Id: "source-service-component", ServiceId: serviceId,
				SourceVersionComponentId: "source-version-component", ComponentName: "web",
				User: &empty, GroupAdd: []string{},
			}},
		}},
		Routes: []routedto.RouteDefinitionInput{{Route: model.Route{
			Id: "source-route", ProjectId: &projectId, ServiceId: &serviceId, Name: "web",
		}}},
	}

	document, err := Encode(item)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(document), "project_id") || strings.Contains(string(document), `"id":"source-project"`) {
		t.Fatalf("handover document retained source Project identity: %s", document)
	}

	decoded, err := Decode(document)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Services[0].Service.Id != "source-service" || decoded.Services[0].Service.ProjectId != "" {
		t.Fatalf("unexpected decoded Service: %+v", decoded.Services[0].Service)
	}
	if decoded.Services[0].Components[0].SourceVersionComponentId != "source-version-component" {
		t.Fatalf("source Component reference was not preserved: %+v", decoded.Services[0].Components[0])
	}
	component := decoded.Services[0].Components[0]
	if component.User == nil || *component.User != "" || component.GroupAdd == nil || len(component.GroupAdd) != 0 {
		t.Fatal("handover lost explicit image-default identity")
	}
	if decoded.Routes[0].Route.ServiceId == nil || *decoded.Routes[0].Route.ServiceId != serviceId || decoded.Routes[0].Route.ProjectId != nil {
		t.Fatalf("unexpected decoded Route: %+v", decoded.Routes[0].Route)
	}
}

func TestDecodeRejectsProjectOwnershipAndUnknownFields(t *testing.T) {
	for _, document := range []string{
		`{"format":"pomelo-orbit/project-handover","version":1,"project":{"id":"source","name":"Source","code":"source","is_active":true}}`,
		`{"format":"pomelo-orbit/project-handover","version":1,"project":{"name":"Source","code":"source","is_active":true},"services":[{"service":{"project_id":"source"}}]}`,
		`{"format":"pomelo-orbit/project-handover","version":1,"project":{"name":"Source","code":"source","is_active":true},"unexpected":true}`,
	} {
		if _, err := Decode([]byte(document)); err == nil {
			t.Fatalf("expected Decode to reject %s", document)
		}
	}
}

func TestEncodeDecodeOmitsGatewayRuntimeNetworkName(t *testing.T) {
	document, err := Encode(Package{
		Format:  Format,
		Version: FormatVersion,
		Gateway: &gatewaydto.GatewayDefinition{Config: model.GatewayConfig{
			NetworkName:    "traefik",
			RestApiHostUrl: model.GatewayRestApiHostUrl,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(document), "network_name") || strings.Contains(string(document), "networkName") {
		t.Fatalf("handover document retained runtime network name: %s", document)
	}

	decoded, err := Decode(document)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Gateway == nil || decoded.Gateway.Config.RestApiHostUrl != model.GatewayRestApiHostUrl {
		t.Fatalf("gateway host endpoint = %+v", decoded.Gateway)
	}
}
