package gatewaysvc

import (
	"context"
	"strings"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewayport "github.com/leoninew/pomelo-orbit/internal/application/gateway/port"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type spyApplicationStore struct {
	gatewayport.ApplicationStore
	app            model.Application
	versions       map[string]model.Version
	updateAppCalls int
}

func (s *spyApplicationStore) Application(_ context.Context, _ string, id string) (model.Application, error) {
	if id != s.app.Id {
		return model.Application{}, repository.ErrNotFound
	}
	return s.app, nil
}

func (s *spyApplicationStore) ApplicationByProjectAndName(context.Context, string, string) (model.Application, error) {
	return model.Application{}, repository.ErrNotFound
}

func (s *spyApplicationStore) UpdateApplication(_ context.Context, _ string, app model.Application) error {
	s.updateAppCalls++
	s.app = app
	return nil
}

func (s *spyApplicationStore) Version(_ context.Context, _ string, id string) (model.Version, error) {
	version, ok := s.versions[id]
	if !ok {
		return model.Version{}, repository.ErrNotFound
	}
	return version, nil
}

type spyConfigStore struct {
	gatewayport.ConfigStore
	cfg         model.GatewayConfig
	upsertCalls int
	deleteCalls int
}

func (s *spyConfigStore) GatewayConfig(_ context.Context, applicationId string) (model.GatewayConfig, error) {
	if applicationId != s.cfg.ApplicationId {
		return model.GatewayConfig{}, repository.ErrNotFound
	}
	return s.cfg, nil
}

func (s *spyConfigStore) UpsertGatewayConfig(_ context.Context, cfg model.GatewayConfig) error {
	s.upsertCalls++
	s.cfg = cfg
	return nil
}

func (s *spyConfigStore) DeleteGatewayConfig(_ context.Context, _ string) error {
	s.deleteCalls++
	return nil
}

type spyEnvironmentStore struct {
	env         model.Environment
	unbindCalls int
}

func (s *spyEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return s.env, nil
}

func (s *spyEnvironmentStore) BindGatewayApplication(context.Context, string, string) (bool, error) {
	return true, nil
}

func (s *spyEnvironmentStore) UnbindGatewayApplication(context.Context, string, string) (bool, error) {
	s.unbindCalls++
	return true, nil
}

type spyServiceStore struct {
	gatewayport.ServiceStore
	services                  []model.Service
	listExposureServicesCalls int
}

func (s *spyServiceStore) ListServicesByApplication(context.Context, string, string) ([]model.Service, error) {
	return s.services, nil
}

func (s *spyServiceStore) ListServicesByProjectAndKindAndStatus(context.Context, string, string, string) ([]model.ServiceListItem, error) {
	s.listExposureServicesCalls++
	return nil, nil
}

type stubDeploymentReader struct {
	active bool
}

func (s stubDeploymentReader) HasActiveDeployment(context.Context, string, string) (bool, error) {
	return s.active, nil
}

type stubApplicationDefinitions struct {
	def         applicationdto.ApplicationDefinition
	removeCalls int
}

func (s *stubApplicationDefinitions) ApplicationDefinitionForUser(context.Context, string, string, string) (applicationdto.ApplicationDefinition, error) {
	return s.def, nil
}

func (s *stubApplicationDefinitions) CreateApplicationFromDefinition(context.Context, string, string, applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error) {
	return s.def, nil
}

func (s *stubApplicationDefinitions) RemoveApplication(context.Context, string, string, string) error {
	s.removeCalls++
	return nil
}

type stubServiceDomain struct {
	def         servicedto.ServiceDefinition
	removeCalls int
}

func (s *stubServiceDomain) CreateService(context.Context, string, string, servicedto.ServiceCreateInput) (servicedto.ServiceView, error) {
	return servicedto.ServiceView{}, nil
}

func (s *stubServiceDomain) ServiceDefinitionForUser(context.Context, string, string, string) (servicedto.ServiceDefinition, error) {
	return s.def, nil
}

func (s *stubServiceDomain) CreateServiceFromDefinition(context.Context, string, string, servicedto.ServiceDefinition) (servicedto.ServiceView, error) {
	return servicedto.ServiceView{}, nil
}

func (s *stubServiceDomain) RemoveService(context.Context, string, string, string) error {
	s.removeCalls++
	return nil
}

type stubDNSConfigReader struct {
	token string
}

func (s *stubDNSConfigReader) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	if s == nil || strings.TrimSpace(s.token) == "" {
		return model.ProjectDNSConfig{}, repository.ErrNotFound
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: s.token}, nil
}

