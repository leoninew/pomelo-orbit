package projectinitializationsvc

import (
	"context"
	"errors"
	"testing"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	initdto "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestStatusStartsAtNeedsEnvironment(t *testing.T) {
	service, _ := newInitializationService(t)
	view, err := service.Status(context.Background(), "user-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsEnvironment || view.Environment != nil || view.Gateway != nil {
		t.Fatalf("status = %#v", view)
	}
	if view.Defaults.LocalWorkspaceRoot != "~/.pomelo-orbit" || view.Defaults.Image != "traefik:3.6" {
		t.Fatalf("defaults = %#v", view.Defaults)
	}
	if view.Defaults.LocalPlatform != "windows" || view.Defaults.LocalHost != "orbit-host" || view.Defaults.LocalUsername != "orbit" {
		t.Fatalf("local display defaults = %#v", view.Defaults)
	}
}

func TestProbeResultsDoNotChangeInitializationProgress(t *testing.T) {
	service, environments := newInitializationService(t)
	view, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", localSaveInput("/srv/orbit"))
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsGateway || view.Environment == nil || view.Environment.WorkspaceRoot != "/srv/orbit" {
		t.Fatalf("after save = %#v", view)
	}

	environments.failNextProbe = true
	view, err = service.ProbeEnvironment(context.Background(), "user-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsGateway || view.Environment == nil || len(view.Environment.Accesses) == 0 || view.Environment.Accesses[0].LastProbeStatus == nil || *view.Environment.Accesses[0].LastProbeStatus != model.EnvironmentProbeStatusFailed {
		t.Fatalf("after failed probe = %#v", view)
	}

	view, err = service.ProbeEnvironment(context.Background(), "user-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsGateway || view.Gateway != nil {
		t.Fatalf("after successful probe = %#v", view)
	}
}

func TestCreateGatewayRequiresEnvironmentAndReachesReadyWithoutProbe(t *testing.T) {
	service, _ := newInitializationService(t)
	if _, err := service.CreateGateway(context.Background(), "user-1", "project-1", testGatewayInput()); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("create before environment error = %v", err)
	}
	if _, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", localSaveInput("/srv/orbit")); err != nil {
		t.Fatal(err)
	}
	view, err := service.CreateGateway(context.Background(), "user-1", "project-1", testGatewayInput())
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusReady || view.Gateway == nil || view.Gateway.Service == nil {
		t.Fatalf("ready status = %#v", view)
	}
	if view.Defaults != (initdto.Defaults{}) || view.Defaults.HasDefaultDNSApiToken {
		t.Fatalf("ready status must not expose defaults or HasDefaultDNSApiToken, got %#v", view.Defaults)
	}
	if view.Gateway.Application.Code != "traefik" || view.Gateway.Application.Name != "Traefik" || view.Gateway.Service.Code != "traefik-default" {
		t.Fatalf("gateway = app %q %q service %q", view.Gateway.Application.Code, view.Gateway.Application.Name, view.Gateway.Service.Code)
	}
	if _, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", localSaveInput("/srv/orbit-next")); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("save after ready error = %v", err)
	}
	if _, err := service.PrepareSSHEnvironment(context.Background(), "user-1", "project-1", initdto.SaveEnvironmentInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/orbit-next",
		SSH:           &environmentdto.SSHAccessInput{Host: "192.0.2.10", Port: 22, Username: "orbit"},
	}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("prepare ssh after ready error = %v, want KindConflict", err)
	}
	if _, err := service.CreateGateway(context.Background(), "user-1", "project-1", testGatewayInput()); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("create gateway after ready error = %v, want KindConflict", err)
	}
}

