package gatewaysvc

import (
	"context"
	"fmt"
	"strings"
	"testing"

	gatewayport "github.com/leoninew/pomelo-orbit/internal/application/gateway/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type paginatedExposureApplicationStore struct {
	gatewayport.ApplicationStore
	apps         []model.Application
	components   map[string][]model.VersionComponent
	pageRequests []struct {
		page    int
		perPage int
		kind    string
	}
}

func (s *paginatedExposureApplicationStore) ListApplications(_ context.Context, _ string, page int, perPage int, _ string, kind string) (repository.Page[model.Application], error) {
	s.pageRequests = append(s.pageRequests, struct {
		page    int
		perPage int
		kind    string
	}{page: page, perPage: perPage, kind: kind})
	normPage, normPerPage := repository.NormalizePage(page, perPage)
	start := (normPage - 1) * normPerPage
	if start >= len(s.apps) {
		return repository.Page[model.Application]{Items: []model.Application{}, Total: len(s.apps), Page: normPage, PerPage: normPerPage}, nil
	}
	end := min(start+normPerPage, len(s.apps))
	return repository.Page[model.Application]{
		Items:   append([]model.Application(nil), s.apps[start:end]...),
		Total:   len(s.apps),
		Page:    normPage,
		PerPage: normPerPage,
	}, nil
}

func (s *paginatedExposureApplicationStore) VersionComponentsByVersion(_ context.Context, _ string, versionId string) ([]model.VersionComponent, error) {
	return s.components[versionId], nil
}

type exposureServiceStore struct {
	gatewayport.ServiceStore
	servicesByApp map[string][]model.Service
	overlaysBySvc map[string][]model.ServiceComponent
}

func (s exposureServiceStore) ListServicesByApplication(_ context.Context, _ string, applicationId string) ([]model.Service, error) {
	return s.servicesByApp[applicationId], nil
}

func (s exposureServiceStore) ServiceComponentsByService(_ context.Context, _ string, serviceId string) ([]model.ServiceComponent, error) {
	return s.overlaysBySvc[serviceId], nil
}

func TestListActiveGatewayExposuresPaginatesBeyondSinglePage(t *testing.T) {
	const totalApps = 105
	apps := make([]model.Application, 0, totalApps)
	for i := 1; i <= totalApps; i++ {
		apps = append(apps, model.Application{
			Id:   fmt.Sprintf("app-%03d", i),
			Code: fmt.Sprintf("app%03d", i),
			Kind: status.ApplicationKindStandard,
		})
	}
	appStore := &paginatedExposureApplicationStore{
		apps: apps,
		components: map[string][]model.VersionComponent{
			"ver-001": {{
				Id: "vc-001", Name: "web",
				Endpoints: []model.VersionComponentEndpoint{
					{Protocol: "http", ContainerPort: 8080, Mode: "gateway"},
					{Protocol: "tcp", ContainerPort: 5432, Mode: "internal"},
				},
			}},
			"ver-105": {{
				Id: "vc-105", Name: "api",
				Endpoints: []model.VersionComponentEndpoint{
					{Protocol: "http", ContainerPort: 9000, Mode: "gateway"},
				},
			}},
		},
	}
	svcStore := exposureServiceStore{
		servicesByApp: map[string][]model.Service{
			"app-001": {
				{Id: "svc-001-running", ApplicationId: "app-001", VersionId: "ver-001", Code: "app001-main", Status: status.ServiceStatusRunning},
				{Id: "svc-001-stopped", ApplicationId: "app-001", VersionId: "ver-001", Code: "app001-idle", Status: status.ServiceStatusStopped},
			},
			"app-105": {
				{Id: "svc-105-running", ApplicationId: "app-105", VersionId: "ver-105", Code: "app105-main", Status: status.ServiceStatusRunning},
			},
		},
		overlaysBySvc: map[string][]model.ServiceComponent{
			"svc-001-running": {{SourceVersionComponentId: "vc-001", ComponentName: "web"}},
			"svc-105-running": {{SourceVersionComponentId: "vc-105", ComponentName: "api"}},
		},
	}

	svc := Service{application: appStore, service: svcStore}
	items, err := svc.listActiveGatewayExposures(context.Background(), "project-1", &model.GatewayConfig{
		InternalDomain: "example.test",
		TLSMode:        "none",
	})
	if err != nil {
		t.Fatalf("listActiveGatewayExposures() error = %v", err)
	}
	if len(appStore.pageRequests) != 2 {
		t.Fatalf("ListApplications page requests = %+v, want 2 pages", appStore.pageRequests)
	}
	if appStore.pageRequests[0].page != 1 || appStore.pageRequests[0].perPage != 100 || appStore.pageRequests[1].page != 2 || appStore.pageRequests[1].perPage != 100 {
		t.Fatalf("unexpected page requests: %+v", appStore.pageRequests)
	}
	if len(items) != 2 {
		t.Fatalf("exposures = %+v, want 2 items across pages", items)
	}
	if items[0].ApplicationId != "app-001" || items[0].PublicHost != "web.app001-main.example.test" {
		t.Fatalf("first exposure = %+v", items[0])
	}
	if items[1].ApplicationId != "app-105" || items[1].PublicHost != "api.app105-main.example.test" {
		t.Fatalf("second exposure = %+v", items[1])
	}
}