func newGatewayUsecaseFixture() (Service, *spyApplicationStore, *spyConfigStore, *spyEnvironmentStore, *spyServiceStore, *stubApplicationDefinitions, *stubServiceDomain) {
	service, appStore, cfgStore, envStore, svcStore, appDefs, svcDomain, _ := newGatewayUsecaseFixtureWithDNS("")
	return service, appStore, cfgStore, envStore, svcStore, appDefs, svcDomain
}

func newGatewayUsecaseFixtureWithDNS(token string) (Service, *spyApplicationStore, *spyConfigStore, *spyEnvironmentStore, *spyServiceStore, *stubApplicationDefinitions, *stubServiceDomain, *stubDNSConfigReader) {
	projectId := "project-1"
	appId := "gateway-app-1"
	app := model.Application{Id: appId, ProjectId: &projectId, Code: "traefik", Name: "Traefik", Kind: status.ApplicationKindGateway}
	cfg := model.GatewayConfig{
		ApplicationId:           appId,
		RestApiUrl:              model.GatewayRestApiContainerUrl,
		RestApiHostUrl:          model.GatewayRestApiHostUrl,
		RestReadyTimeoutSeconds: 20,
		InternalDomain:          "example.test",
		DefaultEntrypoint:       "web",
		TLSMode:                 "none",
	}
	svc := model.Service{Id: "gateway-svc-1", ApplicationId: appId, Code: "traefik-default", Status: status.ServiceStatusStopped}

	appStore := &spyApplicationStore{app: app}
	cfgStore := &spyConfigStore{cfg: cfg}
	envStore := &spyEnvironmentStore{env: model.Environment{Id: "env-1", ProjectId: projectId, GatewayApplicationId: &appId}}
	svcStore := &spyServiceStore{services: []model.Service{svc}}
	appDefs := &stubApplicationDefinitions{def: applicationdto.ApplicationDefinition{Application: app}}
	svcDomain := &stubServiceDomain{def: servicedto.ServiceDefinition{Service: svc}}
	dnsReader := &stubDNSConfigReader{token: token}

	service := New(
		createProjectFacts{},
		envStore,
		appStore,
		cfgStore,
		svcStore,
		stubDeploymentReader{},
		svcDomain,
		&recordingTransaction{},
	).WithApplicationDefinitions(appDefs).WithDNSConfigReader(dnsReader)

	return service, appStore, cfgStore, envStore, svcStore, appDefs, svcDomain, dnsReader
}

func TestUpdateGatewayValidatesAllFieldsBeforeWriting(t *testing.T) {
	newName := "Renamed Gateway"
	badURL := "ftp://invalid"
	badTimeout := 0
	badTLS := "letsencrypt"

	for _, tc := range []struct {
		name      string
		input     gatewaydto.GatewayUpdateInput
		wantError string
	}{
		{
			name:      "invalid rest_api_url after valid rename",
			input:     gatewaydto.GatewayUpdateInput{Name: &newName, RestApiUrl: &badURL},
			wantError: "rest_api_url must use http or https",
		},
		{
			name:      "invalid timeout after valid rename",
			input:     gatewaydto.GatewayUpdateInput{Name: &newName, RestReadyTimeoutSeconds: &badTimeout},
			wantError: "rest_ready_timeout_seconds must be between 1 and 300",
		},
		{
			name:      "invalid tls_mode without acme http profile after valid rename",
			input:     gatewaydto.GatewayUpdateInput{Name: &newName, TLSMode: &badTLS},
			wantError: "acme_profile must support HTTP-01",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, appStore, cfgStore, _, svcStore, _, _ := newGatewayUsecaseFixture()
			_, err := service.UpdateGateway(context.Background(), "user-1", "project-1", "gateway-app-1", tc.input)
			if err == nil || !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("UpdateGateway() error = %v, want validation containing %q", err, tc.wantError)
			}
			if appStore.updateAppCalls != 0 {
				t.Fatalf("UpdateApplication calls = %d, want 0 on validation failure", appStore.updateAppCalls)
			}
			if cfgStore.upsertCalls != 0 {
				t.Fatalf("UpsertGatewayConfig calls = %d, want 0 on validation failure", cfgStore.upsertCalls)
			}
			if svcStore.listExposureServicesCalls != 0 {
				t.Fatalf("ListServicesByProjectAndKindAndStatus calls = %d, want 0 during pre-write load", svcStore.listExposureServicesCalls)
			}
		})
	}
}

