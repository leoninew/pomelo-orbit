package handoversvc

import (
	"context"
	"reflect"
	"strings"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestImportNewCreatesProjectWithSubmittedIdentity(t *testing.T) {
	calls := []string{}
	created := projectdto.ProjectDefinition{}
	service := newTestServiceWithProject(&calls, &testProjectDomain{calls: &calls, created: &created})

	project, err := service.Import(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over", OverrideEnvironment: true, Package: testPackage(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if project.Id != "new-project" {
		t.Fatalf("unexpected imported Project: %+v", project)
	}
	if created.Name != "Taken Over" || created.Code != "taken-over" || !created.IsActive {
		t.Fatalf("created Project identity = %+v", created)
	}
	want := []string{"project.create", "environment.handover.save"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestImportDocumentReportsSafeDecodeError(t *testing.T) {
	service := newTestService(&[]string{})

	_, err := service.ImportDocument(
		context.Background(),
		"operator",
		handoverdto.ImportInput{Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over"},
		[]byte(`{"unexpected":true}`),
	)
	if err == nil {
		t.Fatal("ImportDocument() error = nil")
	}
	if got, want := apperror.Classify(err).Message, "Handover package contains unsupported or invalid fields"; got != want {
		t.Fatalf("error message = %q, want %q", got, want)
	}
}

func TestImportRejectsPreviousPackageVersionBeforeWriting(t *testing.T) {
	calls := []string{}
	item := testPackage()
	item.Version = 2
	_, err := newTestService(&calls).Import(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over", Package: item,
	})
	if !apperror.IsKind(err, apperror.KindValidation) || apperror.Classify(err).Message != "Unsupported handover package version" || len(calls) != 0 {
		t.Fatalf("old package import: err=%v calls=%v", err, calls)
	}
}

func TestImportReplaceKeepsTargetProjectIdentity(t *testing.T) {
	calls := []string{}
	service := newTestService(&calls)

	project, err := service.Import(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeReplace, TargetProjectId: "target-project", OverrideEnvironment: true, Package: testPackage(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if project.Id != "target-project" {
		t.Fatalf("unexpected imported Project: %+v", project)
	}
	want := []string{
		"project.load",
		"pipeline.references",
		"pipeline-run.references",
		"gateway.list",
		"route.list",
		"service.list",
		"application.list",
		"deployment.clear",
		"environment.handover.save",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestExportRejectsRouteReferencingServiceOutsidePackage(t *testing.T) {
	calls := []string{}
	applicationId, versionId, serviceId := "source-application", "source-version", "source-service"
	missingServiceId := "removed-service"
	application := &testApplicationDomain{
		calls: &calls,
		items: []model.Application{{Id: applicationId}},
		definitions: map[string]applicationdto.ApplicationDefinition{
			applicationId: {
				Application: model.Application{Id: applicationId},
				Versions:    []applicationdto.VersionDefinition{{Version: model.Version{Id: versionId}}},
			},
		},
	}
	serviceDomain := &testServiceDomain{
		calls: &calls,
		items: repository.Page[servicedto.ServiceView]{Items: []servicedto.ServiceView{{
			Service: model.Service{Id: serviceId},
		}}},
		definitions: map[string]servicedto.ServiceDefinition{
			serviceId: {Service: model.Service{Id: serviceId, ApplicationId: applicationId, VersionId: versionId}},
		},
	}
	routeDomain := &testRouteDomain{
		calls: &calls,
		items: []model.Route{
			{Id: "custom-route"},
			{Id: "valid-route", ServiceId: &serviceId},
			{Id: "stale-route", Name: "stale-route", ServiceId: &missingServiceId},
		},
	}
	service := New(
		&testProjectDomain{calls: &calls},
		&testEnvironmentDomain{calls: &calls},
		application,
		serviceDomain,
		routeDomain,
		&testGatewayDomain{calls: &calls},
		&testPipelineDomain{calls: &calls},
		&testPipelineRunDomain{calls: &calls},
		&testDeploymentDomain{calls: &calls},
		testHandoverSecretKey,
	)

	_, err := service.Export(context.Background(), "operator", "source-project")
	if err == nil || apperror.Classify(err).Message != "Route stale-route references a Service that is unavailable for export" {
		t.Fatalf("Export() error = %v", err)
	}
}

func TestExportRejectsDNS01RouteUnsupportedByGatewayPackage(t *testing.T) {
	calls := []string{}
	gatewayApplicationId, gatewayServiceId := "gateway-application", "gateway-service"
	routeDomain := &testRouteDomain{calls: &calls, items: []model.Route{
		{Id: "custom-route"},
		{Id: "unsupported-dns-route", Name: "unsupported-dns-route", ServiceId: &gatewayServiceId, CertType: "letsencrypt", AcmeChallenge: "dns"},
	}}
	gatewayDomain := &testGatewayDomain{
		calls: &calls,
		items: repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{{
			Application: model.Application{Id: gatewayApplicationId},
		}}},
		definition: gatewaydto.GatewayDefinition{
			Application:    applicationdto.ApplicationDefinition{Application: model.Application{Id: gatewayApplicationId}},
			RuntimeService: servicedto.ServiceDefinition{Service: model.Service{Id: gatewayServiceId}},
		},
	}
	service := New(
		&testProjectDomain{calls: &calls},
		&testEnvironmentDomain{calls: &calls},
		&testApplicationDomain{calls: &calls},
		&testServiceDomain{calls: &calls},
		routeDomain,
		gatewayDomain,
		&testPipelineDomain{calls: &calls},
		&testPipelineRunDomain{calls: &calls},
		&testDeploymentDomain{calls: &calls},
		testHandoverSecretKey,
	)

	_, err := service.Export(context.Background(), "operator", "source-project")
	if err == nil || apperror.Classify(err).Message != "Route unsupported-dns-route requires the Gateway dns or http-dns ACME profile" {
		t.Fatalf("Export() error = %v", err)
	}
}

func TestRestoreProjectConfigurationCreatesGatewayBeforeRoutes(t *testing.T) {
	calls := []string{}
	service := newTestService(&calls)
	applicationId, versionId, serviceId := "source-application", "source-version", "source-service"
	item := testPackage()
	item.Applications = []applicationdto.ApplicationDefinition{{
		Application: model.Application{Id: applicationId},
		Versions:    []applicationdto.VersionDefinition{{Version: model.Version{Id: versionId}}},
	}}
	item.Services = []servicedto.ServiceDefinition{{
		Service: model.Service{Id: serviceId, ApplicationId: applicationId, VersionId: versionId},
	}}
	item.Gateway = &gatewaydto.GatewayDefinition{}
	item.Routes = []routedto.RouteDefinitionInput{{Route: model.Route{ServiceId: &serviceId}}}

	if _, err := service.restoreProjectConfiguration(context.Background(), "operator", model.Project{Id: "target-project"}, item); err != nil {
		t.Fatal(err)
	}
	want := []string{"application.create", "service.create", "gateway.create", "route.create"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestRestoreProjectConfigurationRemapsGatewayRouteService(t *testing.T) {
	calls := []string{}
	gatewayServiceId := "source-gateway-service"
	targetGatewayServiceId := "target-gateway-service"
	routeDomain := &testRouteDomain{calls: &calls}
	gatewayDomain := &testGatewayDomain{
		calls: &calls,
		created: gatewaydto.GatewayDefinition{RuntimeService: servicedto.ServiceDefinition{
			Service: model.Service{Id: targetGatewayServiceId},
		}},
	}
	service := New(
		&testProjectDomain{calls: &calls},
		&testEnvironmentDomain{calls: &calls},
		&testApplicationDomain{calls: &calls},
		&testServiceDomain{calls: &calls},
		routeDomain,
		gatewayDomain,
		&testPipelineDomain{calls: &calls},
		&testPipelineRunDomain{calls: &calls},
		&testDeploymentDomain{calls: &calls},
		testHandoverSecretKey,
	)
	item := testPackage()
	item.Gateway = &gatewaydto.GatewayDefinition{RuntimeService: servicedto.ServiceDefinition{
		Service: model.Service{Id: gatewayServiceId},
	}}
	item.Routes = []routedto.RouteDefinitionInput{{Route: model.Route{ServiceId: &gatewayServiceId}}}

	if _, err := service.restoreProjectConfiguration(context.Background(), "operator", model.Project{Id: "target-project"}, item); err != nil {
		t.Fatal(err)
	}
	if len(routeDomain.created) != 1 || routeDomain.created[0].Route.ServiceId == nil || *routeDomain.created[0].Route.ServiceId != targetGatewayServiceId {
		t.Fatalf("Gateway Route ServiceId = %+v, want %q", routeDomain.created, targetGatewayServiceId)
	}
}

func TestRemapDefinitionsPreserveServiceAndRouteState(t *testing.T) {
	projectId := "source-project"
	serviceId := "source-service"
	service := servicedto.ServiceDefinition{Service: model.Service{
		Id: serviceId, ProjectId: projectId, ApplicationId: "source-application", VersionId: "source-version", Status: "running",
	}, Components: []model.ServiceComponent{{
		Id: "source-component", ServiceId: serviceId, SourceVersionComponentId: "source-version-component",
	}}}
	maps := packageIdMaps{
		applications: map[string]string{"source-application": "target-application"},
		versions:     map[string]string{"source-version": "target-version"},
		components:   map[string]string{"source-version-component": "target-version-component"},
		services:     map[string]string{serviceId: "target-service"},
	}

	remappedService := remapServiceDefinition(service, maps)
	if remappedService.Service.Id != "" || remappedService.Service.ProjectId != "" || remappedService.Service.Status != "running" {
		t.Fatalf("Service was not normalized for import: %+v", remappedService.Service)
	}
	if remappedService.Components[0].Id != "" || remappedService.Components[0].ServiceId != "" || remappedService.Components[0].SourceVersionComponentId != "target-version-component" {
		t.Fatalf("Service Component was not remapped: %+v", remappedService.Components[0])
	}
	if service.Components[0].Id != "source-component" || service.Components[0].ServiceId != serviceId || service.Components[0].SourceVersionComponentId != "source-version-component" {
		t.Fatalf("remapServiceDefinition mutated caller slice in place: %+v", service.Components[0])
	}

	route := routedto.RouteDefinitionInput{Route: model.Route{Id: "source-route", ProjectId: &projectId, ServiceId: &serviceId, Enabled: true}}
	remappedRoute := remapRouteDefinition(route, maps)
	if remappedRoute.Route.Id != "" || remappedRoute.Route.ProjectId != nil || !remappedRoute.Route.Enabled || remappedRoute.Route.ServiceId == nil || *remappedRoute.Route.ServiceId != "target-service" {
		t.Fatalf("Route was not normalized for import: %+v", remappedRoute.Route)
	}
	emptyServiceId := ""
	remappedEmptyRoute := remapRouteDefinition(routedto.RouteDefinitionInput{Route: model.Route{Id: "r-empty", ServiceId: &emptyServiceId}}, maps)
	if remappedEmptyRoute.Route.ServiceId != nil {
		t.Fatalf("empty ServiceId must be normalized to nil, got %q", *remappedEmptyRoute.Route.ServiceId)
	}
}

func testPackage() handoverdto.Package {
	return handoverdto.Package{
		Format:  handoverdto.Format,
		Version: handoverdto.FormatVersion,
		Project: projectdto.ProjectDefinition{Name: "Source", Code: "source", IsActive: true},
		Environment: environmentdto.TargetDefinition{
			Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: 1,
			Accesses: []environmentdto.AccessDefinition{{Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}},
		},
		Applications: []applicationdto.ApplicationDefinition{},
		Services:     []servicedto.ServiceDefinition{},
		Routes:       []routedto.RouteDefinitionInput{},
	}
}

func newTestService(calls *[]string) Service {
	return newTestServiceWithProject(calls, &testProjectDomain{calls: calls})
}

func newTestServiceWithProject(calls *[]string, project *testProjectDomain) Service {
	return New(
		project,
		&testEnvironmentDomain{calls: calls},
		&testApplicationDomain{calls: calls},
		&testServiceDomain{calls: calls},
		&testRouteDomain{calls: calls},
		&testGatewayDomain{calls: calls},
		&testPipelineDomain{calls: calls},
		&testPipelineRunDomain{calls: calls},
		&testDeploymentDomain{calls: calls},
		testHandoverSecretKey,
	)
}

func newTestServiceWithEnvironment(calls *[]string, environment *testEnvironmentDomain) Service {
	return New(
		&testProjectDomain{calls: calls},
		environment,
		&testApplicationDomain{calls: calls},
		&testServiceDomain{calls: calls},
		&testRouteDomain{calls: calls},
		&testGatewayDomain{calls: calls},
		&testPipelineDomain{calls: calls},
		&testPipelineRunDomain{calls: calls},
		&testDeploymentDomain{calls: calls},
		testHandoverSecretKey,
	)
}

const testHandoverSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestImportDocumentDecryptsEnvironmentCredentialWithSystemKey(t *testing.T) {
	assertImportDocumentDecryptsCredential(t, "", testHandoverSecretKey)
}

func TestImportDocumentDecryptsEnvironmentCredentialWithCustomKey(t *testing.T) {
	customKey := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB="
	assertImportDocumentDecryptsCredential(t, customKey, customKey)
}

func TestImportDocumentRejectsInvalidEnvironmentCredentialKey(t *testing.T) {
	calls := []string{}
	environment := &testEnvironmentDomain{calls: &calls}
	service := newTestServiceWithEnvironment(&calls, environment)
	item := testPackage()
	encrypted, err := security.EncryptString(testHandoverSecretKey, "PRIVATE KEY")
	if err != nil {
		t.Fatal(err)
	}
	item.Environment.Accesses = []environmentdto.AccessDefinition{{
		Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		Credential: &environmentdto.SSHCredentialDefinition{EncryptedPrivateKey: encrypted},
	}}
	document, err := handoverdto.Encode(item)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.ImportDocument(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over", DecryptionKey: "invalid", OverrideEnvironment: true,
	}, document)
	if err == nil || !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("ImportDocument() error = %v, want validation error", err)
	}
	if len(calls) != 0 || environment.saved != nil {
		t.Fatalf("ImportDocument() continued after decryption failure: %v", calls)
	}
}

func assertImportDocumentDecryptsCredential(t *testing.T, decryptionKey string, encryptionKey string) {
	t.Helper()
	calls := []string{}
	environment := &testEnvironmentDomain{calls: &calls}
	service := newTestServiceWithEnvironment(&calls, environment)
	item := testPackage()
	item.Environment.TargetRevision = 9
	encrypted, err := security.EncryptString(encryptionKey, "PRIVATE KEY")
	if err != nil {
		t.Fatal(err)
	}
	item.Environment.Accesses = []environmentdto.AccessDefinition{{
		Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 4,
		SSH: &environmentdto.SSHDefinition{
			HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable, HostKeyFingerprint: "SHA256:stable", CredentialRevision: 3,
		},
		Credential: &environmentdto.SSHCredentialDefinition{EncryptedPrivateKey: encrypted},
	}}
	document, err := handoverdto.Encode(item)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.ImportDocument(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over", DecryptionKey: decryptionKey, OverrideEnvironment: true,
	}, document)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) < 2 || calls[1] != "environment.handover.save" {
		t.Fatalf("ImportDocument() calls = %v, want environment save", calls)
	}
	if environment.saved == nil || len(environment.saved.Accesses) != 1 || environment.saved.Accesses[0].Credential == nil || environment.saved.Accesses[0].Credential.PrivateKey != "PRIVATE KEY" || environment.saved.Accesses[0].Credential.EncryptedPrivateKey != "" {
		t.Fatalf("saved environment credential = %+v", environment.saved)
	}
	if !reflect.DeepEqual(environment.saved.Accesses[0].SSH, item.Environment.Accesses[0].SSH) || environment.saved.TargetRevision != item.Environment.TargetRevision {
		t.Fatalf("handover changed host identity: %+v", environment.saved)
	}
}

func TestEncryptPackagePrivateKeyRemovesPlaintext(t *testing.T) {
	item := testPackage()
	item.Environment.Accesses = []environmentdto.AccessDefinition{{
		Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		Credential: &environmentdto.SSHCredentialDefinition{PrivateKey: "PRIVATE KEY"},
	}}
	if err := encryptPackagePrivateKey(testHandoverSecretKey, &item); err != nil {
		t.Fatal(err)
	}
	credential := item.Environment.Accesses[0].Credential
	if credential.PrivateKey != "" || credential.EncryptedPrivateKey == "" {
		t.Fatalf("encrypted package credential = %+v", credential)
	}
	plain, err := security.DecryptString(testHandoverSecretKey, credential.EncryptedPrivateKey)
	if err != nil || plain != "PRIVATE KEY" {
		t.Fatalf("encrypted package credential decrypted = %q, %v", plain, err)
	}
}

func TestHandoverEncryptsAndUnconditionallyDecryptsDNSAndRouteSecrets(t *testing.T) {
	const (
		dnsToken = "cf-handover-dns-secret"
		certKey  = "-----BEGIN PRIVATE KEY-----\nhandover-route-key\n-----END PRIVATE KEY-----"
		zoneId   = "11111111111111111111111111111111"
	)
	certKeyCopy := certKey
	calls := []string{}
	projectDomain := &testProjectDomain{calls: &calls, created: &projectdto.ProjectDefinition{}}
	dnsStore := &testDNSDomain{
		calls: &calls,
		token: dnsToken,
		zones: []model.ProjectDNSZone{{ProjectId: "source-project", ZoneId: zoneId, ZoneName: "example.test"}},
	}
	gatewayDomain := &testGatewayDomain{
		calls: &calls,
		items: repository.Page[gatewaydto.GatewayView]{
			Items: []gatewaydto.GatewayView{{Application: model.Application{Id: "gw-app"}}},
			Total: 1,
		},
		definition: gatewaydto.GatewayDefinition{
			Application: applicationdto.ApplicationDefinition{
				Application: model.Application{Id: "gw-app", Name: "Traefik", Code: "traefik", Kind: "gateway"},
			},
			Config: model.GatewayConfig{ApplicationId: "gw-app", InternalDomain: "internal.test", AcmeProfile: "dns"},
			RuntimeService: servicedto.ServiceDefinition{
				Service: model.Service{Id: "gw-svc", ApplicationId: "gw-app", Code: "traefik-default"},
			},
		},
		created: gatewaydto.GatewayDefinition{
			RuntimeService: servicedto.ServiceDefinition{Service: model.Service{Id: "gw-svc-new"}},
		},
	}
	gwSvcId := "gw-svc"
	routeDomain := &testRouteDomain{
		calls: &calls,
		items: []model.Route{{
			Id: "route-1", Name: "api", Protocol: "http", Domain: "api.test", PathPrefix: "/",
			ServiceId: &gwSvcId, Enabled: true, HTTPSEnabled: true, CertKey: &certKeyCopy, CertType: "custom", AcmeChallenge: "http",
		}},
	}
	service := New(
		projectDomain,
		&testEnvironmentDomain{calls: &calls},
		&testApplicationDomain{calls: &calls},
		&testServiceDomain{calls: &calls},
		routeDomain,
		gatewayDomain,
		&testPipelineDomain{calls: &calls},
		&testPipelineRunDomain{calls: &calls},
		&testDeploymentDomain{calls: &calls},
		testHandoverSecretKey,
	).WithDNSStore(dnsStore).WithTransactionRunner(testTransactionRunner{
		run: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	})

	_, doc, err := service.ExportDocument(context.Background(), "operator", "source-project")
	if err != nil {
		t.Fatalf("ExportDocument() error = %v", err)
	}
	if strings.Contains(string(doc), dnsToken) || strings.Contains(string(doc), "handover-route-key") {
		t.Fatalf("ExportDocument() leaked plaintext secrets: %s", doc)
	}
	if !strings.Contains(string(doc), `"encrypted_api_token"`) || !strings.Contains(string(doc), `"enabled_zones"`) || !strings.Contains(string(doc), `"encrypted_cert_key"`) {
		t.Fatalf("ExportDocument() missing expected dns/route fields: %s", doc)
	}
	if strings.Contains(string(doc), `"encrypted_dns_api_token"`) {
		t.Fatalf("ExportDocument() must not emit legacy gateway encrypted_dns_api_token: %s", doc)
	}

	calls = nil
	if _, err := service.ImportDocument(context.Background(), "operator", handoverdto.ImportInput{
		Mode:                handoverdto.ImportModeNew,
		Name:                "Imported",
		Code:                "imported",
		OverrideEnvironment: false,
	}, doc); err != nil {
		t.Fatalf("ImportDocument() error = %v", err)
	}
	if dnsStore.upserted.ApiToken != dnsToken || dnsStore.upserted.Provider != "cloudflare" {
		t.Fatalf("imported DNS config = %+v", dnsStore.upserted)
	}
	if len(dnsStore.enabled) != 1 || dnsStore.enabled[0].ZoneId != zoneId || dnsStore.enabled[0].ZoneName != "example.test" {
		t.Fatalf("imported DNS zones = %+v", dnsStore.enabled)
	}
	// DNS credentials and whitelist must be restored before Gateway creation.
	dnsIdx := -1
	gwIdx := -1
	for i, call := range calls {
		if call == "dns.config.upsert" && dnsIdx == -1 {
			dnsIdx = i
		}
		if call == "gateway.create" && gwIdx == -1 {
			gwIdx = i
		}
	}
	if dnsIdx == -1 || gwIdx == -1 || dnsIdx > gwIdx {
		t.Fatalf("expected dns.config.upsert before gateway.create, calls=%v", calls)
	}
	if len(routeDomain.created) != 1 || routeDomain.created[0].Route.CertKey == nil || *routeDomain.created[0].Route.CertKey != certKey || routeDomain.created[0].EncryptedCertKey != "" {
		t.Fatalf("imported route secrets = %+v", routeDomain.created)
	}

	// Replace clears old DNS zones and config before restoring.
	calls = nil
	if _, err := service.ImportDocument(context.Background(), "operator", handoverdto.ImportInput{
		Mode:                handoverdto.ImportModeReplace,
		TargetProjectId:     "target-project",
		OverrideEnvironment: false,
	}, doc); err != nil {
		t.Fatalf("ImportDocument(replace) error = %v", err)
	}
	if len(dnsStore.disabled) != 1 || dnsStore.disabled[0] != zoneId || dnsStore.deleted != 1 {
		t.Fatalf("replace did not clear prior DNS state: disabled=%v deleted=%d", dnsStore.disabled, dnsStore.deleted)
	}
}

func TestImportDocumentSkipsEnvironmentAndCredentialWhenNotOverridden(t *testing.T) {
	calls := []string{}
	environment := &testEnvironmentDomain{calls: &calls}
	service := newTestServiceWithEnvironment(&calls, environment)
	item := testPackage()
	item.Environment.Accesses = []environmentdto.AccessDefinition{{
		Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		Credential: &environmentdto.SSHCredentialDefinition{EncryptedPrivateKey: "not-a-valid-token"},
	}}
	document, err := handoverdto.Encode(item)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.ImportDocument(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over",
	}, document)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"project.create"}) {
		t.Fatalf("ImportDocument() calls = %v, want only project creation", calls)
	}
	if environment.saved != nil {
		t.Fatalf("environment was saved despite override disabled: %+v", environment.saved)
	}
}

func TestImportDocumentAuthorizesReplaceBeforeDecryptingAndTrimsKey(t *testing.T) {
	calls := []string{}
	projectDomain := &testProjectDomain{calls: &calls, loadErr: apperror.New(apperror.KindForbidden, "Permission denied")}
	service := newTestServiceWithProject(&calls, projectDomain)
	item := testPackage()
	item.Environment.Accesses = []environmentdto.AccessDefinition{{
		Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		Credential: &environmentdto.SSHCredentialDefinition{EncryptedPrivateKey: "invalid-ciphertext"},
	}}
	document, err := handoverdto.Encode(item)
	if err != nil {
		t.Fatal(err)
	}

	// Unauthorized replace must fail with Forbidden BEFORE attempting credential decryption.
	_, err = service.ImportDocument(context.Background(), "outsider", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeReplace, TargetProjectId: "target-project", OverrideEnvironment: true,
	}, document)
	if !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("unauthorized ImportDocument err = %v, want KindForbidden", err)
	}

	// Whitespace around supplied DecryptionKey must be trimmed.
	customKey := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB="
	assertImportDocumentDecryptsCredential(t, "  "+customKey+"  ", customKey)
}