func TestCreateGatewayDoesNotRepeatProjectLoad(t *testing.T) {
	projectId := "project-1"
	projects := &countingInitProject{project: model.Project{Id: projectId, Code: "demo", Name: "Demo"}}
	environments := &fakeInitEnvironment{projectId: projectId}
	gateways := &fakeInitGateway{projectId: projectId}
	dnsConfigs := &fakeInitDNSConfigStore{}
	tx := &fakeInitTxRunner{}
	service := New(
		projects,
		environments,
		gateways,
		config.ProjectInitializationConfig{
			Environment: config.ProjectInitializationEnvironmentConfig{LocalWorkspaceRoot: "~/.pomelo-orbit"},
			Gateway: config.ProjectInitializationGatewayConfig{
				Image: "traefik:3.6", RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl,
				InternalDomain: "lvh.me", RestReadyTimeout: 20 * time.Second, DefaultEntrypoint: "web", TLSMode: "none",
				DNSApiToken: "global-dns-secret",
			},
		},
		environmentdto.LocalDisplaySnapshot{Platform: "windows", Host: "orbit-host", Username: "orbit"},
	).WithDNSConfig(dnsConfigs, tx)
	if _, err := service.SaveEnvironment(context.Background(), "user-1", projectId, localSaveInput("/srv/orbit")); err != nil {
		t.Fatal(err)
	}
	// Non-ready status reports HasDefaultDNSApiToken without exposing the plaintext secret.
	needsGateway, err := service.Status(context.Background(), "user-1", projectId)
	if err != nil || needsGateway.Status != initdto.StatusNeedsGateway || !needsGateway.Defaults.HasDefaultDNSApiToken {
		t.Fatalf("needs_gateway status = %#v, err=%v", needsGateway, err)
	}
	projects.calls = 0
	gatewayInput := testGatewayInput()
	gatewayInput.TLSMode = "letsencrypt"
	gatewayInput.AcmeProfile = "dns"
	gatewayInput.AcmeEmail = "ops@example.test"
	gatewayInput.DNSApiToken = ""
	gatewayInput.UseDefaultDNSApiToken = true
	readyView, err := service.CreateGateway(context.Background(), "user-1", projectId, gatewayInput)
	if err != nil {
		t.Fatal(err)
	}
	if !tx.called || !dnsConfigs.inTx || dnsConfigs.lastConfig.ApiToken != "global-dns-secret" || dnsConfigs.lastConfig.Provider != "cloudflare" || dnsConfigs.lastConfig.ProjectId != projectId {
		t.Fatalf("expected atomic project_dns_config write with default token: tx=%v inTx=%v cfg=%+v", tx.called, dnsConfigs.inTx, dnsConfigs.lastConfig)
	}
	// 1 load in initial Status + 1 load in final Status = 2 (no redundant intermediate load).
	if projects.calls != 2 {
		t.Fatalf("LoadForUser calls = %d, want 2", projects.calls)
	}
	if readyView.Status != initdto.StatusReady || readyView.Defaults != (initdto.Defaults{}) {
		t.Fatalf("readyView = %#v", readyView)
	}
}

func TestInitializedProjectStaysReadyAfterWorkspaceMigrationOrFailedProbe(t *testing.T) {
	service, environments := newInitializationService(t)
	ctx := context.Background()
	if _, err := service.SaveEnvironment(ctx, "user-1", "project-1", localSaveInput("D:/old")); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ProbeEnvironment(ctx, "user-1", "project-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateGateway(ctx, "user-1", "project-1", testGatewayInput()); err != nil {
		t.Fatal(err)
	}
	environments.item.WorkspaceRoot = "D:/Documents/orbit"
	environments.item.TargetRevision++
	failed, succeeded := model.EnvironmentProbeStatusFailed, model.EnvironmentProbeStatusSucceeded
	for _, test := range []struct {
		name   string
		status *string
	}{
		{name: "stale successful probe", status: &succeeded},
		{name: "failed probe", status: &failed},
		{name: "no probe history"},
	} {
		t.Run(test.name, func(t *testing.T) {
			environments.item.Accesses[0].LastProbeStatus = test.status
			view, err := service.Status(ctx, "user-1", "project-1")
			if err != nil {
				t.Fatal(err)
			}
			if view.Status != initdto.StatusReady || view.Gateway == nil || view.Gateway.Service == nil || view.Environment.WorkspaceRoot != "D:/Documents/orbit" || view.Environment.Accesses[0].LastProbeStatus != test.status {
				t.Fatalf("initialized status = %#v", view)
			}
		})
	}
}

func TestSaveEnvironmentAfterSuccessfulProbeAllowsWizardRollback(t *testing.T) {
	service, _ := newInitializationService(t)
	if _, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", localSaveInput("/srv/orbit")); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ProbeEnvironment(context.Background(), "user-1", "project-1"); err != nil {
		t.Fatal(err)
	}

	view, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", localSaveInput("/srv/orbit-next"))
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsGateway || view.Environment == nil || view.Environment.WorkspaceRoot != "/srv/orbit-next" {
		t.Fatalf("rollback save = %#v", view)
	}
}