func TestNonExposurePathsSkipProjectExposureScan(t *testing.T) {
	t.Run("GatewayDefinitionForUser", func(t *testing.T) {
		service, _, _, _, svcStore, _, _ := newGatewayUsecaseFixture()
		if _, err := service.GatewayDefinitionForUser(context.Background(), "user-1", "project-1", "gateway-app-1"); err != nil {
			t.Fatalf("GatewayDefinitionForUser() error = %v", err)
		}
		if svcStore.listExposureServicesCalls != 0 {
			t.Fatalf("ListServicesByProjectAndKindAndStatus calls = %d, want 0", svcStore.listExposureServicesCalls)
		}
	})

	t.Run("RemoveGateway", func(t *testing.T) {
		service, _, cfgStore, envStore, svcStore, appDefs, svcDomain := newGatewayUsecaseFixture()
		if err := service.RemoveGateway(context.Background(), "user-1", "project-1", "gateway-app-1"); err != nil {
			t.Fatalf("RemoveGateway() error = %v", err)
		}
		if svcStore.listExposureServicesCalls != 0 {
			t.Fatalf("ListServicesByProjectAndKindAndStatus calls = %d, want 0", svcStore.listExposureServicesCalls)
		}
		if svcDomain.removeCalls != 1 || envStore.unbindCalls != 1 || cfgStore.deleteCalls != 1 || appDefs.removeCalls != 1 {
			t.Fatalf("remove side effects = svc:%d unbind:%d cfg:%d app:%d", svcDomain.removeCalls, envStore.unbindCalls, cfgStore.deleteCalls, appDefs.removeCalls)
		}
	})

	t.Run("ProvisionGateway", func(t *testing.T) {
		service, _, _, _, svcStore, _, _ := newGatewayUsecaseFixture()
		result, err := service.ProvisionGateway(context.Background(), "user-1", gatewaydto.ProvisionGatewayInput{ProjectId: "project-1"})
		if err != nil {
			t.Fatalf("ProvisionGateway() error = %v", err)
		}
		if result.Service.Id != "gateway-svc-1" {
			t.Fatalf("ProvisionGateway service = %+v", result.Service)
		}
		if svcStore.listExposureServicesCalls != 0 {
			t.Fatalf("ListServicesByProjectAndKindAndStatus calls = %d, want 0", svcStore.listExposureServicesCalls)
		}
	})

	t.Run("UpdateGateway scans exposures only once on post-write response", func(t *testing.T) {
		service, appStore, cfgStore, _, svcStore, _, _ := newGatewayUsecaseFixture()
		newName := "Updated Gateway"
		if _, err := service.UpdateGateway(context.Background(), "user-1", "project-1", "gateway-app-1", gatewaydto.GatewayUpdateInput{Name: &newName}); err != nil {
			t.Fatalf("UpdateGateway() error = %v", err)
		}
		if appStore.updateAppCalls != 1 || cfgStore.upsertCalls != 1 {
			t.Fatalf("write calls = app:%d cfg:%d, want 1/1", appStore.updateAppCalls, cfgStore.upsertCalls)
		}
		if svcStore.listExposureServicesCalls != 1 {
			t.Fatalf("ListServicesByProjectAndKindAndStatus calls = %d, want 1 (post-write read only)", svcStore.listExposureServicesCalls)
		}
	})
}

