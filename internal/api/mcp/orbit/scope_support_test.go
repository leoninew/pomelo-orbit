package orbit

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func readyProjectId() *string {
	id := "project-1"
	return &id
}

func readyProbe(revision int64) (int64, string) {
	status := model.EnvironmentProbeStatusSucceeded
	return revision, status
}

func readyEnvironmentView(projectId string) environmentdto.View {
	revision, status := readyProbe(1)
	nodeId := "node-a"
	activeAccessId := "access-local-1"
	return environmentdto.View{
		Id: "environment-1", ProjectId: projectId, Code: "demo",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
		TargetRevision: 1, CurrentNodeId: nodeId,
		LocalDisplay: environmentdto.LocalDisplaySnapshot{
			NodeId: nodeId, Platform: model.EnvironmentPlatformLinux, Host: "orbit-host", Username: "orbit",
		},
		ActiveAccessId: &activeAccessId,
		Accesses: []environmentdto.AccessView{{
			Id: activeAccessId, EnvironmentId: "environment-1", Name: "local",
			TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeId,
			IsActiveOnNode: true, CanActivateOnNode: true, Revision: 1,
			LastProbeRevision: &revision, LastProbeStatus: &status,
		}},
	}
}

func readyGatewayView(projectId string) gatewaydto.GatewayView {
	return gatewaydto.GatewayView{
		Application: model.Application{Id: "gateway-1", ProjectId: &projectId, Name: "Demo Gateway", Code: "demo-gateway"},
		Service:     &model.Service{Id: "gateway-service-1", ApplicationId: "gateway-1", Code: "demo-gateway-default", Status: "stopped"},
	}
}

type readyProjectService struct {
	ProjectService
	projects []model.Project
}

func (s *readyProjectService) LoadForUser(ctx context.Context, id, userId string) (model.Project, error) {
	projects, _ := s.ListByMember(ctx, userId)
	for _, project := range projects {
		if project.Id == id {
			return project, nil
		}
	}
	return model.Project{}, apperror.New(apperror.KindForbidden, "not a member")
}

func (s *readyProjectService) ListByMember(context.Context, string) ([]model.Project, error) {
	if len(s.projects) > 0 {
		return s.projects, nil
	}
	return []model.Project{{Id: "project-1", Name: "Demo", Code: "demo", IsActive: true}}, nil
}

type readyGatewayService struct {
	GatewayService
	gateway   gatewaydto.GatewayView
	provision gatewaydto.ProvisionGatewayResult
	update    gatewaydto.GatewayUpdateInput
}

func (s *readyGatewayService) view() gatewaydto.GatewayView {
	if s.gateway.Application.Id != "" {
		return s.gateway
	}
	return readyGatewayView("project-1")
}

func (s *readyGatewayService) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	view := s.view()
	return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{view}, Total: 1, Page: 1, PerPage: 1}, nil
}

func (s *readyGatewayService) GatewayForUser(_ context.Context, _, _ string, gatewayId string) (gatewaydto.GatewayView, error) {
	view := s.view()
	view.Application.Id = gatewayId
	return view, nil
}

func (s *readyGatewayService) UpdateGateway(_ context.Context, _, _, _ string, input gatewaydto.GatewayUpdateInput) (gatewaydto.GatewayView, error) {
	s.update = input
	view := s.view()
	if input.InternalDomain != nil {
		view.Config.InternalDomain = *input.InternalDomain
	}
	if input.ExternalDomain != nil {
		view.Config.ExternalDomain = *input.ExternalDomain
	}
	s.gateway = view
	return view, nil
}

func (s *readyGatewayService) ProvisionGateway(context.Context, string, gatewaydto.ProvisionGatewayInput) (gatewaydto.ProvisionGatewayResult, error) {
	if s.provision.Service.Id != "" {
		return s.provision, nil
	}
	view := s.view()
	return gatewaydto.ProvisionGatewayResult{Gateway: view, Service: *view.Service}, nil
}

func withReadyScope(deps Dependencies) Dependencies {
	if deps.TransactionRunner == nil {
		deps.TransactionRunner = toolTransactionStub{}
	}
	if deps.ActorUserId == "" {
		deps.ActorUserId = "actor"
	}
	if deps.SelectedProjectId == "" {
		deps.SelectedProjectId = "project-1"
	}
	if deps.Project == nil {
		deps.Project = &readyProjectService{}
	}
	if deps.Environment == nil {
		deps.Environment = &environmentToolService{environment: readyEnvironmentView("project-1")}
	}
	if deps.Gateway == nil {
		deps.Gateway = &readyGatewayService{}
	}
	return deps
}

type toolTransactionStub struct{}

func (toolTransactionStub) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func newScopedServer(t *testing.T, deps Dependencies) *mcp.Server {
	t.Helper()
	server, err := NewServer(withReadyScope(deps), SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}

func newReadyServer(t *testing.T, deps Dependencies) *mcp.Server {
	t.Helper()
	selected := deps.SelectedProjectId
	fixed := deps.ScopeFixed
	scoped := withReadyScope(deps)
	scoped.SelectedProjectId = selected
	scoped.ScopeFixed = fixed
	server, err := NewServer(scoped, SessionOptions{})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}

func (s *mountApplicationService) ApplicationForUser(_ context.Context, _, _ string, applicationId string) (model.Application, error) {
	return model.Application{Id: applicationId, ProjectId: readyProjectId()}, nil
}

func (s *mountApplicationService) VersionForUser(_ context.Context, _, _ string, versionId string) (applicationdto.VersionView, error) {
	return applicationdto.VersionView{Version: model.Version{Id: versionId, ApplicationId: "application-1"}}, nil
}

func (s *versionComponentApplicationService) ApplicationForUser(_ context.Context, _, _ string, applicationId string) (model.Application, error) {
	return model.Application{Id: applicationId, ProjectId: readyProjectId()}, nil
}

func (s *versionComponentApplicationService) VersionForUser(_ context.Context, _, _ string, versionId string) (applicationdto.VersionView, error) {
	return applicationdto.VersionView{Version: model.Version{Id: versionId, ApplicationId: "application-1"}}, nil
}
