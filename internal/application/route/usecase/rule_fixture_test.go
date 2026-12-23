package routesvc

import (
	"context"
	"strings"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// routeRuleFacts supplies stored inputs and records ordinary writes. It does
// not emulate SQL constraints, revision checks, transactions or publication rules.
type routeRuleFacts struct {
	repository.ProjectReader
	repository.ApplicationStore
	repository.ServiceStore
	repository.RouteStore
	repository.GatewayStore
	routes                     map[string]model.Route
	services                   map[string]model.Service
	applications               map[string]model.Application
	versions                   map[string]model.Version
	versionComps               map[string][]model.VersionComponent
	serviceComps               map[string][]model.ServiceComponent
	gateway                    model.GatewayConfig
	gatewayMissing             bool
	gatewayErr                 error
	gatewayReads               int
	dnsToken                   string
	dnsErr                     error
	membershipChecks           int
	listServicesByProjectCalls int
	updates                    int
	baselineUpdates            int
	staleOnUpdate              bool
}

func newRouteRuleService(names ...string) (Service, *recordingRoutePublisher, *recordingTraefikClient, *routeRuleFacts) {
	facts := &routeRuleFacts{
		routes:       make(map[string]model.Route),
		services:     make(map[string]model.Service),
		applications: make(map[string]model.Application),
		versions:     make(map[string]model.Version),
		versionComps: make(map[string][]model.VersionComponent),
		serviceComps: make(map[string][]model.ServiceComponent),
		gateway:      model.GatewayConfig{ApplicationId: "gateway", AcmeProfile: "http-dns"},
	}
	projectId := routeTestProjectId
	now := time.Now().UTC()
	for _, name := range names {
		facts.routes[name] = model.Route{
			Id: name, ProjectId: &projectId, Name: name, Protocol: "http",
			Domain: name + ".example.test", PathPrefix: "/", TargetUrl: "http://" + name + ":8080",
			Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
			Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
	}
	publisher, client := &recordingRoutePublisher{}, &recordingTraefikClient{}
	return New(facts, facts, facts, facts, facts, publisher, recordingCertificateGenerator{}, client, testRouteSyncTimeouts()).WithDNSConfigReader(facts), publisher, client, facts
}

func (*routeRuleFacts) Project(_ context.Context, projectId string) (model.Project, error) {
	return model.Project{Id: projectId, Code: "route-project"}, nil
}

func (f *routeRuleFacts) IsProjectMember(_ context.Context, projectId, userId string) (bool, error) {
	f.membershipChecks++
	return projectId == routeTestProjectId && userId == routeTestUserId, nil
}

func (f *routeRuleFacts) GatewayConfigByProject(context.Context, string) (model.GatewayConfig, error) {
	f.gatewayReads++
	if f.gatewayErr != nil {
		return model.GatewayConfig{}, f.gatewayErr
	}
	if f.gatewayMissing {
		return model.GatewayConfig{}, repository.ErrNotFound
	}
	return f.gateway, nil
}

func (f *routeRuleFacts) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	if f.dnsErr != nil {
		return model.ProjectDNSConfig{}, f.dnsErr
	}
	if strings.TrimSpace(f.dnsToken) == "" {
		return model.ProjectDNSConfig{}, repository.ErrNotFound
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: f.dnsToken}, nil
}

func (f *routeRuleFacts) Route(_ context.Context, _ string, id string) (model.Route, error) {
	if route, ok := f.routes[id]; ok {
		return route, nil
	}
	return model.Route{}, repository.ErrNotFound
}

func (f *routeRuleFacts) RouteView(ctx context.Context, projectId, id string) (model.RouteView, error) {
	route, err := f.Route(ctx, projectId, id)
	return model.RouteView{Route: route}, err
}

func (f *routeRuleFacts) ListRoutes(_ context.Context, _ string, page, perPage int, _ string, enabled *bool) (repository.Page[model.RouteView], error) {
	var items []model.RouteView
	for _, route := range f.routes {
		if enabled != nil && route.Enabled != *enabled {
			continue
		}
		items = append(items, model.RouteView{Route: route})
	}
	return repository.Page[model.RouteView]{Items: items, Total: len(items), Page: page, PerPage: perPage}, nil
}

func (f *routeRuleFacts) ListAllRoutes(context.Context, string) ([]model.Route, error) {
	routes := make([]model.Route, 0, len(f.routes))
	for _, route := range f.routes {
		routes = append(routes, route)
	}
	return routes, nil
}

func (f *routeRuleFacts) ListEnabledRoutesByProject(context.Context, string) ([]model.Route, error) {
	var routes []model.Route
	for _, route := range f.routes {
		if route.Enabled {
			routes = append(routes, route)
		}
	}
	return routes, nil
}

func (f *routeRuleFacts) CreateRoute(_ context.Context, route model.Route) error {
	now := time.Now().UTC()
	if route.CreatedAt.IsZero() {
		route.CreatedAt = now
	}
	if route.UpdatedAt.IsZero() {
		route.UpdatedAt = now
	}
	if route.Revision <= 0 {
		route.Revision = 1
	}
	f.routes[route.Id] = route
	return nil
}

func (f *routeRuleFacts) UpdateRoute(_ context.Context, _ string, route model.Route) error {
	f.updates++
	if existing, ok := f.routes[route.Id]; ok {
		route.Revision = existing.Revision + 1
	}
	route.UpdatedAt = time.Now().UTC()
	f.routes[route.Id] = route
	return nil
}

func (f *routeRuleFacts) RouteByProjectAndDomain(_ context.Context, _ string, domain string) (model.Route, error) {
	for _, route := range f.routes {
		if route.Domain == domain {
			return route, nil
		}
	}
	return model.Route{}, repository.ErrNotFound
}

func (f *routeRuleFacts) UpdateRouteIfUnchanged(_ context.Context, _ string, route model.Route, expectedDomain string, expectedRevision int64) (bool, error) {
	if f.staleOnUpdate {
		return false, nil
	}
	existing, ok := f.routes[route.Id]
	if !ok || existing.Domain != expectedDomain || existing.Revision != expectedRevision {
		return false, nil
	}
	f.updates++
	route.Revision = existing.Revision + 1
	route.UpdatedAt = time.Now().UTC()
	f.routes[route.Id] = route
	return true, nil
}

func (f *routeRuleFacts) UpdateRouteSyncBaseline(_ context.Context, _ string, routeId string, expectedRevision int64, syncedConfigHash string, syncedAt time.Time) (bool, error) {
	existing, ok := f.routes[routeId]
	if !ok || existing.Revision != expectedRevision {
		return false, nil
	}
	f.baselineUpdates++
	existing.SyncedConfigHash = syncedConfigHash
	existing.SyncedAt = &syncedAt
	f.routes[routeId] = existing
	return true, nil
}

func (f *routeRuleFacts) Service(_ context.Context, _ string, id string) (model.Service, error) {
	if svc, ok := f.services[id]; ok {
		return svc, nil
	}
	return model.Service{}, repository.ErrNotFound
}

func (f *routeRuleFacts) Application(_ context.Context, _ string, id string) (model.Application, error) {
	if app, ok := f.applications[id]; ok {
		return app, nil
	}
	return model.Application{}, repository.ErrNotFound
}

func (f *routeRuleFacts) Version(_ context.Context, _ string, id string) (model.Version, error) {
	if ver, ok := f.versions[id]; ok {
		return ver, nil
	}
	return model.Version{}, repository.ErrNotFound
}

func (f *routeRuleFacts) VersionComponentsByVersion(_ context.Context, _ string, versionId string) ([]model.VersionComponent, error) {
	return f.versionComps[versionId], nil
}

func (f *routeRuleFacts) ServiceComponentsByService(_ context.Context, _ string, serviceId string) ([]model.ServiceComponent, error) {
	return f.serviceComps[serviceId], nil
}

func (f *routeRuleFacts) ListServicesByProject(_ context.Context, _ string, applicationId, statusFilter, _ string, page, perPage int) (repository.Page[model.ServiceListItem], error) {
	f.listServicesByProjectCalls++
	var matched []model.ServiceListItem
	for _, svc := range f.services {
		if applicationId != "" && svc.ApplicationId != applicationId {
			continue
		}
		if statusFilter != "" && svc.Status != statusFilter {
			continue
		}
		matched = append(matched, model.ServiceListItem{
			Id:              svc.Id,
			ProjectId:       svc.ProjectId,
			ApplicationId:   svc.ApplicationId,
			Code:            svc.Code,
			VersionId:       svc.VersionId,
			Status:          svc.Status,
			ApplicationCode: f.applications[svc.ApplicationId].Code,
		})
	}
	page, perPage = repository.NormalizePage(page, perPage)
	start := (page - 1) * perPage
	if start >= len(matched) {
		return repository.Page[model.ServiceListItem]{Items: nil, Total: len(matched), Page: page, PerPage: perPage}, nil
	}
	end := min(start+perPage, len(matched))
	return repository.Page[model.ServiceListItem]{Items: matched[start:end], Total: len(matched), Page: page, PerPage: perPage}, nil
}
