package environmenthandler

import (
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/environment"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestEnvironmentResponseMapsBodyAndAccesses(t *testing.T) {
	nodeId := "node-a"
	activeId := "acc-local"
	resp := EnvironmentResponse(environmentdto.View{
		Id:             "env-1",
		ProjectId:      "project-1",
		Code:           "project",
		Platform:       model.EnvironmentPlatformLinux,
		WorkspaceRoot:  "/srv/orbit",
		TargetRevision: 2,
		CurrentNodeId:  nodeId,
		LocalDisplay: environmentdto.LocalDisplaySnapshot{
			NodeId: nodeId, Platform: model.EnvironmentPlatformLinux, Host: "orbit-host", Username: "orbit",
		},
		ActiveAccessId: &activeId,
		Accesses: []environmentdto.AccessView{
			{
				Id: activeId, EnvironmentId: "env-1", Name: "local", TargetType: model.EnvironmentTargetTypeLocal,
				LocalNodeId: &nodeId, TargetMayBeShared: true, IsActiveOnNode: true, CanActivateOnNode: true, Revision: 1,
			},
			{
				Id: "acc-ssh", EnvironmentId: "env-1", Name: "ssh-lan", TargetType: model.EnvironmentTargetTypeSSH,
				CanActivateOnNode: true, Revision: 3,
				SSH: &environmentdto.SSHAccessView{
					Host: "127.0.0.1", Port: 22, Username: "orbit", HasCredential: true,
					HostKeyFingerprint: "SHA256:abc", HostIdentityPolicy: model.EnvironmentHostIdentityPolicyStable,
				},
			},
		},
	})
	if resp.Platform != model.EnvironmentPlatformLinux || resp.WorkspaceRoot != "/srv/orbit" || resp.CurrentNodeId != nodeId {
		t.Fatalf("environment body = %#v", resp)
	}
	if resp.LocalDisplay == nil || resp.LocalDisplay.NodeId != nodeId || resp.LocalDisplay.Host != "orbit-host" {
		t.Fatalf("local display = %#v", resp.LocalDisplay)
	}
	if resp.ActiveAccessId == nil || *resp.ActiveAccessId != activeId || len(resp.Accesses) != 2 {
		t.Fatalf("accesses = %#v", resp.Accesses)
	}
	if !resp.Accesses[0].TargetMayBeShared || !resp.Accesses[0].IsActiveOnNode || resp.Accesses[0].Ssh != nil {
		t.Fatalf("local access = %#v", resp.Accesses[0])
	}
	if resp.Accesses[1].Ssh == nil || !resp.Accesses[1].Ssh.HasCredential || resp.Accesses[1].Ssh.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyStable {
		t.Fatalf("ssh access = %#v", resp.Accesses[1])
	}
}

func TestAccessInputsPreservePolicyPresenceAndFlags(t *testing.T) {
	stable, empty := model.EnvironmentHostIdentityPolicyStable, ""
	activate := true
	for _, policy := range []*string{nil, &stable, &empty} {
		created := createAccessInput(&environmentv1.EnvironmentAccessCreateReq{
			Name: "ssh-1", TargetType: model.EnvironmentTargetTypeSSH, Activate: &activate,
			Ssh: &environmentv1.EnvironmentSSHAccessReq{Host: "10.0.0.1", Port: 22, Username: "orbit", HostIdentityPolicy: policy},
		})
		if created.SSH == nil || created.SSH.HostIdentityPolicy != policy || created.Activate == nil || !*created.Activate {
			t.Fatalf("createAccessInput = %+v", created)
		}
		updated := updateAccessInput(&environmentv1.EnvironmentAccessUpdateReq{
			Name: "ssh-1", BindToNode: true,
			Ssh: &environmentv1.EnvironmentSSHAccessReq{Host: "10.0.0.1", Port: 22, Username: "orbit", HostIdentityPolicy: policy},
		})
		if updated.SSH == nil || updated.SSH.HostIdentityPolicy != policy || !updated.BindToNode {
			t.Fatalf("updateAccessInput = %+v", updated)
		}
	}
}
