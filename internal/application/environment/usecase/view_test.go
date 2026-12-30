package environmentsvc

import (
	"context"
	"errors"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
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

func TestViewWithTargetWarningsComputesTargetMayBeShared(t *testing.T) {
	nodeA := testNodeId
	env1 := model.Environment{Id: "env-1", ProjectId: "project-1", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/p1", TargetRevision: 1}
	env2 := model.Environment{Id: "env-2", ProjectId: "project-2", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/p2", TargetRevision: 1}
	local1 := model.EnvironmentAccess{Id: "acc-local-1", EnvironmentId: env1.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeA, Revision: 1}
	sshShared := model.EnvironmentAccess{
		Id: "acc-ssh-shared", EnvironmentId: env1.Id, Name: "ssh-shared", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "192.0.2.10", Port: 22, Username: "deploy"},
	}
	sshUnique := model.EnvironmentAccess{
		Id: "acc-ssh-unique", EnvironmentId: env1.Id, Name: "ssh-unique", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "198.51.100.20", Port: 2222, Username: "deploy"},
	}
	localOtherProject := model.EnvironmentAccess{Id: "acc-local-2", EnvironmentId: env2.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeA, Revision: 1}
	sshOtherProject := model.EnvironmentAccess{
		Id: "acc-ssh-2", EnvironmentId: env2.Id, Name: "ssh", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "192.0.2.10", Port: 22, Username: "other"},
	}
	store := &memoryEnvironmentStore{
		environments: map[string]model.Environment{env1.ProjectId: env1, env2.ProjectId: env2},
		accesses:     []model.EnvironmentAccess{local1, sshShared, sshUnique, localOtherProject, sshOtherProject},
	}
	service := New(store, probeProjectReader{}, nil, "", nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: model.EnvironmentPlatformLinux})

	view, err := service.EnvironmentForUser(context.Background(), "user-1", env1.ProjectId)
	if err != nil {
		t.Fatal(err)
	}
	if store.sharedTargetsCalls != 1 || store.accessByTargetCalls != 0 || len(view.Accesses) != 3 {
		t.Fatalf("accesses=%+v sharedTargetsCalls=%d accessByTargetCalls=%d", view.Accesses, store.sharedTargetsCalls, store.accessByTargetCalls)
	}
	if !view.Accesses[0].TargetMayBeShared || !view.Accesses[1].TargetMayBeShared || view.Accesses[2].TargetMayBeShared {
		t.Fatalf("TargetMayBeShared flags = [%t, %t, %t], want [true, true, false]",
			view.Accesses[0].TargetMayBeShared, view.Accesses[1].TargetMayBeShared, view.Accesses[2].TargetMayBeShared)
	}

	store.targetMatchErr = errors.New("db unavailable")
	if _, err := service.EnvironmentForUser(context.Background(), "user-1", env1.ProjectId); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("SharedEnvironmentAccessTargets error = %v, want KindInternal", err)
	}

	// Unclaimed local access without local_node_id short-circuits target warning lookup.
	unclaimedStore := &memoryEnvironmentStore{
		environments: map[string]model.Environment{env1.ProjectId: env1},
		accesses: []model.EnvironmentAccess{
			{Id: "acc-unclaimed", EnvironmentId: env1.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1},
		},
	}
	unclaimedService := New(unclaimedStore, probeProjectReader{}, nil, "", nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: model.EnvironmentPlatformLinux})
	unclaimedView, err := unclaimedService.EnvironmentForUser(context.Background(), "user-1", env1.ProjectId)
	if err != nil {
		t.Fatal(err)
	}
	if unclaimedStore.sharedTargetsCalls != 0 || unclaimedStore.accessByTargetCalls != 0 || len(unclaimedView.Accesses) != 1 || unclaimedView.Accesses[0].TargetMayBeShared {
		t.Fatalf("unclaimed local should skip shared target query: view=%+v sharedCalls=%d perItemCalls=%d",
			unclaimedView.Accesses, unclaimedStore.sharedTargetsCalls, unclaimedStore.accessByTargetCalls)
	}
}