func TestImportRunsInsideTransactionRunnerAndExportDocumentReturnsProject(t *testing.T) {
	type txKey struct{}
	calls := []string{}
	txCalled := false
	inTxDuringCreate := false
	projectDomain := &testProjectDomain{
		calls: &calls,
		onCreate: func(ctx context.Context) {
			inTxDuringCreate, _ = ctx.Value(txKey{}).(bool)
		},
	}
	runner := testTransactionRunner{run: func(ctx context.Context, fn func(context.Context) error) error {
		txCalled = true
		return fn(context.WithValue(ctx, txKey{}, true))
	}}
	service := newTestServiceWithProject(&calls, projectDomain).WithTransactionRunner(runner)
	if _, err := service.Import(context.Background(), "operator", handoverdto.ImportInput{
		Mode: handoverdto.ImportModeNew, Name: "Taken Over", Code: "taken-over", Package: testPackage(),
	}); err != nil {
		t.Fatal(err)
	}
	if !txCalled || !inTxDuringCreate {
		t.Fatalf("expected Import to execute inside TransactionRunner: txCalled=%v inTx=%v", txCalled, inTxDuringCreate)
	}

	calls = nil
	project, doc, err := service.ExportDocument(context.Background(), "operator", "source-project")
	if err != nil || project.Id != "source-project" || len(doc) == 0 {
		t.Fatalf("ExportDocument project=%+v len=%d err=%v", project, len(doc), err)
	}
	loadCount := 0
	for _, call := range calls {
		if call == "project.load" {
			loadCount++
		}
	}
	if loadCount != 1 {
		t.Fatalf("ExportDocument project.load count = %d, want 1", loadCount)
	}
}

