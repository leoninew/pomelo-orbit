package deploymentsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	logdto "github.com/leoninew/pomelo-orbit/internal/application/logstream/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestApplicationStatusReturnsNoContainersBeforeFirstDeployment(t *testing.T) {
	service, store := newRuntimeQueryService()
	store.service.Status = status.ServiceStatusStopped
	workspace := testWorkspace(t.TempDir())
	service.runtime = workspace
	inspector := &runtimeInspectorFake{}
	service.inspector = inspector
	service.targetResolver = staticTargetResolver{target: testSSHTarget("project-1")}

	containers, err := service.ApplicationStatus(context.Background(), "user-1", "project-1", "app-1", deploymentdto.ServiceTargetInput{
		ServiceId: "service-1",
	})
	if err != nil {
		t.Fatalf("ApplicationStatus returned error: %v", err)
	}
	if len(containers) != 0 {
		t.Fatalf("containers = %+v, want none", containers)
	}
	if len(inspector.scopes) != 0 {
		t.Fatal("status query must not run without a deployment workspace")
	}
}

func TestApplicationLogStreamWaitsBeforeFirstDeployment(t *testing.T) {
	service, store, _ := newContainerStreamService()
	store.service.Status = status.ServiceStatusStopped
	store.service.RuntimeDirectory, store.service.RuntimeTargetRevision = "", 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := service.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
	if err != nil {
		t.Fatalf("OpenApplicationLogStream returned error: %v", err)
	}
	var event logdto.Event
	_ = stream.Run(ctx, func(next logdto.Event) error { event = next; cancel(); return nil })
	if event.Type != "waiting" {
		t.Fatalf("event = %+v, want waiting", event)
	}
}

func TestComposePreviewsDoNotRequireConfiguredProjectEnvironment(t *testing.T) {
	projectId := "project-1"
	store := &runtimeQueryStore{
		application: model.Application{Id: "app-1", ProjectId: &projectId, Code: "demo", Kind: status.ApplicationKindStandard},
		service:     model.Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1", Code: "demo-default"},
		version:     model.Version{Id: "version-1", ApplicationId: "app-1"},
		components: []model.VersionComponent{{
			Id: "component-1", VersionId: "version-1", Name: "web", Image: "nginx:latest",
			Mounts: []model.VersionComponentMount{{SourceType: "directory", Source: "./data", Target: "/var/lib/app"}},
		}},
		serviceComponents: []model.ServiceComponent{{
			Id: "service-component-1", ServiceId: "service-1", SourceVersionComponentId: "component-1", ComponentName: "web",
		}},
	}
	service := Service{
		project:            store,
		application:        store,
		service:            store,
		deployment:         store,
		targetResolver:     staticTargetResolver{err: errors.New("Project environment is unavailable")},
		gatewayCoordinator: &gatewayDeploymentCoordinatorFake{gateway: &model.GatewayConfig{NetworkName: "traefik"}},
	}

	servicePreview, err := service.PreviewService(context.Background(), "user-1", projectId, "service-1", deploymentdto.PreviewComposeInput{})
	if err != nil {
		t.Fatalf("PreviewService returned error: %v", err)
	}
	if !strings.Contains(servicePreview, "./data:/var/lib/app") {
		t.Fatalf("PreviewService did not render relative mount:\n%s", servicePreview)
	}

	versionPreview, err := service.PreviewVersion(context.Background(), "user-1", projectId, "version-1", deploymentdto.PreviewComposeInput{})
	if err != nil {
		t.Fatalf("PreviewVersion returned error: %v", err)
	}
	if !strings.Contains(versionPreview, "./data:/var/lib/app") {
		t.Fatalf("PreviewVersion did not render relative mount:\n%s", versionPreview)
	}
}

func TestGatewayComposePreviewPreparesManagedSettings(t *testing.T) {
	plan := testGatewayEnrichmentPlan("dns", "ops@example.test")
	plan.Components[0].Image = "traefik:3.6"
	plan.Components[0].Mounts = plan.Components[0].Mounts[:1]
	service := Service{
		gatewayCoordinator: &gatewayDeploymentCoordinatorFake{gateway: plan.Gateway},
		dnsConfig:          staticDNSConfigReader{token: "preview-token"},
	}
	plan.Gateway = nil
	compose, err := service.renderComposePreview(context.Background(), "project-1", plan.Application, plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CF_DNS_API_TOKEN: preview-token", "./gateway/dynamic:/etc/traefik/dynamic:ro", "./gateway/acme:/letsencrypt"} {
		if !strings.Contains(compose, want) {
			t.Fatalf("preview missing %q:\n%s", want, compose)
		}
	}
}

