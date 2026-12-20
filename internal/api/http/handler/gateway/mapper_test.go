package gatewayhandler

import (
	"testing"
	"time"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewayv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/gateway"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestGatewayUpdateInputMapsOptionalFields(t *testing.T) {
	empty := gatewayUpdateInput(&gatewayv1.GatewayUpdateReq{})
	if empty.Name != nil || empty.RestApiUrl != nil || empty.RestReadyTimeoutSeconds != nil || empty.TLSMode != nil {
		t.Fatalf("empty update input = %+v, want all nil pointers", empty)
	}

	name := "Traefik Edge"
	restURL := "http://traefik:8080"
	hostURL := "http://127.0.0.1:8080"
	timeout := int32(45)
	internalDomain := "corp.test"
	externalDomain := "edge.test"
	entrypoint := "websecure"
	tlsMode := "letsencrypt"
	acmeProfile := "http-dns"
	acmeEmail := "ops@edge.test"
	token := "cf_secret"

	mapped := gatewayUpdateInput(&gatewayv1.GatewayUpdateReq{
		Name:                    &name,
		RestApiUrl:              &restURL,
		RestApiHostUrl:          &hostURL,
		RestReadyTimeoutSeconds: &timeout,
		InternalDomain:          &internalDomain,
		ExternalDomain:          &externalDomain,
		DefaultEntrypoint:       &entrypoint,
		TlsMode:                 &tlsMode,
		AcmeProfile:             &acmeProfile,
		AcmeEmail:               &acmeEmail,
		DnsApiToken:             &token,
	})
	if mapped.Name != &name || mapped.RestApiUrl != &restURL || mapped.RestApiHostUrl != &hostURL {
		t.Fatalf("mapped URLs/name = %+v", mapped)
	}
	if mapped.RestReadyTimeoutSeconds == nil || *mapped.RestReadyTimeoutSeconds != 45 {
		t.Fatalf("mapped timeout = %v, want 45", mapped.RestReadyTimeoutSeconds)
	}
	if mapped.InternalDomain != &internalDomain || mapped.ExternalDomain != &externalDomain || mapped.DefaultEntrypoint != &entrypoint ||
		mapped.TLSMode != &tlsMode || mapped.AcmeProfile != &acmeProfile || mapped.AcmeEmail != &acmeEmail || mapped.DNSApiToken != &token {
		t.Fatalf("mapped policy/certificate fields = %+v", mapped)
	}
}

func TestGatewayResponseMapsFullAndMinimalViews(t *testing.T) {
	projectId := "project-1"
	createdAt := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	configUpdatedAt := createdAt.Add(2 * time.Minute)

	full := gatewaydto.GatewayView{
		Application: model.Application{
			Id:        "gw-1",
			ProjectId: &projectId,
			Code:      "traefik",
			Name:      "Traefik",
			Kind:      "gateway",
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		},
		Config: model.GatewayConfig{
			ApplicationId:           "gw-1",
			RestApiUrl:              "http://traefik:8080",
			RestApiHostUrl:          "http://127.0.0.1:8080",
			RestReadyTimeoutSeconds: 30,
			InternalDomain:          "example.test",
			ExternalDomain:          "public.test",
			DefaultEntrypoint:       "websecure",
			TLSMode:                 "tls",
			AcmeProfile:             "dns",
			AcmeEmail:               "ops@example.test",
			DNSApiToken:             "secret-token",
			VersionBindings: []model.GatewayVersionBinding{
				{Profile: "base", VersionId: "ver-base"},
				{Profile: "dns", VersionId: "ver-dns"},
			},
			UpdatedAt: configUpdatedAt,
		},
		Service: &model.Service{
			Id:                      "svc-1",
			Code:                    "traefik-default",
			Status:                  "running",
			DeploymentDirectory:     "/srv/deploy",
			DirectoryTargetRevision: 2,
			RuntimeDirectory:        "/srv/runtime",
			RuntimeTargetRevision:   3,
		},
		ActiveDeployment: true,
		Exposures: []gatewaydto.GatewayExposureItem{{
			ApplicationId:   "app-1",
			ApplicationCode: "api",
			ComponentName:   "web",
			Protocol:        "http",
			Access:          "public",
			ContainerPort:   8080,
			ListenPort:      8080,
			PublicHost:      "web.api-main.example.test",
			InternalDns:     "api-web",
			ClientHint:      "https://web.api-main.example.test",
		}},
	}
	minimal := gatewaydto.GatewayView{
		Application: model.Application{Id: "gw-2", Code: "traefik-2", Name: "Traefik 2", Kind: "gateway"},
	}

	responses := gatewayResponses([]gatewaydto.GatewayView{full, minimal})
	if len(responses) != 2 {
		t.Fatalf("gatewayResponses len = %d, want 2", len(responses))
	}
	gotFull := &responses[0]
	if gotFull.Id != "gw-1" || gotFull.ProjectId != projectId || gotFull.ServiceId != "svc-1" || gotFull.ServiceCode != "traefik-default" ||
		gotFull.ServiceStatus != "running" || !gotFull.ActiveDeployment || gotFull.RestReadyTimeoutSeconds != 30 {
		t.Fatalf("full GatewayResp = %v", gotFull)
	}
	if gotFull.DeploymentDirectory != "/srv/deploy" || gotFull.DirectoryTargetRevision != 2 || gotFull.RuntimeDirectory != "/srv/runtime" || gotFull.RuntimeTargetRevision != 3 {
		t.Fatalf("full GatewayResp directories = %v", gotFull)
	}
	if !gotFull.HasDnsApiToken {
		t.Fatalf("full GatewayResp HasDnsApiToken = false, want true")
	}
	if len(gotFull.VersionBindings) != 2 || gotFull.VersionBindings[1].Profile != "dns" || gotFull.VersionBindings[1].VersionId != "ver-dns" {
		t.Fatalf("full GatewayResp bindings = %+v", gotFull.VersionBindings)
	}
	if len(gotFull.Exposures) != 1 || gotFull.Exposures[0].PublicHost != "web.api-main.example.test" || gotFull.Exposures[0].ContainerPort != 8080 {
		t.Fatalf("full GatewayResp exposures = %+v", gotFull.Exposures)
	}

	gotMinimal := &responses[1]
	if gotMinimal.ProjectId != "" || gotMinimal.ServiceId != "" || gotMinimal.HasDnsApiToken || len(gotMinimal.Exposures) != 0 || len(gotMinimal.VersionBindings) != 0 {
		t.Fatalf("minimal GatewayResp = %v", gotMinimal)
	}
}
