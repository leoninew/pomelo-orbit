package environmentsvc

import (
	"context"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestAccessInventoryListsOnlySSHWithoutCredentialsProbeOrActiveProject(t *testing.T) {
	projects := cliProjects{&terminalProjectReader{member: true}, []model.Project{{Id: "missing", Code: "z"}, {Id: "ssh", Code: "b", IsActive: false}, {Id: "local", Code: "a", IsActive: true}}}
	remoteEnv, remoteAccess := readyTargetEnvironment()
	remoteEnv.Id, remoteEnv.ProjectId = "env-ssh", "ssh"
	remoteAccess.EnvironmentId = remoteEnv.Id
	remoteAccess.SSH.CredentialId = ""
	remoteAccess.LastProbeStatus = nil
	localEnv := model.Environment{Id: "local-env", ProjectId: "local", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/local", TargetRevision: 1}
	localAccess := model.EnvironmentAccess{Id: "acc-local", EnvironmentId: localEnv.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}
	store := &memoryEnvironmentStore{
		environments: map[string]model.Environment{"ssh": remoteEnv, "local": localEnv},
		accesses:     []model.EnvironmentAccess{remoteAccess, localAccess},
		nodeAccess: map[string]model.EnvironmentNodeAccess{
			remoteEnv.Id + ":" + testNodeId: {EnvironmentId: remoteEnv.Id, NodeId: testNodeId, AccessId: remoteAccess.Id},
			localEnv.Id + ":" + testNodeId:  {EnvironmentId: localEnv.Id, NodeId: testNodeId, AccessId: localAccess.Id},
		},
	}
	service := New(store, projects, nil, "", nil, nil).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: "linux", Host: "local-host", Username: "orbit"})
	access := NewAccessService(service, projects, NewTerminalService(service))
	items, err := access.List(context.Background(), "actor")
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if items[0].Code != "b" || items[0].IsActive || items[0].TargetType != "ssh" || items[0].EnvironmentId == "" || items[0].AccessId != remoteAccess.Id {
		t.Fatalf("items=%+v", items)
	}
	if store.activeSSHByNodeAndProjectsCalls != 1 || store.envByProjectCalls != 0 || store.nodeAccessCalls != 0 || store.accessCalls != 0 {
		t.Fatalf("expected single batch lookup, got batch=%d env=%d nodeAccess=%d access=%d",
			store.activeSSHByNodeAndProjectsCalls, store.envByProjectCalls, store.nodeAccessCalls, store.accessCalls)
	}
}

func TestAccessListBatchesMultipleProjectsAndSortsByCode(t *testing.T) {
	projects := cliProjects{&terminalProjectReader{member: true}, []model.Project{
		{Id: "proj-z", Name: "Zeta", Code: "zeta", IsActive: true},
		{Id: "proj-a", Name: "Alpha", Code: "alpha", IsActive: false},
		{Id: "proj-m", Name: "Mid", Code: "mid", IsActive: true},
	}}
	envZ := model.Environment{Id: "env-z", ProjectId: "proj-z", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/z", TargetRevision: 1}
	accZ := model.EnvironmentAccess{
		Id: "acc-z", EnvironmentId: envZ.Id, Name: "ssh-z", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "10.0.0.2", Port: 2222, Username: "ops-z"},
	}
	envA := model.Environment{Id: "env-a", ProjectId: "proj-a", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/a", TargetRevision: 1}
	accA := model.EnvironmentAccess{
		Id: "acc-a", EnvironmentId: envA.Id, Name: "ssh-a", TargetType: model.EnvironmentTargetTypeSSH, Revision: 1,
		SSH: &model.EnvironmentSSHTarget{Host: "10.0.0.1", Port: 22, Username: "ops-a"},
	}
	store := &memoryEnvironmentStore{
		environments: map[string]model.Environment{"proj-z": envZ, "proj-a": envA},
		accesses:     []model.EnvironmentAccess{accZ, accA},
		nodeAccess: map[string]model.EnvironmentNodeAccess{
			envZ.Id + ":" + testNodeId: {EnvironmentId: envZ.Id, NodeId: testNodeId, AccessId: accZ.Id},
			envA.Id + ":" + testNodeId: {EnvironmentId: envA.Id, NodeId: testNodeId, AccessId: accA.Id},
		},
	}
	service := New(store, projects, nil, "", nil, nil).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: "linux"})
	access := NewAccessService(service, projects, NewTerminalService(service))

	items, err := access.List(context.Background(), "actor")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Code != "alpha" || items[0].Host != "10.0.0.1" || items[1].Code != "zeta" || items[1].Port != 2222 {
		t.Fatalf("items = %+v", items)
	}
	if store.activeSSHByNodeAndProjectsCalls != 1 || store.envByProjectCalls != 0 || store.nodeAccessCalls != 0 || store.accessCalls != 0 {
		t.Fatalf("expected 1 batch call and 0 per-project calls, got batch=%d env=%d nodeAccess=%d access=%d",
			store.activeSSHByNodeAndProjectsCalls, store.envByProjectCalls, store.nodeAccessCalls, store.accessCalls)
	}
}

