package projectinitializationhandler

import (
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	initdto "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/dto"
	environmentv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/environment"
	initv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/project_initialization"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestSaveEnvironmentInputPreservesPolicyPresence(t *testing.T) {
	stable, empty := model.EnvironmentHostIdentityPolicyStable, ""
	for _, policy := range []*string{nil, &stable, &empty} {
		input := saveEnvironmentInput(&initv1.ProjectInitializationEnvironmentReq{
			TargetType:    model.EnvironmentTargetTypeSSH,
			Platform:      model.EnvironmentPlatformLinux,
			WorkspaceRoot: "/srv/orbit",
			AccessName:    "ssh-primary",
			Ssh:           &environmentv1.EnvironmentSSHAccessReq{Host: "10.0.0.1", Port: 22, Username: "orbit", HostIdentityPolicy: policy},
		})
		if input.SSH == nil || input.SSH.HostIdentityPolicy != policy || input.Platform != model.EnvironmentPlatformLinux || input.WorkspaceRoot != "/srv/orbit" || input.AccessName != "ssh-primary" {
			t.Fatalf("policy presence lost: %+v", input)
		}
	}
}

func TestInitializationResponseMapsLocalWorkspaceAndDefaults(t *testing.T) {
	revision := int64(1)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	nodeId := "node-a"
	activeId := "acc-local"
	view := initdto.StatusView{
		Status: initdto.StatusNeedsGateway,
		Defaults: initdto.Defaults{
			LocalWorkspaceRoot: "/srv/orbit", Image: "traefik:3.6", RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl,
			RestReadyTimeoutSeconds: 20, InternalDomain: "lvh.me", DefaultEntrypoint: "web", TLSMode: "none",
			LocalNodeId: nodeId, LocalPlatform: "windows", LocalHost: "orbit-host", LocalUsername: "orbit",
		},
		Environment: &environmentdto.View{
			Id: "environment-1", Platform: model.EnvironmentPlatformWindows, WorkspaceRoot: "/srv/orbit",
			TargetRevision: 1, CurrentNodeId: nodeId, ActiveAccessId: &activeId,
			Accesses: []environmentdto.AccessView{{
				Id: activeId, EnvironmentId: "environment-1", Name: "local", TargetType: model.EnvironmentTargetTypeLocal,
				LocalNodeId: &nodeId, TargetMayBeShared: true, IsActiveOnNode: true, CanActivateOnNode: true,
				Revision: 1, LastProbeRevision: &revision, LastProbeStatus: &probeStatus,
			}},
		},
	}
	resp := initializationResponse(view)
	if resp.Status != initdto.StatusNeedsGateway || resp.Defaults == nil || resp.Defaults.LocalWorkspaceRoot != "/srv/orbit" || resp.Defaults.Image != "traefik:3.6" {
		t.Fatalf("defaults response = %#v", resp)
	}
	if resp.Defaults.LocalNodeId != nodeId || resp.Defaults.LocalPlatform != "windows" || resp.Defaults.LocalHost != "orbit-host" || resp.Defaults.LocalUsername != "orbit" {
		t.Fatalf("local display defaults = %#v", resp.Defaults)
	}
	if resp.Environment == nil || resp.Environment.WorkspaceRoot != "/srv/orbit" || len(resp.Environment.Accesses) != 1 || !resp.Environment.Accesses[0].TargetMayBeShared {
		t.Fatalf("environment snapshot = %#v", resp.Environment)
	}
	if resp.Gateway != nil {
		t.Fatalf("gateway snapshot = %#v", resp.Gateway)
	}
}

func TestInitializationResponseMapsSSHTarget(t *testing.T) {
	activeId := "acc-ssh"
	view := initdto.StatusView{
		Status: initdto.StatusNeedsGateway,
		Environment: &environmentdto.View{
			Id: "environment-1", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit",
			TargetRevision: 1, ActiveAccessId: &activeId,
			Accesses: []environmentdto.AccessView{{
				Id: activeId, EnvironmentId: "environment-1", Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH,
				IsActiveOnNode: true, CanActivateOnNode: true, Revision: 1,
				SSH: &environmentdto.SSHAccessView{
					Host: "192.0.2.10", Port: 22, Username: "deploy",
					HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable,
				},
			}},
		},
	}
	resp := initializationResponse(view)
	if resp.Environment == nil || resp.Environment.WorkspaceRoot != "/srv/orbit" || len(resp.Environment.Accesses) != 1 {
		t.Fatalf("ssh snapshot = %#v", resp.Environment)
	}
	access := resp.Environment.Accesses[0]
	if access.Ssh == nil || access.Ssh.Host != "192.0.2.10" || access.Ssh.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable {
		t.Fatalf("ssh access = %#v", access)
	}
}

func TestInitializationResponseMapsReadyGateway(t *testing.T) {
	projectId := "project-1"
	service := model.Service{Status: "stopped"}
	view := initdto.StatusView{
		Status:   initdto.StatusReady,
		Defaults: initdto.Defaults{Image: "traefik:3.6"},
		Gateway: &gatewaydto.GatewayView{
			Application: model.Application{Id: "gateway-1", ProjectId: &projectId, Code: "traefik", Name: "Traefik"},
			Config:      model.GatewayConfig{RestApiUrl: model.GatewayRestApiContainerUrl, RestApiHostUrl: model.GatewayRestApiHostUrl, InternalDomain: "lvh.me"},
			Service:     &service,
		},
	}
	resp := initializationResponse(view)
	if resp.Status != initdto.StatusReady || resp.Gateway == nil || resp.Gateway.Id != "gateway-1" || resp.Gateway.ServiceStatus != "stopped" {
		t.Fatalf("ready response = %#v", resp)
	}
}
