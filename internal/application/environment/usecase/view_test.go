package environmentsvc

import (
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestToAccessViewComputesNodeActivationCapabilities(t *testing.T) {
	nodeA := "node-a"
	nodeB := "node-b"
	localOwned := model.EnvironmentAccess{
		Id: "acc-local-a", EnvironmentId: "env-1", Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeA, Revision: 1,
	}
	localOther := model.EnvironmentAccess{
		Id: "acc-local-b", EnvironmentId: "env-1", Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeB, Revision: 1,
	}
	localUnclaimed := model.EnvironmentAccess{
		Id: "acc-local-nil", EnvironmentId: "env-1", Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, Revision: 1,
	}
	sshAccess := model.EnvironmentAccess{
		Id: "acc-ssh", EnvironmentId: "env-1", Name: "ssh-primary",
		TargetType: model.EnvironmentTargetTypeSSH, Revision: 2,
		SSH: &model.EnvironmentSSHTarget{Host: "10.0.0.10", Port: 22, Username: "orbit", CredentialId: "cred-1", CredentialRevision: 1},
	}

	service := New(nil, nil, nil, "", nil, nil).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{
		NodeId: nodeA, Platform: "linux", Host: "orbit-host", Username: "orbit",
	})

	active := localOwned.Id
	ownedView := service.toAccessView(model.EnvironmentPlatformLinux, localOwned, &active, false)
	if !ownedView.IsActiveOnNode || !ownedView.CanActivateOnNode || ownedView.NeedsLocalClaim || ownedView.SSH != nil {
		t.Fatalf("owned local access view = %#v", ownedView)
	}

	otherView := service.toAccessView(model.EnvironmentPlatformLinux, localOther, &active, false)
	if otherView.IsActiveOnNode || otherView.CanActivateOnNode || otherView.NeedsLocalClaim {
		t.Fatalf("other node local access view = %#v", otherView)
	}

	unclaimedView := service.toAccessView(model.EnvironmentPlatformLinux, localUnclaimed, nil, false)
	if unclaimedView.IsActiveOnNode || !unclaimedView.CanActivateOnNode || !unclaimedView.NeedsLocalClaim {
		t.Fatalf("unclaimed local access view = %#v", unclaimedView)
	}

	mismatchedUnclaimedView := service.toAccessView(model.EnvironmentPlatformWindows, localUnclaimed, nil, false)
	if mismatchedUnclaimedView.CanActivateOnNode || !mismatchedUnclaimedView.NeedsLocalClaim {
		t.Fatalf("platform-mismatched unclaimed local access view = %#v", mismatchedUnclaimedView)
	}

	sshView := service.toAccessView(model.EnvironmentPlatformLinux, sshAccess, nil, true)
	if sshView.SSH == nil || !sshView.SSH.HasCredential || sshView.SSH.Host != "10.0.0.10" || !sshView.CanActivateOnNode || !sshView.TargetMayBeShared {
		t.Fatalf("ssh access view = %#v", sshView)
	}
}