func TestAccessListShortCircuitsWithoutNodeIdOrProjects(t *testing.T) {
	projects := cliProjects{&terminalProjectReader{member: true}, []model.Project{{Id: "ssh", Code: "b", IsActive: true}, {Id: "local", Code: "a", IsActive: true}}}
	store := &memoryEnvironmentStore{}
	service := New(store, projects, nil, "", nil, nil)
	access := NewAccessService(service, projects, NewTerminalService(service))
	items, err := access.List(context.Background(), "actor")
	if err != nil || len(items) != 0 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if store.activeSSHByNodeAndProjectsCalls != 0 || store.envByProjectCalls != 0 || store.nodeAccessCalls != 0 {
		t.Fatalf("empty nodeId queried store: batch=%d envCalls=%d nodeAccessCalls=%d",
			store.activeSSHByNodeAndProjectsCalls, store.envByProjectCalls, store.nodeAccessCalls)
	}

	emptyProjects := cliProjects{&terminalProjectReader{member: true}, nil}
	serviceWithNode := New(store, emptyProjects, nil, "", nil, nil).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: "linux"})
	accessWithNode := NewAccessService(serviceWithNode, emptyProjects, NewTerminalService(serviceWithNode))
	items, err = accessWithNode.List(context.Background(), "actor")
	if err != nil || len(items) != 0 {
		t.Fatalf("empty projects items=%+v err=%v", items, err)
	}
	if store.activeSSHByNodeAndProjectsCalls != 0 {
		t.Fatalf("empty projects queried store: batch=%d", store.activeSSHByNodeAndProjectsCalls)
	}
}

func TestCLITerminalSharesQuotaResolvesOnceAndRequiresFinalSSHTarget(t *testing.T) {
	terminal, store, projects, credentials := newTestTerminalService(t)
	access := NewAccessService(terminal.environments, cliProjects{projects, []model.Project{{Id: store.environment.ProjectId, Code: "production"}}}, terminal)
	var releases []func()
	for i := range 2 {
		envCallsBefore, credReadsBefore := store.envByProjectCalls, credentials.reads
		grant, release, err := access.AcquireTerminal(context.Background(), "actor", "production", "")
		if err != nil || !grant.Target.IsSSH() {
			t.Fatal(err)
		}
		if store.envByProjectCalls-envCallsBefore != 1 || credentials.reads-credReadsBefore != 1 {
			t.Fatalf("attempt %d resolved target more than once: envCalls=%d credReads=%d", i+1, store.envByProjectCalls-envCallsBefore, credentials.reads-credReadsBefore)
		}
		releases = append(releases, release)
		defer release()
	}
	if _, _, err := access.AcquireTerminal(context.Background(), "actor", "production", ""); err == nil {
		t.Fatal("CLI terminal bypassed quota")
	}
	releases[0]()
	grant, release, err := terminal.Acquire(context.Background(), "actor", store.environment.ProjectId)
	if err != nil || grant.ActorId != "actor" {
		t.Fatal(err)
	}
	release()
	nodeId := testNodeId
	store.access.TargetType = model.EnvironmentTargetTypeLocal
	store.access.LocalNodeId = &nodeId
	store.access.SSH = nil
	if _, _, err := access.AcquireTerminal(context.Background(), "actor", "production", ""); err == nil {
		t.Fatal("CLI accepted local target")
	}
}

type accessTestTxRunner struct{}

func (accessTestTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestAccessActivateAvoidsDuplicateMembershipAndEnvironmentReads(t *testing.T) {
	terminal, store, projects, _ := newTestTerminalService(t)
	terminal.environments = terminal.environments.WithTransactionRunner(accessTestTxRunner{})
	access := NewAccessService(terminal.environments, cliProjects{projects, []model.Project{{Id: store.environment.ProjectId, Code: "production"}}}, terminal)
	view, err := access.ActivateAccess(context.Background(), "actor", "production", store.access.Name)
	if err != nil || view.ActiveAccessId == nil || *view.ActiveAccessId != store.access.Id {
		t.Fatalf("ActivateAccess view=%+v err=%v", view, err)
	}
	if store.envByProjectCalls != 1 || projects.memberChecks != 1 {
		t.Fatalf("ActivateAccess duplicated reads: envCalls=%d memberChecks=%d", store.envByProjectCalls, projects.memberChecks)
	}
}
