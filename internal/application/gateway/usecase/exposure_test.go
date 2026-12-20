package gatewaysvc

import (
	"context"
	"strings"
	"testing"

	gatewayport "github.com/leoninew/pomelo-orbit/internal/application/gateway/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type batchExposureApplicationStore struct {
	gatewayport.ApplicationStore
	components          map[string][]model.VersionComponent
	batchVersionCalls   int
	lastBatchVersionIds []string
}

func (s *batchExposureApplicationStore) VersionComponentsByVersions(_ context.Context, _ string, versionIds []string) (map[string][]model.VersionComponent, error) {
	s.batchVersionCalls++
	s.lastBatchVersionIds = append([]string(nil), versionIds...)
	out := make(map[string][]model.VersionComponent, len(versionIds))
	for _, id := range versionIds {
		out[id] = s.components[id]
	}
	return out, nil
}

type batchExposureServiceStore struct {
	gatewayport.ServiceStore
	services            []model.ServiceListItem
	overlaysBySvc       map[string][]model.ServiceComponent
	listCalls           int
	batchComponentCalls int
	lastBatchServiceIds []string
}

func (s *batchExposureServiceStore) ListServicesByProjectAndKindAndStatus(_ context.Context, _ string, applicationKind string, state string) ([]model.ServiceListItem, error) {
	s.listCalls++
	if applicationKind != status.ApplicationKindStandard || state != status.ServiceStatusRunning {
		return nil, nil
	}
	return s.services, nil
}

func (s *batchExposureServiceStore) ServiceComponentsByServices(_ context.Context, _ string, serviceIds []string) (map[string][]model.ServiceComponent, error) {
	s.batchComponentCalls++
	s.lastBatchServiceIds = append([]string(nil), serviceIds...)
	out := make(map[string][]model.ServiceComponent, len(serviceIds))
	for _, id := range serviceIds {
		out[id] = s.overlaysBySvc[id]
	}
	return out, nil
}

func TestListActiveGatewayExposuresBatchesAndDeduplicates(t *testing.T) {
	appStore := &batchExposureApplicationStore{
		components: map[string][]model.VersionComponent{
			"ver-shared": {{
				Id: "vc-web", Name: "web",
				Endpoints: []model.VersionComponentEndpoint{
					{Protocol: "http", ContainerPort: 8080, Mode: "gateway"},
					{Protocol: "tcp", ContainerPort: 5432, Mode: "internal"},
				},
			}},
			"ver-other": {{
				Id: "vc-api", Name: "api",
				Endpoints: []model.VersionComponentEndpoint{
					{Protocol: "http", ContainerPort: 9000, Mode: "gateway"},
				},
			}},
		},
	}
	svcStore := &batchExposureServiceStore{
		services: []model.ServiceListItem{
			{Id: "svc-1", ProjectId: "project-1", ApplicationId: "app-1", ApplicationCode: "app1", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-shared", Code: "app1-main", Status: status.ServiceStatusRunning},
			{Id: "svc-2", ProjectId: "project-1", ApplicationId: "app-1", ApplicationCode: "app1", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-shared", Code: "app1-canary", Status: status.ServiceStatusRunning},
			{Id: "svc-3", ProjectId: "project-1", ApplicationId: "app-2", ApplicationCode: "app2", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-other", Code: "app2-main", Status: status.ServiceStatusRunning},
		},
		overlaysBySvc: map[string][]model.ServiceComponent{
			"svc-1": {{Id: "sc-1", ServiceId: "svc-1", SourceVersionComponentId: "vc-web", ComponentName: "web"}},
			"svc-2": {{Id: "sc-2", ServiceId: "svc-2", SourceVersionComponentId: "vc-web", ComponentName: "web"}},
			"svc-3": {{Id: "sc-3", ServiceId: "svc-3", SourceVersionComponentId: "vc-api", ComponentName: "api"}},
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
	if svcStore.listCalls != 1 || appStore.batchVersionCalls != 1 || svcStore.batchComponentCalls != 1 {
		t.Fatalf("unexpected query counts: list=%d batchVersions=%d batchOverlays=%d", svcStore.listCalls, appStore.batchVersionCalls, svcStore.batchComponentCalls)
	}
	if len(appStore.lastBatchVersionIds) != 2 {
		t.Fatalf("versionIds not deduplicated: %v", appStore.lastBatchVersionIds)
	}
	if len(items) != 3 {
		t.Fatalf("exposures = %+v, want 3 items", items)
	}
	if items[0].PublicHost != "web.app1-main.example.test" || items[1].PublicHost != "web.app1-canary.example.test" || items[2].PublicHost != "api.app2-main.example.test" {
		t.Fatalf("unexpected exposure hosts: %+v", items)
	}
}

func TestListActiveGatewayExposuresShortCircuitsWhenEmpty(t *testing.T) {
	appStore := &batchExposureApplicationStore{}
	svcStore := &batchExposureServiceStore{}

	svc := Service{application: appStore, service: svcStore}
	items, err := svc.listActiveGatewayExposures(context.Background(), "project-1", nil)
	if err != nil {
		t.Fatalf("listActiveGatewayExposures() error = %v", err)
	}
	if items != nil {
		t.Fatalf("exposures = %+v, want nil", items)
	}
	if svcStore.listCalls != 1 || appStore.batchVersionCalls != 0 || svcStore.batchComponentCalls != 0 {
		t.Fatalf("expected short-circuit: list=%d batchVersions=%d batchOverlays=%d", svcStore.listCalls, appStore.batchVersionCalls, svcStore.batchComponentCalls)
	}
}

func TestListActiveGatewayExposuresPropagatesOverlayError(t *testing.T) {
	appStore := &batchExposureApplicationStore{
		components: map[string][]model.VersionComponent{
			"ver-1": {{Id: "vc-1", Name: "api"}},
		},
	}
	svcStore := &batchExposureServiceStore{
		services: []model.ServiceListItem{
			{Id: "svc-1", ProjectId: "project-1", ApplicationId: "app-1", ApplicationCode: "demo", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-1", Code: "demo-main", Status: status.ServiceStatusRunning},
		},
	}
	svc := Service{application: appStore, service: svcStore}
	_, err := svc.listActiveGatewayExposures(context.Background(), "project-1", nil)
	if err == nil || !strings.Contains(err.Error(), "Failed to resolve service endpoints") {
		t.Fatalf("error = %v, want Failed to resolve service endpoints", err)
	}
}