type testTransactionRunner struct {
	run func(context.Context, func(context.Context) error) error
}

func (r testTransactionRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return r.run(ctx, fn)
}

type testProjectDomain struct {
	calls    *[]string
	created  *projectdto.ProjectDefinition
	loadErr  error
	onCreate func(context.Context)
}

func (d *testProjectDomain) LoadForUser(_ context.Context, projectId string, _ string) (model.Project, error) {
	*d.calls = append(*d.calls, "project.load")
	if d.loadErr != nil {
		return model.Project{}, d.loadErr
	}
	return model.Project{Id: projectId, Code: "source"}, nil
}
func (d *testProjectDomain) CreateFromDefinition(ctx context.Context, _ string, input projectdto.ProjectDefinition) (model.Project, error) {
	*d.calls = append(*d.calls, "project.create")
	if d.onCreate != nil {
		d.onCreate(ctx)
	}
	if d.created != nil {
		*d.created = input
	}
	return model.Project{Id: "new-project"}, nil
}

type testEnvironmentDomain struct {
	calls *[]string
	saved *environmentdto.TargetDefinition
}

func (d *testEnvironmentDomain) TargetDefinitionForUser(context.Context, string, string) (environmentdto.TargetDefinition, error) {
	return environmentdto.TargetDefinition{}, nil
}
func (d *testEnvironmentDomain) SaveTargetDefinitionForHandover(_ context.Context, _ string, _ string, definition environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error) {
	*d.calls = append(*d.calls, "environment.handover.save")
	d.saved = &definition
	return definition, nil
}

