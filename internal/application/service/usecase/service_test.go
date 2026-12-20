package servicesvc

import (
	"context"
	"strings"
	"testing"

	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type serviceApplicationFake struct {
	app          model.Application
	version      model.Version
	declarations []model.VersionComponent
}

func (f serviceApplicationFake) Application(_ context.Context, _, _ string) (model.Application, error) {
	return f.app, nil
}

func (f serviceApplicationFake) Version(_ context.Context, _, _ string) (model.Version, error) {
	return f.version, nil
}

func (f serviceApplicationFake) VersionComponentsByVersion(_ context.Context, _, _ string) ([]model.VersionComponent, error) {
	return f.declarations, nil
}

func (f serviceApplicationFake) VersionComponentsByVersions(_ context.Context, _ string, versionIds []string) (map[string][]model.VersionComponent, error) {
	out := make(map[string][]model.VersionComponent, len(versionIds))
	for _, id := range versionIds {
		out[id] = f.declarations
	}
	return out, nil
}

type serviceStoreFake struct {
	repository.ServiceStore
	service    model.Service
	component  model.ServiceComponent
	components []model.ServiceComponent
	env        []model.ServiceEnv
}

func (f serviceStoreFake) Service(_ context.Context, _, _ string) (model.Service, error) {
	return f.service, nil
}

func (f serviceStoreFake) ServiceComponent(_ context.Context, _, _ string) (model.ServiceComponent, error) {
	return f.component, nil
}

func (f serviceStoreFake) ServiceComponentsByService(_ context.Context, _, _ string) ([]model.ServiceComponent, error) {
	return f.components, nil
}

func (f serviceStoreFake) ServiceEnvByService(_ context.Context, _, _ string) ([]model.ServiceEnv, error) {
	return f.env, nil
}

type deploymentStoreFake struct {
	repository.DeploymentStore
	planHash *string
	active   bool
}

type deleteServiceStoreFake struct {
	repository.ServiceStore
	service   model.Service
	deletedId string
}

func (f *deleteServiceStoreFake) Service(_ context.Context, _, _ string) (model.Service, error) {
	return f.service, nil
}

func (f *deleteServiceStoreFake) DeleteService(_ context.Context, _ string, id string) error {
	f.deletedId = id
	return nil
}

func (f deploymentStoreFake) HasActiveDeployment(_ context.Context, _, _ string) (bool, error) {
	return f.active, nil
}

func (f deploymentStoreFake) LatestSuccessfulDeploymentPlanHash(_ context.Context, _, _ string) (*string, error) {
	return f.planHash, nil
}

func TestDeleteServiceAllowsStoppedAndFaultedService(t *testing.T) {
	for _, serviceStatus := range []string{status.ServiceStatusStopped, status.ServiceStatusFaulted} {
		t.Run(serviceStatus, func(t *testing.T) {
			store := &deleteServiceStoreFake{service: model.Service{Id: "service-1", ApplicationId: "application-1", Status: serviceStatus}}
			usecase := Service{
				project:     serviceCreateProjectFake{},
				application: serviceApplicationFake{app: model.Application{Id: "application-1"}},
				service:     store,
			}

			if err := usecase.DeleteService(context.Background(), "user-1", "project-1", "service-1"); err != nil {
				t.Fatalf("DeleteService() error = %v", err)
			}
			if store.deletedId != "service-1" {
				t.Fatalf("deleted service = %q, want service-1", store.deletedId)
			}
		})
	}
}

func TestDeleteServiceRejectsRunningService(t *testing.T) {
	store := &deleteServiceStoreFake{service: model.Service{Id: "service-1", ApplicationId: "application-1", Status: status.ServiceStatusRunning}}
	usecase := Service{
		project:     serviceCreateProjectFake{},
		application: serviceApplicationFake{app: model.Application{Id: "application-1"}},
		service:     store,
	}

	if err := usecase.DeleteService(context.Background(), "user-1", "project-1", "service-1"); err == nil {
		t.Fatal("DeleteService() error = nil, want validation error")
	}
	if store.deletedId != "" {
		t.Fatalf("deleted service = %q, want none", store.deletedId)
	}
}

func TestServiceViewPendingDeployComparesEffectivePlanHash(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	listenPort := 18080
	mode := "local"
	declaration.Endpoints = []model.VersionComponentEndpoint{{Protocol: "http", ContainerPort: 8080, Mode: "internal"}}
	component.Endpoints = []model.ServiceComponentEndpoint{{Protocol: "http", ContainerPort: 8080, Mode: &mode, ListenPort: &listenPort, State: model.ServiceComponentOverlayOverride}}
	plan, hash, err := buildFixturePlan(app, version, service, declaration, component)
	if err != nil {
		t.Fatalf("build fixture plan: %v", err)
	}
	if len(plan.Components) != 1 {
		t.Fatalf("fixture plan has %d components", len(plan.Components))
	}
	for _, test := range []struct {
		name     string
		deployed *string
		pending  bool
	}{
		{name: "matches latest successful deployment", deployed: &hash, pending: false},
		{name: "changed since latest successful deployment", deployed: stringPtr("outdated"), pending: true},
		{name: "has never been deployed", deployed: nil, pending: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			usecase := Service{
				application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
				service:     serviceStoreFake{components: []model.ServiceComponent{component}},
				deployment:  deploymentStoreFake{planHash: test.deployed},
			}
			view, err := usecase.serviceView(context.Background(), "project-1", model.ServiceListItem{
				Id: service.Id, ApplicationId: service.ApplicationId, VersionId: service.VersionId,
				Status: service.Status, ApplicationName: app.Name, ApplicationCode: app.Code, ApplicationKind: app.Kind, VersionLabel: version.Label,
			})
			if err != nil {
				t.Fatal(err)
			}
			if view.EffectivePlanHash != hash || view.PendingDeploy != test.pending {
				t.Fatalf("service view = %#v, want hash %q and pending=%t", view, hash, test.pending)
			}
			if len(view.ComponentDefinitions) != 1 || view.ComponentDefinitions[0].Image != declaration.Image {
				t.Fatalf("component definitions = %#v, want declaration image %q", view.ComponentDefinitions, declaration.Image)
			}
			if len(view.EffectiveComponents) != 1 || len(view.EffectiveComponents[0].Endpoints) != 1 {
				t.Fatalf("effective components = %#v", view.EffectiveComponents)
			}
			endpoint := view.EffectiveComponents[0].Endpoints[0]
			if endpoint.Protocol != "http" || endpoint.ContainerPort != 8080 || endpoint.Mode != mode || endpoint.ListenPort == nil || *endpoint.ListenPort != listenPort {
				t.Fatalf("effective endpoint = %#v", endpoint)
			}
		})
	}
}