func TestValidateGatewayVersionBindingsBoundaries(t *testing.T) {
	versions := map[string]model.Version{
		"v-base":  {Id: "v-base", ApplicationId: "gw-app"},
		"v-http":  {Id: "v-http", ApplicationId: "gw-app"},
		"v-dns":   {Id: "v-dns", ApplicationId: "gw-app"},
		"v-both":  {Id: "v-both", ApplicationId: "gw-app"},
		"v-other": {Id: "v-other", ApplicationId: "other-app"},
	}
	service := Service{application: &spyApplicationStore{versions: versions}}

	valid := []model.GatewayVersionBinding{
		{Profile: gatewayVersionRoleBase, VersionId: "v-base"},
		{Profile: gatewayVersionProfileHTTP, VersionId: "v-http"},
		{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
		{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
	}
	if err := service.validateGatewayVersionBindings(context.Background(), "project-1", "gw-app", valid); err != nil {
		t.Fatalf("valid bindings error = %v", err)
	}

	for _, tc := range []struct {
		name      string
		bindings  []model.GatewayVersionBinding
		wantError string
	}{
		{
			name:      "too few bindings",
			bindings:  valid[:3],
			wantError: "Gateway requires base, http, dns, and http-dns Version bindings",
		},
		{
			name: "duplicate profile",
			bindings: []model.GatewayVersionBinding{
				{Profile: gatewayVersionRoleBase, VersionId: "v-base"},
				{Profile: gatewayVersionRoleBase, VersionId: "v-http"},
				{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
				{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
			},
			wantError: "Gateway Version bindings are invalid",
		},
		{
			name: "unknown profile",
			bindings: []model.GatewayVersionBinding{
				{Profile: gatewayVersionRoleBase, VersionId: "v-base"},
				{Profile: "custom", VersionId: "v-http"},
				{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
				{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
			},
			wantError: "Gateway Version bindings are invalid",
		},
		{
			name: "empty version id",
			bindings: []model.GatewayVersionBinding{
				{Profile: gatewayVersionRoleBase, VersionId: ""},
				{Profile: gatewayVersionProfileHTTP, VersionId: "v-http"},
				{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
				{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
			},
			wantError: "Gateway Version bindings are invalid",
		},
		{
			name: "missing version record",
			bindings: []model.GatewayVersionBinding{
				{Profile: gatewayVersionRoleBase, VersionId: "v-missing"},
				{Profile: gatewayVersionProfileHTTP, VersionId: "v-http"},
				{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
				{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
			},
			wantError: "Gateway Version binding was not found",
		},
		{
			name: "version belongs to another application",
			bindings: []model.GatewayVersionBinding{
				{Profile: gatewayVersionRoleBase, VersionId: "v-other"},
				{Profile: gatewayVersionProfileHTTP, VersionId: "v-http"},
				{Profile: gatewayVersionProfileDNS, VersionId: "v-dns"},
				{Profile: gatewayVersionProfileBoth, VersionId: "v-both"},
			},
			wantError: "does not belong to the gateway application",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := service.validateGatewayVersionBindings(context.Background(), "project-1", "gw-app", tc.bindings)
			if err == nil || !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("validateGatewayVersionBindings() error = %v, want validation containing %q", err, tc.wantError)
			}
		})
	}
}

func TestGatewayDNS01UsesProjectTokenAndProfileSwitchPreservesIt(t *testing.T) {
	ctx := context.Background()
	dnsProfile, httpProfile, email := "dns", "http", "ops@example.test"

	service, _, cfgStore, _, _, _, _, dnsReader := newGatewayUsecaseFixtureWithDNS("")
	if _, err := service.UpdateGateway(ctx, "user-1", "project-1", "gateway-app-1", gatewaydto.GatewayUpdateInput{
		AcmeProfile: &dnsProfile, AcmeEmail: &email,
	}); !apperror.IsKind(err, apperror.KindValidation) || cfgStore.upsertCalls != 0 {
		t.Fatalf("expected DNS-01 without project token to fail before write, err=%v upserts=%d", err, cfgStore.upsertCalls)
	}

	dnsReader.token = "cf-project-token"
	enabled, err := service.UpdateGateway(ctx, "user-1", "project-1", "gateway-app-1", gatewaydto.GatewayUpdateInput{
		AcmeProfile: &dnsProfile, AcmeEmail: &email,
	})
	if err != nil || !enabled.HasDNSApiToken || enabled.Config.AcmeProfile != "dns" {
		t.Fatalf("enabled DNS-01 view = %+v err=%v", enabled, err)
	}

	switched, err := service.UpdateGateway(ctx, "user-1", "project-1", "gateway-app-1", gatewaydto.GatewayUpdateInput{
		AcmeProfile: &httpProfile,
	})
	if err != nil || !switched.HasDNSApiToken || switched.Config.AcmeProfile != "http" || dnsReader.token != "cf-project-token" {
		t.Fatalf("switched HTTP view = %+v token=%q err=%v", switched, dnsReader.token, err)
	}
}