type staticDNSConfigReader struct {
	token string
}

func (r staticDNSConfigReader) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: r.token}, nil
}

func newRuntimeQueryService() (Service, *runtimeQueryStore) {
	projectId := "project-1"
	store := &runtimeQueryStore{
		application: model.Application{Id: "app-1", ProjectId: &projectId, Code: "demo", Kind: status.ApplicationKindStandard},
		service:     model.Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1", Code: "demo-default"},
	}
	return NewCommandService(store, store, store, store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, lifecycleCommandsFake{}), store
}

type runtimeQueryStore struct {
	repository.ProjectReader
	repository.ApplicationStore
	repository.ServiceStore
	repository.DeploymentStore
	application       model.Application
	service           model.Service
	version           model.Version
	components        []model.VersionComponent
	serviceComponents []model.ServiceComponent
	serviceEnv        []model.ServiceEnv
}

func (s *runtimeQueryStore) ServiceEnvByService(_ context.Context, _, _ string) ([]model.ServiceEnv, error) {
	return s.serviceEnv, nil
}

func (s *runtimeQueryStore) GatewayConfig(context.Context, string) (model.GatewayConfig, error) {
	return model.GatewayConfig{}, repository.ErrNotFound
}

func (s *runtimeQueryStore) DNSConfigByProject(context.Context, string) (model.ProjectDNSConfig, error) {
	return model.ProjectDNSConfig{}, repository.ErrNotFound
}

func (s *runtimeQueryStore) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project-1"}, nil
}

func (s *runtimeQueryStore) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func (s *runtimeQueryStore) Application(context.Context, string, string) (model.Application, error) {
	return s.application, nil
}

func (s *runtimeQueryStore) Version(_ context.Context, _ string, id string) (model.Version, error) {
	if s.version.Id != id {
		return model.Version{}, repository.ErrNotFound
	}
	return s.version, nil
}

func (s *runtimeQueryStore) VersionComponentsByVersion(_ context.Context, _ string, versionId string) ([]model.VersionComponent, error) {
	if s.version.Id != versionId {
		return nil, repository.ErrNotFound
	}
	return s.components, nil
}

func (s *runtimeQueryStore) Service(context.Context, string, string) (model.Service, error) {
	return s.service, nil
}

func (s *runtimeQueryStore) ListServicesByApplication(context.Context, string, string) ([]model.Service, error) {
	return []model.Service{s.service}, nil
}

func (s *runtimeQueryStore) ServiceComponentsByService(context.Context, string, string) ([]model.ServiceComponent, error) {
	return s.serviceComponents, nil
}

func (s *runtimeQueryStore) CreateDeployment(context.Context, string, model.Deployment) error {
	return nil
}

func (s *runtimeQueryStore) HasActiveDeployment(context.Context, string, string) (bool, error) {
	return false, nil
}

func TestApplyContainerComponentIds(t *testing.T) {
	t.Parallel()
	containers := []deploymentdto.RuntimeContainer{
		{Service: "web"},
		{Service: "worker"},
	}

	applyContainerComponentIds(containers, "version-1", map[string]string{
		"web": "component-web",
	})

	if got, want := containers[0].VersionId, "version-1"; got != want {
		t.Fatalf("VersionId: got %q want %q", got, want)
	}
	if got, want := containers[0].ComponentId, "component-web"; got != want {
		t.Fatalf("ComponentId: got %q want %q", got, want)
	}
	if got, want := containers[1].VersionId, "version-1"; got != want {
		t.Fatalf("VersionId: got %q want %q", got, want)
	}
	if containers[1].ComponentId != "" {
		t.Fatalf("unexpected ComponentId for %+v", containers[1])
	}
}

func (s *runtimeQueryStore) UpdateServiceDeploymentDirectory(_ context.Context, _, _, directory string, revision int64) error {
	s.service.DeploymentDirectory, s.service.DirectoryTargetRevision = directory, revision
	return nil
}
func (s *runtimeQueryStore) BindServiceRuntimeDirectory(_ context.Context, _, _, deploymentId, directory string, revision int64) (bool, error) {
	if s.service.CurrentDeploymentId == nil || *s.service.CurrentDeploymentId != deploymentId {
		return false, nil
	}
	s.service.RuntimeDirectory, s.service.RuntimeTargetRevision = directory, revision
	return true, nil
}

func (s *runtimeQueryStore) SetServiceCurrentDeployment(_ context.Context, _, _, deploymentId string) error {
	s.service.CurrentDeploymentId = &deploymentId
	return nil
}
func (s *runtimeQueryStore) DirectoryServices(context.Context, string) ([]model.Service, error) {
	return []model.Service{s.service}, nil
}