func TestServiceViewReportsActiveDeploymentSeparatelyFromServiceStatus(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	usecase := Service{
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service:     serviceStoreFake{components: []model.ServiceComponent{component}},
		deployment:  deploymentStoreFake{active: true},
	}
	view, err := usecase.serviceView(context.Background(), "project-1", model.ServiceListItem{
		Id: service.Id, ApplicationId: service.ApplicationId, VersionId: service.VersionId,
		Status: service.Status, ApplicationName: app.Name, ApplicationCode: app.Code, ApplicationKind: app.Kind, VersionLabel: version.Label,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !view.ActiveDeployment || view.Service.Status != status.ServiceStatusStopped {
		t.Fatalf("service view must expose operation state separately: %#v", view)
	}
}

func TestServiceViewWithGatewayEndpointDoesNotRequireGateway(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	declaration.Endpoints = []model.VersionComponentEndpoint{{Protocol: "http", ContainerPort: 80, Mode: "gateway"}}
	_, hash, err := buildFixturePlan(app, version, service, declaration, component)
	if err != nil {
		t.Fatalf("build fixture plan: %v", err)
	}
	usecase := Service{
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service:     serviceStoreFake{components: []model.ServiceComponent{component}},
		deployment:  deploymentStoreFake{planHash: &hash},
	}

	view, err := usecase.serviceView(context.Background(), "project-1", model.ServiceListItem{
		Id: service.Id, ApplicationId: service.ApplicationId, VersionId: service.VersionId,
		Status: service.Status, ApplicationName: app.Name, ApplicationCode: app.Code, ApplicationKind: app.Kind, VersionLabel: version.Label,
	})
	if err != nil {
		t.Fatalf("service view must not require a gateway: %v", err)
	}
	if view.EffectivePlanHash != hash || view.PendingDeploy {
		t.Fatalf("service view = %#v, want hash %q and pending=false", view, hash)
	}
}

func TestGetServiceComponentReturnsVersionAndServiceComponentValues(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	usecase := Service{
		project:     serviceCreateProjectFake{},
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service:     serviceStoreFake{service: service, component: component},
	}
	detail, err := usecase.GetServiceComponent(context.Background(), "user-1", "project-1", service.Id, component.Id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ServiceComponent.Id != component.Id || detail.VersionComponent.Id != declaration.Id {
		t.Fatalf("component detail lost source views: %#v", detail)
	}
	if len(detail.ServiceComponent.Env) != 1 || detail.ServiceComponent.Env[0].Value == nil || *detail.ServiceComponent.Env[0].Value != "runtime-value" {
		t.Fatalf("service component values = %#v", detail.ServiceComponent)
	}
}

func TestGetServiceComponentDoesNotResolveServiceEnvironment(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	declaration.Env[0].Value = "${SHARED_VALUE}"
	component.Env = nil
	usecase := Service{
		project:     serviceCreateProjectFake{},
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service: serviceStoreFake{
			service: service, component: component,
			env: []model.ServiceEnv{{Key: "SHARED_VALUE", Value: "from-service"}},
		},
	}
	detail, err := usecase.GetServiceComponent(context.Background(), "user-1", "project-1", service.Id, component.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.ServiceComponent.Env) != 0 {
		t.Fatalf("service value must not become a component overlay: %#v", detail.ServiceComponent.Env)
	}
	if len(detail.VersionComponent.Env) != 1 || detail.VersionComponent.Env[0].Value != "${SHARED_VALUE}" {
		t.Fatalf("version component values = %#v", detail.VersionComponent.Env)
	}
}

func TestGetServiceComponentReturnsSourceValuesWithoutResolvingEnvironment(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	declaration.Env[0].Value = "${MYSQL_DATABASE:?required}"
	component.Env = nil
	usecase := Service{
		project:     serviceCreateProjectFake{},
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service:     serviceStoreFake{service: service, component: component},
	}

	detail, err := usecase.GetServiceComponent(context.Background(), "user-1", "project-1", service.Id, component.Id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ServiceComponent.Id != component.Id || detail.VersionComponent.Id != declaration.Id {
		t.Fatalf("component detail = %#v", detail)
	}
}

func TestServiceViewAllowsMissingRequiredServiceEnvironment(t *testing.T) {
	service, app, version, declaration, component := serviceViewFixture()
	declaration.Env[0].Value = "${REQUIRED_VALUE:?required}"
	component.Env = nil
	usecase := Service{
		application: serviceApplicationFake{app: app, version: version, declarations: []model.VersionComponent{declaration}},
		service:     serviceStoreFake{components: []model.ServiceComponent{component}},
		deployment:  deploymentStoreFake{},
	}
	view, err := usecase.serviceView(context.Background(), "project-1", model.ServiceListItem{
		Id: service.Id, ApplicationId: service.ApplicationId, VersionId: service.VersionId,
		Status: service.Status, ApplicationName: app.Name, ApplicationCode: app.Code, ApplicationKind: app.Kind, VersionLabel: version.Label,
	})
	if err != nil {
		t.Fatalf("service view must remain accessible: %v", err)
	}
	if !view.PendingDeploy || !strings.Contains(view.EffectiveError, "requires service environment REQUIRED_VALUE") {
		t.Fatalf("service view must report the missing environment: %#v", view)
	}
}

func TestNormalizeServiceEnv(t *testing.T) {
	items, err := normalizeServiceEnv([]model.ServiceEnv{{Key: " SHARED_VALUE ", Value: "value"}})
	if err != nil || len(items) != 1 || items[0].Key != "SHARED_VALUE" {
		t.Fatalf("normalized environment = %#v, %v", items, err)
	}
	for _, input := range [][]model.ServiceEnv{
		{{Key: ""}},
		{{Key: "invalid.key"}},
		{{Key: "VALUE"}, {Key: "VALUE"}},
	} {
		if _, err := normalizeServiceEnv(input); err == nil {
			t.Fatalf("environment %#v must be rejected", input)
		}
	}
}

func TestNormalizeOverlayAcceptsAbsoluteHostPathMountSource(t *testing.T) {
	source := "D:/var/lib/pomelo-models/bge-m3"
	sourceIsHostPath := true
	component := model.ServiceComponent{Mounts: []model.ServiceComponentMount{{
		Target: "/models", Source: &source, SourceIsHostPath: &sourceIsHostPath, State: model.ServiceComponentOverlayOverride,
	}}}
	declaration := model.VersionComponent{Name: "tei", Mounts: []model.VersionComponentMount{{
		SourceType: "directory", Source: "./models/bge-m3", Target: "/models",
	}}}
	if err := normalizeOverlay(&component, declaration); err != nil {
		t.Fatalf("normalizeOverlay() error = %v", err)
	}
	if len(component.Mounts) != 1 || component.Mounts[0].SourceIsHostPath == nil || !*component.Mounts[0].SourceIsHostPath {
		t.Fatalf("mount overlay = %#v", component.Mounts)
	}
}

func TestRemapMountOverridePreservesEqualValuesAndRejectsChangedType(t *testing.T) {
	source := "./config"
	content := "same"
	disabled := false
	component := model.ServiceComponent{ComponentName: "web", Mounts: []model.ServiceComponentMount{{Target: "/config", State: model.ServiceComponentOverlayOverride, Source: &source, Content: &content, IgnoreIfExists: &disabled}}}
	declaration := model.VersionComponent{Id: "version-one", Name: "web", Mounts: []model.VersionComponentMount{{Target: "/config", SourceType: "controlled_file", Source: source, Content: content, Mode: "0644"}}}
	components := []model.ServiceComponent{component}
	if err := remapServiceComponents(components, []model.VersionComponent{declaration}); err != nil {
		t.Fatal(err)
	}
	if len(components[0].Mounts) != 1 || components[0].Mounts[0].Content == nil || components[0].Mounts[0].IgnoreIfExists == nil || components[0].Mounts[0].Source == nil {
		t.Fatalf("explicit equal overrides lost: %#v", components[0].Mounts)
	}
	declaration.Id = "version-two"
	declaration.Mounts[0].SourceType = "directory"
	declaration.Mounts[0].Mode = ""
	declaration.Mounts[0].Content = ""
	if err := remapServiceComponents(components, []model.VersionComponent{declaration}); err == nil {
		t.Fatal("accepted a controlled-file override for a directory")
	}
}

func TestNormalizeOverlayAcceptsAbsoluteLogicalMountSource(t *testing.T) {
	source := "D:/var/lib/pomelo-models/bge-m3"
	sourceIsHostPath := false
	component := model.ServiceComponent{Mounts: []model.ServiceComponentMount{{
		Target: "/models", Source: &source, SourceIsHostPath: &sourceIsHostPath, State: model.ServiceComponentOverlayOverride,
	}}}
	declaration := model.VersionComponent{Name: "tei", Mounts: []model.VersionComponentMount{{
		SourceType: "directory", Source: "./models/bge-m3", Target: "/models",
	}}}
	err := normalizeOverlay(&component, declaration)
	if err != nil {
		t.Fatalf("normalizeOverlay() error = %v", err)
	}
	if len(component.Mounts) != 1 || component.Mounts[0].Source == nil || *component.Mounts[0].Source != source || component.Mounts[0].SourceIsHostPath == nil || *component.Mounts[0].SourceIsHostPath {
		t.Fatalf("absolute logical mount overlay = %#v", component.Mounts)
	}
}

func TestRemapServiceComponentsKeepsMountOverlayWithItsTargetAfterReorder(t *testing.T) {
	overrideSource := "/srv/runtime-data"
	overrideSourceIsHostPath := true
	mappings := []model.ServiceComponent{{
		Id: "service-component-1", ServiceId: "service-1", SourceVersionComponentId: "component-v1", ComponentName: "web",
		Mounts: []model.ServiceComponentMount{{Target: "/data", Source: &overrideSource, SourceIsHostPath: &overrideSourceIsHostPath, State: model.ServiceComponentOverlayOverride}},
	}}
	declarations := []model.VersionComponent{{
		Id: "component-v2", Name: "web", Image: "nginx:latest",
		Mounts: []model.VersionComponentMount{
			{SourceType: "directory", Source: "./cache", Target: "/cache"},
			{SourceType: "directory", Source: "./data", Target: "/data"},
		},
	}}

	if err := remapServiceComponents(mappings, declarations); err != nil {
		t.Fatal(err)
	}
	if mappings[0].SourceVersionComponentId != "component-v2" {
		t.Fatalf("component was not remapped: %#v", mappings[0])
	}
	plan, _, err := model.BuildEffectiveServicePlan(
		model.Application{Id: "app-1", Code: "example", Kind: status.ApplicationKindStandard},
		model.Version{Id: "version-v2", ApplicationId: "app-1"},
		model.Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-v2"},
		declarations,
		mappings,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Components[0].Mounts[0].Target != "/cache" || plan.Components[0].Mounts[0].Source != "./cache" {
		t.Fatalf("cache mount received the data overlay: %#v", plan.Components[0].Mounts)
	}
	if plan.Components[0].Mounts[1].Target != "/data" || plan.Components[0].Mounts[1].Source != overrideSource {
		t.Fatalf("data mount lost its overlay: %#v", plan.Components[0].Mounts)
	}
}

type countingProjectReader struct {
	projectCalls int
	memberCalls  int
}

func (r *countingProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	r.projectCalls++
	return model.Project{Id: id}, nil
}

func (r *countingProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	r.memberCalls++
	return true, nil
}

type countingApplicationReader struct {
	app           model.Application
	version       model.Version
	declarations  []model.VersionComponent
	appCalls      int
	versionCalls  int
	compDeclCalls int
}

func (r *countingApplicationReader) Application(_ context.Context, _, _ string) (model.Application, error) {
	r.appCalls++
	return r.app, nil
}

func (r *countingApplicationReader) Version(_ context.Context, _, _ string) (model.Version, error) {
	r.versionCalls++
	return r.version, nil
}

func (r *countingApplicationReader) VersionComponentsByVersion(_ context.Context, _, _ string) ([]model.VersionComponent, error) {
	r.compDeclCalls++
	return r.declarations, nil
}

func (r *countingApplicationReader) VersionComponentsByVersions(_ context.Context, _ string, versionIds []string) (map[string][]model.VersionComponent, error) {
	r.compDeclCalls++
	out := make(map[string][]model.VersionComponent, len(versionIds))
	for _, id := range versionIds {
		out[id] = r.declarations
	}
	return out, nil
}

type spyServiceLifecycleStore struct {
	repository.ServiceStore
	service            model.Service
	components         []model.ServiceComponent
	created            model.Service
	updated            model.Service
	serviceCalls       int
	codeLookupCalls    int
	listItemCalls      int
	envCalls           int
	updateConfigCalls  int
	createWithCompCall int
}

func (s *spyServiceLifecycleStore) Service(context.Context, string, string) (model.Service, error) {
	s.serviceCalls++
	return s.service, nil
}

func (s *spyServiceLifecycleStore) ServiceByProjectAndCode(context.Context, string, string) (model.Service, error) {
	s.codeLookupCalls++
	return model.Service{}, repository.ErrNotFound
}

func (s *spyServiceLifecycleStore) CreateServiceWithComponents(_ context.Context, _ string, svc model.Service, components []model.ServiceComponent) error {
	s.createWithCompCall++
	s.created = svc
	s.components = components
	return nil
}

func (s *spyServiceLifecycleStore) UpdateServiceConfiguration(_ context.Context, _ string, svc model.Service, components []model.ServiceComponent) error {
	s.updateConfigCalls++
	s.updated = svc
	s.components = components
	return nil
}

func (s *spyServiceLifecycleStore) ServiceListItem(context.Context, string, string) (model.ServiceListItem, error) {
	s.listItemCalls++
	return model.ServiceListItem{
		Id: s.created.Id, ProjectId: s.created.ProjectId, ApplicationId: s.created.ApplicationId,
		Code: s.created.Code, VersionId: s.created.VersionId, Status: s.created.Status,
	}, nil
}

func (s *spyServiceLifecycleStore) ServiceEnvByService(context.Context, string, string) ([]model.ServiceEnv, error) {
	s.envCalls++
	return nil, nil
}

func (s *spyServiceLifecycleStore) ServiceComponentsByService(context.Context, string, string) ([]model.ServiceComponent, error) {
	return append([]model.ServiceComponent(nil), s.components...), nil
}

type spyDeploymentStore struct {
	repository.DeploymentStore
	activeCalls int
	hashCalls   int
}

func (s *spyDeploymentStore) HasActiveDeployment(context.Context, string, string) (bool, error) {
	s.activeCalls++
	return false, nil
}

func (s *spyDeploymentStore) LatestSuccessfulDeploymentPlanHash(context.Context, string, string) (*string, error) {
	s.hashCalls++
	return nil, nil
}

func TestCreateServiceValidatesAndChecksConflictsOnce(t *testing.T) {
	projects := &countingProjectReader{}
	apps := &countingApplicationReader{
		app:          model.Application{Id: "app-1", Code: "demo"},
		version:      model.Version{Id: "ver-1", ApplicationId: "app-1"},
		declarations: []model.VersionComponent{{Id: "vc-1", Name: "web", Image: "nginx:latest"}},
	}
	store := &spyServiceLifecycleStore{}
	usecase := New(projects, apps, store, nil).WithTransactionRunner(serviceTestTxRunner{})

	view, err := usecase.CreateService(context.Background(), "user-1", "project-1", servicedto.ServiceCreateInput{
		ApplicationId: "app-1", VersionId: "ver-1", Code: "demo-main",
	})
	if err != nil {
		t.Fatalf("CreateService() error = %v", err)
	}
	if view.Service.Code != "demo-main" || store.createWithCompCall != 1 {
		t.Fatalf("created service = %+v, calls = %d", view.Service, store.createWithCompCall)
	}
	if projects.projectCalls != 1 || projects.memberCalls != 1 {
		t.Fatalf("project checks = (%d, %d), want (1, 1)", projects.projectCalls, projects.memberCalls)
	}
	if apps.appCalls != 1 || apps.versionCalls != 1 || apps.compDeclCalls != 1 {
		t.Fatalf("application/version queries = (%d, %d, %d), want (1, 1, 1)", apps.appCalls, apps.versionCalls, apps.compDeclCalls)
	}
	if store.codeLookupCalls != 1 {
		t.Fatalf("ServiceByProjectAndCode calls = %d, want 1", store.codeLookupCalls)
	}
}

func TestSelectServiceDeploymentVersionSkipsServiceViewEnrichment(t *testing.T) {
	projects := &countingProjectReader{}
	apps := &countingApplicationReader{
		version:      model.Version{Id: "ver-2", ApplicationId: "app-1"},
		declarations: []model.VersionComponent{{Id: "vc-2", Name: "web", Image: "nginx:2"}},
	}
	store := &spyServiceLifecycleStore{
		service: model.Service{Id: "svc-1", ProjectId: "project-1", ApplicationId: "app-1", VersionId: "ver-1", Code: "demo-main", Status: status.ServiceStatusStopped},
		components: []model.ServiceComponent{{
			Id: "sc-1", ServiceId: "svc-1", SourceVersionComponentId: "vc-1", ComponentName: "web", Status: "active",
		}},
	}
	deployments := &spyDeploymentStore{}
	usecase := New(projects, apps, store, deployments)

	selected, err := usecase.SelectServiceDeploymentVersion(context.Background(), "user-1", "project-1", "svc-1", "ver-2")
	if err != nil {
		t.Fatalf("SelectServiceDeploymentVersion() error = %v", err)
	}
	if selected.VersionId != "ver-2" || store.updateConfigCalls != 1 || store.updated.VersionId != "ver-2" {
		t.Fatalf("selected service = %+v, updated = %+v", selected, store.updated)
	}
	if store.serviceCalls != 1 {
		t.Fatalf("Service calls = %d, want 1 (no trailing re-fetch)", store.serviceCalls)
	}
	if store.listItemCalls != 0 || store.envCalls != 0 || deployments.activeCalls != 0 || deployments.hashCalls != 0 || apps.appCalls != 0 {
		t.Fatalf("SelectServiceDeploymentVersion triggered view enrichment: listItem=%d env=%d active=%d hash=%d app=%d",
			store.listItemCalls, store.envCalls, deployments.activeCalls, deployments.hashCalls, apps.appCalls)
	}
}

func TestRemapServiceComponentsRejectsMissingMountTarget(t *testing.T) {
	deleted := model.ServiceComponentOverlayDeleted
	mappings := []model.ServiceComponent{{
		Id: "service-component-1", ServiceId: "service-1", SourceVersionComponentId: "component-v1", ComponentName: "web",
		Mounts: []model.ServiceComponentMount{{Target: "/removed", State: deleted}},
	}}
	declarations := []model.VersionComponent{{
		Id: "component-v2", Name: "web", Image: "nginx:latest",
		Mounts: []model.VersionComponentMount{{SourceType: "directory", Source: "./data", Target: "/data"}},
	}}

	err := remapServiceComponents(mappings, declarations)
	if err == nil || !strings.Contains(err.Error(), "mount target /removed is not declared") {
		t.Fatalf("remap error = %v, want missing target rejection", err)
	}
	if mappings[0].SourceVersionComponentId != "component-v1" {
		t.Fatalf("failed remap must not update source declaration: %#v", mappings[0])
	}
}

func serviceViewFixture() (model.Service, model.Application, model.Version, model.VersionComponent, model.ServiceComponent) {
	baseValue, overrideValue := "version-value", "runtime-value"
	service := model.Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1", Status: status.ServiceStatusStopped}
	app := model.Application{Id: "app-1", Name: "Example", Code: "example", Kind: status.ApplicationKindStandard}
	version := model.Version{Id: "version-1", ApplicationId: "app-1", Label: "v1"}
	declaration := model.VersionComponent{Id: "component-1", VersionId: version.Id, Name: "web", Image: "nginx:latest", Env: []model.VersionComponentEnv{{Key: "APP_VALUE", Value: baseValue}}}
	component := model.ServiceComponent{
		Id: "service-component-1", ServiceId: service.Id, SourceVersionComponentId: declaration.Id, ComponentName: declaration.Name,
		Env: []model.ServiceComponentEnv{{Key: "APP_VALUE", Value: &overrideValue, State: model.ServiceComponentOverlayOverride}},
	}
	return service, app, version, declaration, component
}

func buildFixturePlan(app model.Application, version model.Version, service model.Service, declaration model.VersionComponent, component model.ServiceComponent) (model.EffectiveServicePlan, string, error) {
	return model.BuildEffectiveServicePlan(app, version, service, []model.VersionComponent{declaration}, []model.ServiceComponent{component}, nil, nil)
}

func TestListServicesUsesBatchQueriesWithoutRedundantAppOrVersionLoads(t *testing.T) {
	ctx := context.Background()
	appStore := &batchListApplicationStore{
		declarations: []model.VersionComponent{{Id: "vc-1", VersionId: "ver-1", Name: "web", Image: "nginx:1.26"}},
	}
	svcStore := &batchListServiceStore{
		page: repository.Page[model.ServiceListItem]{
			Items: []model.ServiceListItem{
				{Id: "svc-1", ProjectId: "proj-1", ApplicationId: "app-1", ApplicationName: "Demo", ApplicationCode: "demo", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-1", VersionLabel: "v1", Code: "demo-a", Status: status.ServiceStatusRunning},
				{Id: "svc-2", ProjectId: "proj-1", ApplicationId: "app-1", ApplicationName: "Demo", ApplicationCode: "demo", ApplicationKind: status.ApplicationKindStandard, VersionId: "ver-1", VersionLabel: "v1", Code: "demo-b", Status: status.ServiceStatusStopped},
			},
			Total: 2, Page: 1, PerPage: 20,
		},
		components: map[string][]model.ServiceComponent{
			"svc-1": {{Id: "sc-1", ServiceId: "svc-1", SourceVersionComponentId: "vc-1", ComponentName: "web"}},
			"svc-2": {{Id: "sc-2", ServiceId: "svc-2", SourceVersionComponentId: "vc-1", ComponentName: "web"}},
		},
	}
	depStore := &batchListDeploymentStore{
		active: map[string]bool{"svc-1": true},
		hashes: map[string]string{"svc-1": "stale-hash"},
	}
	svc := New(projectReaderFake{}, appStore, svcStore, depStore)
	page, err := svc.ListServices(ctx, "user-1", servicedto.ServiceListInput{ProjectId: "proj-1", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("ListServices() error = %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if appStore.applicationCalls != 0 || appStore.versionCalls != 0 {
		t.Fatalf("unexpected redundant loads: app=%d version=%d", appStore.applicationCalls, appStore.versionCalls)
	}
	if appStore.batchVersionCalls != 1 || len(appStore.lastBatchVersionIds) != 1 || appStore.lastBatchVersionIds[0] != "ver-1" {
		t.Fatalf("expected 1 deduplicated VersionComponentsByVersions call, got count=%d ids=%v", appStore.batchVersionCalls, appStore.lastBatchVersionIds)
	}
	if svcStore.batchEnvCalls != 1 || svcStore.batchComponentCalls != 1 || depStore.batchActiveCalls != 1 || depStore.batchHashCalls != 1 {
		t.Fatalf("expected O(1) batch calls: env=%d comp=%d active=%d hash=%d", svcStore.batchEnvCalls, svcStore.batchComponentCalls, depStore.batchActiveCalls, depStore.batchHashCalls)
	}
	if !page.Items[0].ActiveDeployment || page.Items[1].ActiveDeployment {
		t.Fatalf("unexpected active flags: %+v %+v", page.Items[0].ActiveDeployment, page.Items[1].ActiveDeployment)
	}
}

type batchListApplicationStore struct {
	applicationReader
	declarations        []model.VersionComponent
	applicationCalls    int
	versionCalls        int
	batchVersionCalls   int
	lastBatchVersionIds []string
}

func (f *batchListApplicationStore) Application(context.Context, string, string) (model.Application, error) {
	f.applicationCalls++
	return model.Application{}, nil
}

func (f *batchListApplicationStore) Version(context.Context, string, string) (model.Version, error) {
	f.versionCalls++
	return model.Version{}, nil
}

func (f *batchListApplicationStore) VersionComponentsByVersions(_ context.Context, _ string, versionIds []string) (map[string][]model.VersionComponent, error) {
	f.batchVersionCalls++
	f.lastBatchVersionIds = append([]string(nil), versionIds...)
	out := make(map[string][]model.VersionComponent, len(versionIds))
	for _, id := range versionIds {
		out[id] = f.declarations
	}
	return out, nil
}

type projectReaderFake struct{}

func (projectReaderFake) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "proj-1"}, nil
}

func (projectReaderFake) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type batchListServiceStore struct {
	repository.ServiceStore
	page                repository.Page[model.ServiceListItem]
	components          map[string][]model.ServiceComponent
	batchEnvCalls       int
	batchComponentCalls int
}

func (f *batchListServiceStore) ListServicesByProject(context.Context, string, string, string, string, int, int) (repository.Page[model.ServiceListItem], error) {
	return f.page, nil
}

func (f *batchListServiceStore) ServiceEnvByServices(context.Context, string, []string) (map[string][]model.ServiceEnv, error) {
	f.batchEnvCalls++
	return map[string][]model.ServiceEnv{}, nil
}

func (f *batchListServiceStore) ServiceComponentsByServices(context.Context, string, []string) (map[string][]model.ServiceComponent, error) {
	f.batchComponentCalls++
	return f.components, nil
}

type batchListDeploymentStore struct {
	repository.DeploymentStore
	active           map[string]bool
	hashes           map[string]string
	batchActiveCalls int
	batchHashCalls   int
}

func (f *batchListDeploymentStore) ActiveDeploymentServiceIds(context.Context, string, []string) (map[string]bool, error) {
	f.batchActiveCalls++
	return f.active, nil
}

func (f *batchListDeploymentStore) LatestSuccessfulDeploymentPlanHashes(context.Context, string, []string) (map[string]string, error) {
	f.batchHashCalls++
	return f.hashes, nil
}

func stringPtr(value string) *string {
	return &value
}
