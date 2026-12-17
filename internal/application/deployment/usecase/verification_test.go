package deploymentsvc

import (
	"context"
	"reflect"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRuntimeConfigurationDifferencesUseServiceAndImageFacts(t *testing.T) {
	expected := map[string]string{"api": "api:v1", "worker": "worker:v1"}
	for _, tc := range []struct {
		name       string
		actual     map[string]string
		containers []deploymentdto.RuntimeContainer
		want       []string
	}{
		{"consistent", expected, []deploymentdto.RuntimeContainer{{Service: "api"}, {Service: "worker"}}, []string{}},
		{"missing service", map[string]string{"api": "api:v1"}, []deploymentdto.RuntimeContainer{{Service: "api"}}, []string{"Compose config is missing expected service worker"}},
		{"missing container", expected, []deploymentdto.RuntimeContainer{{Service: "api"}}, []string{"Docker has no running container for expected service worker"}},
		{"changed or missing image", map[string]string{"api": "api:v2", "worker": ""}, []deploymentdto.RuntimeContainer{{Service: "api"}, {Service: "worker"}}, []string{"service api image differs between preview and Compose config", "service worker image differs between preview and Compose config"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := compareRuntimeServices(expected, tc.actual, tc.containers); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("differences=%v want=%v", got, tc.want)
			}
		})
	}
}

type sessionCountingWorkspace struct {
	*workspaceFake
	sessionsOpened int
	sessionsClosed int
	dirChecks      int
}

func (w *sessionCountingWorkspace) OpenSession(ctx context.Context, _ environmentport.Target) (context.Context, func(), error) {
	w.sessionsOpened++
	return ctx, func() { w.sessionsClosed++ }, nil
}

func (w *sessionCountingWorkspace) ServiceDirExists(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (bool, error) {
	w.dirChecks++
	return w.workspaceFake.ServiceDirExists(ctx, target, location)
}

type verificationInspectorFake struct {
	runtimeInspectorFake
	configYAML string
}

func (f *verificationInspectorFake) Config(context.Context, deploymentport.RuntimeScope) (string, error) {
	return f.configYAML, nil
}

func (f *verificationInspectorFake) ConfigurationServices(yamlText string) (map[string]string, error) {
	if strings.Contains(yamlText, "traefik:") {
		return map[string]string{"web": "nginx:traefik", "worker": "worker:traefik"}, nil
	}
	return map[string]string{"web": "nginx:latest", "worker": "worker:latest"}, nil
}

type verificationCountingStore struct {
	*runtimeQueryStore
	deployment      model.Deployment
	projectCalls    int
	membershipCalls int
}

func (s *verificationCountingStore) Project(context.Context, string) (model.Project, error) {
	s.projectCalls++
	return model.Project{Id: "project-1"}, nil
}
func (s *verificationCountingStore) IsProjectMember(context.Context, string, string) (bool, error) {
	s.membershipCalls++
	return true, nil
}
func (s *verificationCountingStore) Deployment(context.Context, string, string) (model.Deployment, error) {
	return s.deployment, nil
}

func TestVerifyDeploymentReusesSingleSessionAuthAndOptionsJoinTraefik(t *testing.T) {
	_, base := newRuntimeQueryService()
	base.version = model.Version{Id: "version-1", ApplicationId: "app-1"}
	base.components = []model.VersionComponent{
		{Id: "comp-web", VersionId: "version-1", Name: "web", Image: "nginx:latest"},
		{Id: "comp-worker", VersionId: "version-1", Name: "worker", Image: "worker:latest"},
	}
	base.serviceComponents = []model.ServiceComponent{
		{Id: "sc-web", ServiceId: "service-1", SourceVersionComponentId: "comp-web", ComponentName: "web"},
		{Id: "sc-worker", ServiceId: "service-1", SourceVersionComponentId: "comp-worker", ComponentName: "worker"},
	}
	base.service.RuntimeDirectory, base.service.RuntimeTargetRevision = "/custom/demo", 1
	appId, svcId, verId := "app-1", "service-1", "version-1"
	optionsJSON := `{"join_traefik_network":false}`
	store := &verificationCountingStore{
		runtimeQueryStore: base,
		deployment: model.Deployment{
			Id: "dep-1", ApplicationId: &appId, ServiceId: &svcId, VersionId: &verId,
			OperationType: "deploy", Status: status.WorkStatusRanToCompletion,
			OptionsJSON: &optionsJSON,
		},
	}
	workspace := &sessionCountingWorkspace{workspaceFake: &workspaceFake{hasServiceDir: true}}
	inspector := &verificationInspectorFake{
		runtimeInspectorFake: runtimeInspectorFake{
			observation: deploymentport.ContainerObservation{
				Containers: []deploymentdto.RuntimeContainer{
					{Id: "c1", Service: "web", State: "running"},
					{Id: "c2", Service: "worker", State: "running"},
				},
			},
			inspections: []deploymentport.ContainerInspection{
				{State: "running", Raw: "c1"},
				{State: "running", Raw: "c2"},
				{State: "running", Raw: "c1"},
				{State: "running", Raw: "c2"},
			},
		},
		configYAML: "services:\n  web:\n    image: nginx:latest\n  worker:\n    image: worker:latest\n",
	}
	service := NewCommandService(
		store, store, store, store,
		nil, nil, staticTargetResolver{target: testSSHTarget("project-1")},
		workspace, nil, nil, &gatewayDeploymentCoordinatorFake{}, nil, nil, inspector, lifecycleCommandsFake{},
	)

	res, err := service.VerifyDeployment(context.Background(), "user-1", "project-1", "app-1", "dep-1", deploymentdto.DeploymentVerificationInput{})
	if err != nil {
		t.Fatalf("VerifyDeployment error = %v", err)
	}
	if res.Conclusion != "consistent" {
		t.Fatalf("conclusion = %q differences=%v (expected join_traefik_network=false passed to preview)", res.Conclusion, res.Differences)
	}
	if store.projectCalls != 1 || store.membershipCalls != 1 {
		t.Fatalf("auth calls = (project:%d, member:%d), want (1, 1)", store.projectCalls, store.membershipCalls)
	}
	if workspace.sessionsOpened != 1 || workspace.sessionsClosed != 1 {
		t.Fatalf("sessions = (opened:%d, closed:%d), want (1, 1)", workspace.sessionsOpened, workspace.sessionsClosed)
	}
	if workspace.dirChecks != 1 {
		t.Fatalf("ServiceDirExists calls = %d, want 1", workspace.dirChecks)
	}
	// 1 for initial RuntimeComposePS + 1 for single stability sample (NOT 1 + N + 1 + N)
	if len(inspector.scopes) != 2 {
		t.Fatalf("Containers calls = %d, want 2 (no N+1 amplification)", len(inspector.scopes))
	}
	if preview, _ := res.Evidence["preview_compose"].(string); strings.Contains(preview, "traefik") {
		t.Fatalf("preview unexpectedly joined traefik network despite OptionsJSON join_traefik_network=false:\n%s", preview)
	}
}