type testApplicationDomain struct {
	calls       *[]string
	items       []model.Application
	definitions map[string]applicationdto.ApplicationDefinition
}

func (d *testApplicationDomain) ListApplications(context.Context, string, string, int, int, string, string) (repository.Page[model.Application], error) {
	*d.calls = append(*d.calls, "application.list")
	return repository.Page[model.Application]{Items: d.items, Total: len(d.items)}, nil
}
func (d *testApplicationDomain) ApplicationDefinitionForUser(_ context.Context, _ string, _ string, applicationId string) (applicationdto.ApplicationDefinition, error) {
	return d.definitions[applicationId], nil
}
func (d *testApplicationDomain) CreateApplicationFromDefinition(_ context.Context, _ string, _ string, definition applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error) {
	*d.calls = append(*d.calls, "application.create")
	return definition, nil
}
func (d *testApplicationDomain) RemoveApplication(context.Context, string, string, string) error {
	*d.calls = append(*d.calls, "application.remove")
	return nil
}

type testServiceDomain struct {
	calls       *[]string
	items       repository.Page[servicedto.ServiceView]
	definitions map[string]servicedto.ServiceDefinition
}

func (d *testServiceDomain) ListServices(context.Context, string, servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error) {
	*d.calls = append(*d.calls, "service.list")
	return d.items, nil
}
func (d *testServiceDomain) ServiceDefinitionForUser(_ context.Context, _ string, _ string, serviceId string) (servicedto.ServiceDefinition, error) {
	return d.definitions[serviceId], nil
}
func (d *testServiceDomain) CreateServiceFromDefinition(_ context.Context, _ string, _ string, definition servicedto.ServiceDefinition) (servicedto.ServiceView, error) {
	*d.calls = append(*d.calls, "service.create")
	return servicedto.ServiceView{Service: definition.Service}, nil
}
func (d *testServiceDomain) RemoveService(context.Context, string, string, string) error {
	*d.calls = append(*d.calls, "service.remove")
	return nil
}