func TestSaveEnvironmentPersistsSSHTarget(t *testing.T) {
	service, _ := newInitializationService(t)
	view, err := service.SaveEnvironment(context.Background(), "user-1", "project-1", initdto.SaveEnvironmentInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/orbit",
		SSH: &environmentdto.SSHAccessInput{
			Host: "192.0.2.10", Port: 22, Username: "deploy",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != initdto.StatusNeedsGateway || view.Environment == nil || len(view.Environment.Accesses) != 1 || view.Environment.Accesses[0].TargetType != model.EnvironmentTargetTypeSSH {
		t.Fatalf("after ssh save = %#v", view)
	}
	if view.Environment.WorkspaceRoot != "/srv/orbit" || view.Environment.Accesses[0].SSH == nil || view.Environment.Accesses[0].SSH.Host != "192.0.2.10" {
		t.Fatalf("ssh target = %#v", view.Environment)
	}
}

func TestPrepareSSHEnvironmentPersistsTargetBeforeProbe(t *testing.T) {
	service, environments := newInitializationService(t)
	environments.publicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOrbitDeploymentKey"
	environments.keyCreatedAt = time.Date(2026, time.October, 15, 1, 2, 3, 0, time.UTC)
	environments.sourceHost = "orbit-control"
	result, err := service.PrepareSSHEnvironment(context.Background(), "user-1", "project-1", initdto.SaveEnvironmentInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      model.EnvironmentPlatformWindows,
		WorkspaceRoot: `C:\\orbit`,
		SSH: &environmentdto.SSHAccessInput{
			Host: "192.0.2.10", Port: 22, Username: "orbit",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.PublicKey != environments.publicKey || !result.KeyCreatedAt.Equal(environments.keyCreatedAt) || result.SourceHost != environments.sourceHost || result.Status.Status != initdto.StatusNeedsGateway {
		t.Fatalf("prepare result = %#v", result)
	}
	if environments.item == nil || len(environments.item.Accesses) == 0 || environments.item.Accesses[0].SSH == nil || environments.item.Accesses[0].SSH.Host != "192.0.2.10" {
		t.Fatalf("prepared environment = %#v", environments.item)
	}
}

func localSaveInput(workspaceRoot string) initdto.SaveEnvironmentInput {
	return initdto.SaveEnvironmentInput{
		TargetType:    model.EnvironmentTargetTypeLocal,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: workspaceRoot,
	}
}

func testGatewayInput() initdto.CreateGatewayInput {
	return initdto.CreateGatewayInput{
		Image: "traefik:3.6", RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl, RestReadyTimeoutSeconds: 20,
		InternalDomain: "lvh.me", DefaultEntrypoint: "web", TLSMode: "none",
	}
}

func newInitializationService(t *testing.T) (Service, *fakeInitEnvironment) {
	t.Helper()
	projectId := "project-1"
	environments := &fakeInitEnvironment{projectId: projectId}
	return New(
		fakeInitProject{project: model.Project{Id: projectId, Code: "demo", Name: "Demo"}},
		environments,
		&fakeInitGateway{projectId: projectId},
		config.ProjectInitializationConfig{
			Environment: config.ProjectInitializationEnvironmentConfig{LocalWorkspaceRoot: "~/.pomelo-orbit"},
			Gateway: config.ProjectInitializationGatewayConfig{
				Image: "traefik:3.6", RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl, InternalDomain: "lvh.me",
				RestReadyTimeout: 20 * time.Second, DefaultEntrypoint: "web", TLSMode: "none", DNSApiToken: "secret-dns-token",
			},
		},
		environmentdto.LocalDisplaySnapshot{Platform: "windows", Host: "orbit-host", Username: "orbit"},
	), environments
}

type countingInitProject struct {
	project model.Project
	calls   int
}

func (f *countingInitProject) LoadForUser(context.Context, string, string) (model.Project, error) {
	f.calls++
	return f.project, nil
}

type fakeInitProject struct {
	project model.Project
}

func (f fakeInitProject) LoadForUser(context.Context, string, string) (model.Project, error) {
	return f.project, nil
}

type fakeInitEnvironment struct {
	projectId     string
	item          *environmentdto.View
	failNextProbe bool
	publicKey     string
	keyCreatedAt  time.Time
	sourceHost    string
}

func (f *fakeInitEnvironment) EnvironmentForUser(context.Context, string, string) (environmentdto.View, error) {
	if f.item == nil {
		return environmentdto.View{}, apperror.New(apperror.KindNotFound, "Project environment not found")
	}
	return *f.item, nil
}

func (f *fakeInitEnvironment) PrepareSSHInitialization(_ context.Context, _ string, projectId string, input environmentdto.InitializationInput) (environmentdto.SSHCommandView, error) {
	view, err := f.SaveInitialization(context.Background(), "", projectId, input)
	if err != nil {
		return environmentdto.SSHCommandView{}, err
	}
	return environmentdto.SSHCommandView{Environment: view, Access: view.Accesses[0], PublicKey: f.publicKey, KeyCreatedAt: f.keyCreatedAt, SourceHost: f.sourceHost}, nil
}

func (f *fakeInitEnvironment) SaveInitialization(_ context.Context, _ string, projectId string, input environmentdto.InitializationInput) (environmentdto.View, error) {
	accessId := "access-1"
	access := environmentdto.AccessView{
		Id:             accessId,
		EnvironmentId:  "environment-1",
		Name:           input.TargetType,
		TargetType:     input.TargetType,
		IsActiveOnNode: true,
		Revision:       1,
	}
	if input.TargetType == model.EnvironmentTargetTypeSSH && input.SSH != nil {
		access.SSH = &environmentdto.SSHAccessView{
			Host: input.SSH.Host, Port: input.SSH.Port, Username: input.SSH.Username,
		}
	}
	view := environmentdto.View{
		Id: "environment-1", ProjectId: projectId, Code: "demo",
		Platform: input.Platform, WorkspaceRoot: input.WorkspaceRoot, TargetRevision: 1,
		ActiveAccessId: &accessId, Accesses: []environmentdto.AccessView{access},
	}
	f.item = &view
	return view, nil
}

func (f *fakeInitEnvironment) ProbeForUser(_ context.Context, _ string, _ string, _ string) (environmentdto.View, error) {
	if f.item == nil || len(f.item.Accesses) == 0 {
		return environmentdto.View{}, apperror.New(apperror.KindNotFound, "Project environment not found")
	}
	revision := f.item.Accesses[0].Revision
	f.item.Accesses[0].LastProbeRevision = &revision
	if f.failNextProbe {
		f.failNextProbe = false
		status := model.EnvironmentProbeStatusFailed
		diagnostic := "Local Docker and Docker Compose prerequisites failed."
		f.item.Accesses[0].LastProbeStatus = &status
		f.item.Accesses[0].LastProbeDiagnostic = &diagnostic
		return *f.item, nil
	}
	status := model.EnvironmentProbeStatusSucceeded
	f.item.Accesses[0].LastProbeStatus = &status
	return *f.item, nil
}

type fakeInitTxKey struct{}

type fakeInitTxRunner struct {
	called bool
}

func (r *fakeInitTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	r.called = true
	return fn(context.WithValue(ctx, fakeInitTxKey{}, true))
}

type fakeInitDNSConfigStore struct {
	lastConfig model.ProjectDNSConfig
	inTx       bool
}

func (s *fakeInitDNSConfigStore) UpsertDNSConfig(ctx context.Context, cfg model.ProjectDNSConfig) error {
	s.inTx, _ = ctx.Value(fakeInitTxKey{}).(bool)
	s.lastConfig = cfg
	return nil
}

type fakeInitGateway struct {
	projectId string
	item      *gatewaydto.GatewayView
}

func (f *fakeInitGateway) ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error) {
	if f.item == nil {
		return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{}, Page: 1, PerPage: 1}, nil
	}
	return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{*f.item}, Total: 1, Page: 1, PerPage: 1}, nil
}

func (f *fakeInitGateway) CreateGateway(_ context.Context, _, projectId string, input gatewaydto.GatewayCreateInput) (gatewaydto.GatewayView, error) {
	if f.item != nil {
		return gatewaydto.GatewayView{}, errors.New("gateway already created")
	}
	service := model.Service{Id: "service-1", Code: input.Code + "-default", Status: "stopped"}
	view := gatewaydto.GatewayView{
		Application: model.Application{Id: "gateway-1", ProjectId: &projectId, Code: input.Code, Name: input.Name},
		Config:      model.GatewayConfig{ApplicationId: "gateway-1", RestApiUrl: input.RestApiUrl, RestApiHostUrl: input.RestApiHostUrl, InternalDomain: input.InternalDomain},
		Service:     &service,
	}
	f.item = &view
	return view, nil
}