func TestBuildGatewayEffectivePlanMergesOverlaysAndPropagatesErrors(t *testing.T) {
	app := model.Application{Id: "app-1", Code: "demo"}
	svc := model.Service{Id: "svc-1", ApplicationId: "app-1", VersionId: "ver-1", Code: "demo-main"}
	declaration := model.VersionComponent{
		Id:   "vc-1",
		Name: "api",
		Endpoints: []model.VersionComponentEndpoint{
			{Protocol: "http", ContainerPort: 8080, Mode: "internal"},
			{Protocol: "tcp", ContainerPort: 9000, Mode: "gateway"},
		},
	}

	t.Run("applies override and deleted overlays", func(t *testing.T) {
		gatewayMode := "gateway"
		listenPort := 18080
		plan, err := buildGatewayEffectivePlan(app, svc, []model.VersionComponent{declaration}, []model.ServiceComponent{{
			SourceVersionComponentId: "vc-1",
			ComponentName:            "api",
			Endpoints: []model.ServiceComponentEndpoint{
				{Protocol: "http", ContainerPort: 8080, State: model.ServiceComponentOverlayOverride, Mode: &gatewayMode, ListenPort: &listenPort},
				{Protocol: "tcp", ContainerPort: 9000, State: model.ServiceComponentOverlayDeleted},
			},
		}}, nil)
		if err != nil {
			t.Fatalf("buildGatewayEffectivePlan() error = %v", err)
		}
		if len(plan.Components) != 1 || len(plan.Components[0].Endpoints) != 2 {
			t.Fatalf("plan components = %+v", plan.Components)
		}
		httpEp := plan.Components[0].Endpoints[0]
		if httpEp.Mode != "gateway" || httpEp.ListenPort == nil || *httpEp.ListenPort != 18080 {
			t.Fatalf("overridden http endpoint = %+v", httpEp)
		}
		tcpEp := plan.Components[0].Endpoints[1]
		if tcpEp.Mode != "internal" || tcpEp.ListenPort != nil {
			t.Fatalf("deleted tcp endpoint = %+v", tcpEp)
		}
	})

	for _, tc := range []struct {
		name      string
		overlays  []model.ServiceComponent
		wantError string
	}{
		{
			name:      "missing service component mapping",
			overlays:  nil,
			wantError: "service component mapping missing for api",
		},
		{
			name: "undeclared endpoint overlay",
			overlays: []model.ServiceComponent{{
				SourceVersionComponentId: "vc-1",
				ComponentName:            "api",
				Endpoints:                []model.ServiceComponentEndpoint{{Protocol: "http", ContainerPort: 9999, State: model.ServiceComponentOverlayOverride}},
			}},
			wantError: "overlays an undeclared endpoint",
		},
		{
			name: "duplicate endpoint overlay",
			overlays: []model.ServiceComponent{{
				SourceVersionComponentId: "vc-1",
				ComponentName:            "api",
				Endpoints: []model.ServiceComponentEndpoint{
					{Protocol: "http", ContainerPort: 8080, State: model.ServiceComponentOverlayOverride},
					{Protocol: "http", ContainerPort: 8080, State: model.ServiceComponentOverlayDeleted},
				},
			}},
			wantError: "duplicate endpoint overlay",
		},
		{
			name: "invalid overlay state",
			overlays: []model.ServiceComponent{{
				SourceVersionComponentId: "vc-1",
				ComponentName:            "api",
				Endpoints:                []model.ServiceComponentEndpoint{{Protocol: "http", ContainerPort: 8080, State: "bogus"}},
			}},
			wantError: "has invalid state",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildGatewayEffectivePlan(app, svc, []model.VersionComponent{declaration}, tc.overlays, nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("buildGatewayEffectivePlan() error = %v, want substring %q", err, tc.wantError)
			}
		})
	}
}