func (d *testRouteDomain) ListAllRoutes(context.Context, string, string) ([]model.Route, error) {
	*d.calls = append(*d.calls, "route.list")
	return d.items, nil
}

type testRouteDomain struct {
	calls   *[]string
	items   []model.Route
	created []routedto.RouteDefinitionInput
}

func (d *testRouteDomain) CreateRouteFromDefinition(_ context.Context, _ string, _ string, definition routedto.RouteDefinitionInput) (model.Route, error) {
	*d.calls = append(*d.calls, "route.create")
	d.created = append(d.created, definition)
	return model.Route{}, nil
}
func (d *testRouteDomain) RemoveRoute(context.Context, string, string, string) error {
	*d.calls = append(*d.calls, "route.remove")
	return nil
}

type testGatewayDomain struct {
	calls       *[]string
	items       repository.Page[gatewaydto.GatewayView]
	definition  gatewaydto.GatewayDefinition
	created     gatewaydto.GatewayDefinition
	lastCreated gatewaydto.GatewayDefinition
}

func (d *testGatewayDomain) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	*d.calls = append(*d.calls, "gateway.list")
	return d.items, nil
}
func (d *testGatewayDomain) GatewayDefinitionForUser(context.Context, string, string, string) (gatewaydto.GatewayDefinition, error) {
	return d.definition, nil
}
func (d *testGatewayDomain) CreateGatewayFromDefinition(_ context.Context, _ string, _ string, definition gatewaydto.GatewayDefinition) (gatewaydto.GatewayDefinition, error) {
	*d.calls = append(*d.calls, "gateway.create")
	d.lastCreated = definition
	return d.created, nil
}
func (d *testGatewayDomain) RemoveGateway(context.Context, string, string, string) error {
	*d.calls = append(*d.calls, "gateway.remove")
	return nil
}

