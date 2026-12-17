package deploymentsvc

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type authOrderGuardStore struct {
	*runtimeQueryStore
	member       bool
	serviceCalls int
	versionCalls int
}

func (s *authOrderGuardStore) IsProjectMember(context.Context, string, string) (bool, error) {
	return s.member, nil
}
func (s *authOrderGuardStore) Service(ctx context.Context, projectId, id string) (model.Service, error) {
	s.serviceCalls++
	return s.runtimeQueryStore.Service(ctx, projectId, id)
}
func (s *authOrderGuardStore) Version(ctx context.Context, projectId, id string) (model.Version, error) {
	s.versionCalls++
	return s.runtimeQueryStore.Version(ctx, projectId, id)
}

func TestServicePreviewVersionAndRuntimeTargetCheckMembershipBeforeResourceLookup(t *testing.T) {
	_, base := newRuntimeQueryService()
	store := &authOrderGuardStore{runtimeQueryStore: base, member: false}
	service := NewCommandService(store, store, store, store, nil, nil, staticTargetResolver{target: testSSHTarget("project-1")}, &workspaceFake{hasServiceDir: true}, nil, nil, nil, nil, nil, nil, lifecycleCommandsFake{})

	if _, _, err := service.serviceForUser(context.Background(), "outsider", "project-1", "service-1"); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("serviceForUser error = %v, want Forbidden", err)
	}
	if _, err := service.PreviewVersion(context.Background(), "outsider", "project-1", "version-1", deploymentdto.PreviewComposeInput{}); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("PreviewVersion error = %v, want Forbidden", err)
	}
	if _, err := service.ResolveRuntimeTarget(context.Background(), "outsider", "project-1", "service-1", false); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("ResolveRuntimeTarget error = %v, want Forbidden", err)
	}
	if store.serviceCalls != 0 || store.versionCalls != 0 {
		t.Fatalf("non-member triggered resource lookups: service=%d version=%d, want 0/0", store.serviceCalls, store.versionCalls)
	}

	if _, _, err := service.serviceForUser(context.Background(), "outsider", "", "service-1"); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("serviceForUser empty projectId error = %v, want Validation", err)
	}
	if _, err := service.PreviewVersion(context.Background(), "outsider", "", "version-1", deploymentdto.PreviewComposeInput{}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("PreviewVersion empty projectId error = %v, want Validation", err)
	}
	if _, err := service.ResolveRuntimeTarget(context.Background(), "outsider", "", "service-1", false); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("ResolveRuntimeTarget empty projectId error = %v, want Validation", err)
	}
}

func TestParseOptionalRunTimeConvertsOffsetToUTC(t *testing.T) {
	parsed, err := parseOptionalRunTime("2026-12-17T10:30:00+08:00", "date_from")
	if err != nil {
		t.Fatalf("parseOptionalRunTime error = %v", err)
	}
	if parsed == nil || parsed.Location() != time.UTC || parsed.Format(time.RFC3339) != "2026-12-17T02:30:00Z" {
		t.Fatalf("parsed = %v, want 2026-12-17T02:30:00Z", parsed)
	}
}

type memoryLogReader struct{ content []byte }

func (r memoryLogReader) Read(_ context.Context, offset int64, limit int) ([]byte, bool, error) {
	if offset >= int64(len(r.content)) {
		return nil, true, nil
	}
	end := min(offset+int64(limit), int64(len(r.content)))
	return r.content[offset:end], true, nil
}
func (memoryLogReader) Close() error { return nil }

type memoryDeploymentLogs struct {
	content map[string]string
}

func (m memoryDeploymentLogs) OpenReader(_ context.Context, serviceCode, deploymentId string) (logport.Reader, error) {
	return memoryLogReader{content: []byte(m.content[serviceCode+"/"+deploymentId])}, nil
}
func (m memoryDeploymentLogs) Read(serviceCode, deploymentId string, offset int) ([]byte, int, error) {
	data := []byte(m.content[serviceCode+"/"+deploymentId])
	if offset >= len(data) {
		return nil, len(data), nil
	}
	return data[offset:], len(data), nil
}
func (memoryDeploymentLogs) Remove(string, string) error { return nil }

var _ io.Closer = memoryLogReader{}

func TestDeploymentLogReadsWithoutWorkingDirectoryOrTargetRevisionSnapshot(t *testing.T) {
	projectId, appId, svcId := "project-1", "app-1", "service-1"
	logStore := memoryDeploymentLogs{content: map[string]string{"demo-default/dep-legacy": "hello deployment log\n"}}

	store := &deploymentDeletionStore{
		deployment: model.Deployment{
			Id: "dep-legacy", ProjectId: &projectId, ApplicationId: &appId, ServiceId: &svcId,
			Status: status.WorkStatusRanToCompletion,
		},
	}
	service := Service{
		project:    deploymentDeletionProjectStore{},
		service:    &deploymentDeletionServiceStore{service: model.Service{Id: svcId, ApplicationId: appId, Code: "demo-default"}},
		deployment: store,
		logStore:   logStore,
	}

	logResult, err := service.DeploymentLog(context.Background(), "user-1", projectId, "dep-legacy", 0)
	if err != nil || !strings.Contains(logResult.Logs, "hello deployment log") {
		t.Fatalf("DeploymentLog = %+v err=%v", logResult, err)
	}
	sub, err := service.OpenDeploymentLogStream(context.Background(), "user-1", projectId, "dep-legacy", "")
	if err != nil {
		t.Fatalf("OpenDeploymentLogStream error = %v", err)
	}
	_ = sub.Close()
}