type testPipelineDomain struct{ calls *[]string }

func (d *testPipelineDomain) EnsureNoCDConfigurationReferences(context.Context, string, string) error {
	*d.calls = append(*d.calls, "pipeline.references")
	return nil
}

type testPipelineRunDomain struct{ calls *[]string }

func (d *testPipelineRunDomain) EnsureNoCDConfigurationReferences(context.Context, string, string) error {
	*d.calls = append(*d.calls, "pipeline-run.references")
	return nil
}

type testDeploymentDomain struct{ calls *[]string }

func (d *testDeploymentDomain) ClearProjectDeploymentHistory(context.Context, string, string) error {
	*d.calls = append(*d.calls, "deployment.clear")
	return nil
}

type testDNSDomain struct {
	calls    *[]string
	token    string
	zones    []model.ProjectDNSZone
	upserted model.ProjectDNSConfig
	enabled  []model.ProjectDNSZone
	disabled []string
	deleted  int
}

func (d *testDNSDomain) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	if strings.TrimSpace(d.token) == "" {
		return model.ProjectDNSConfig{}, repository.ErrNotFound
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: d.token}, nil
}

func (d *testDNSDomain) UpsertDNSConfig(_ context.Context, cfg model.ProjectDNSConfig) error {
	*d.calls = append(*d.calls, "dns.config.upsert")
	d.upserted = cfg
	return nil
}

func (d *testDNSDomain) DeleteDNSConfig(context.Context, string) error {
	*d.calls = append(*d.calls, "dns.config.delete")
	d.deleted++
	return nil
}

func (d *testDNSDomain) ListEnabledZones(context.Context, string) ([]model.ProjectDNSZone, error) {
	return d.zones, nil
}

func (d *testDNSDomain) EnableZone(_ context.Context, projectId, zoneId, zoneName string) error {
	*d.calls = append(*d.calls, "dns.zone.enable")
	d.enabled = append(d.enabled, model.ProjectDNSZone{ProjectId: projectId, ZoneId: zoneId, ZoneName: zoneName})
	return nil
}

func (d *testDNSDomain) DisableZone(_ context.Context, _, zoneId string) error {
	*d.calls = append(*d.calls, "dns.zone.disable")
	d.disabled = append(d.disabled, zoneId)
	return nil
}