func TestRestartApplicationAlignsVersionNotFoundComponentValidationAndGatewaySelection(t *testing.T) {
	t.Run("missing version returns 404", func(t *testing.T) {
		executor, store, _, _ := independentDeploymentTestService(t, false)
		store.version.Id = "different-version"
		service := Service{
			project: store, application: store, service: store, deployment: store,
			commands: lifecycleCommandsFake{}, dispatcher: directoryDispatcher{},
			targetResolver: executor.targetResolver, transactionRunner: testDeploymentTransaction{},
			gatewayCoordinator: &gatewayDeploymentCoordinatorFake{},
		}
		_, err := service.RestartApplication(context.Background(), "user-1", "project-1", "app-1", deploymentdto.ServiceTargetInput{ServiceId: "service-1"})
		if !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("missing version error = %v, want KindNotFound", err)
		}
	})

	t.Run("invalid component rejected", func(t *testing.T) {
		executor, store, _, _ := independentDeploymentTestService(t, false)
		store.components[0].Image = ""
		service := Service{
			project: store, application: store, service: store, deployment: store,
			commands: lifecycleCommandsFake{}, dispatcher: directoryDispatcher{},
			targetResolver: executor.targetResolver, transactionRunner: testDeploymentTransaction{},
			gatewayCoordinator: &gatewayDeploymentCoordinatorFake{},
		}
		_, err := service.RestartApplication(context.Background(), "user-1", "project-1", "app-1", deploymentdto.ServiceTargetInput{ServiceId: "service-1"})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("invalid component error = %v, want KindValidation", err)
		}
	})

	t.Run("gateway version selector invoked on restart", func(t *testing.T) {
		executor, store, _, _ := independentDeploymentTestService(t, true)
		coordinator := &gatewayDeploymentCoordinatorFake{
			gateway: testGatewayEnrichmentPlan("", "", "").Gateway,
		}
		coordinator.gateway.ApplicationId = store.application.Id
		selected := store.service
		selected.VersionId = "version-base"
		coordinator.selected = selected
		service := Service{
			project: store, application: store, service: store, deployment: store,
			commands: lifecycleCommandsFake{}, dispatcher: directoryDispatcher{},
			targetResolver: executor.targetResolver, transactionRunner: testDeploymentTransaction{},
			gatewayCoordinator: coordinator,
		}
		if _, err := service.RestartApplication(context.Background(), "user-1", "project-1", "app-1", deploymentdto.ServiceTargetInput{ServiceId: "service-1"}); err != nil {
			t.Fatalf("gateway restart error = %v", err)
		}
		if coordinator.selectCalls != 1 {
			t.Fatalf("SelectGatewayDeploymentVersion calls = %d, want 1", coordinator.selectCalls)
		}
	})
}

func TestCancelDeploymentMapsNotFound(t *testing.T) {
	projectId := "project-1"
	store := &cancelNotFoundStore{
		deployment: model.Deployment{Id: "dep-1", ProjectId: &projectId, Status: status.WorkStatusRunning},
	}
	service := Service{project: deploymentDeletionProjectStore{}, deployment: store}
	_, err := service.CancelDeployment(context.Background(), "user-1", projectId, "dep-1")
	if !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("CancelDeployment ErrNotFound = %v, want KindNotFound", err)
	}
}

type cancelNotFoundStore struct {
	repository.DeploymentStore
	deployment model.Deployment
}

func (s *cancelNotFoundStore) Deployment(context.Context, string, string) (model.Deployment, error) {
	return s.deployment, nil
}
func (*cancelNotFoundStore) CancelDeployment(context.Context, string, string) (bool, error) {
	return false, repository.ErrNotFound
}

func TestRenderComposeGatewayDashboardLabelsAttachToNamedGatewayComponent(t *testing.T) {
	plan := testGatewayEnrichmentPlan("", "", "")
	plan.Components[0].Image = "traefik:3.6"
	plan.Components = []model.EffectiveServiceComponent{
		{Name: "helper", Image: "busybox:latest"},
		plan.Components[0],
	}
	compose, err := RenderCompose(context.Background(), RenderInput{Plan: plan, LogicalSvcDir: "/srv/traefik"})
	if err != nil {
		t.Fatalf("RenderCompose error = %v", err)
	}
	traefikIdx := strings.Index(compose, "traefik:")
	dashboardIdx := strings.Index(compose, "api@internal")
	helperIdx := strings.Index(compose, "helper:")
	if traefikIdx < 0 || dashboardIdx < 0 || helperIdx < 0 {
		t.Fatalf("unexpected compose:\n%s", compose)
	}
	if dashboardIdx < traefikIdx {
		t.Fatalf("dashboard labels attached to wrong component (before traefik):\n%s", compose)
	}
}
