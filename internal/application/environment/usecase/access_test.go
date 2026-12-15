package environmentsvc

import (
	"context"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type inventoryEnvironments struct {
	repository.EnvironmentStore
	items    map[string]model.Environment
	accesses map[string]model.EnvironmentAccess
}

func (s inventoryEnvironments) EnvironmentByProject(_ context.Context, id string) (model.Environment, error) {
	item, ok := s.items[id]
	if !ok {
		return item, repository.ErrNotFound
	}
	return item, nil
}

func (s inventoryEnvironments) EnvironmentNodeAccess(_ context.Context, envId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	access, ok := s.accesses[envId]
	if !ok {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	return model.EnvironmentNodeAccess{EnvironmentId: envId, NodeId: nodeId, AccessId: access.Id}, nil
}

func (s inventoryEnvironments) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	for _, item := range s.accesses {
		if item.Id == accessId {
			return item, nil
		}
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func TestAccessInventoryListsOnlySSHWithoutCredentialsProbeOrActiveProject(t *testing.T) {
	projects := cliProjects{&terminalProjectReader{member: true}, []model.Project{{Id: "missing", Code: "z"}, {Id: "ssh", Code: "b", IsActive: false}, {Id: "local", Code: "a", IsActive: true}}}
	remoteEnv, remoteAccess := readyTargetEnvironment()
	remoteEnv.Id, remoteEnv.ProjectId = "env-ssh", "ssh"
	remoteAccess.EnvironmentId = remoteEnv.Id
	remoteAccess.SSH.CredentialId = ""
	remoteAccess.LastProbeStatus = nil
	localEnv := model.Environment{Id: "local-env", ProjectId: "local", Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/local", TargetRevision: 1}
	localAccess := model.EnvironmentAccess{Id: "acc-local", EnvironmentId: localEnv.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}
	store := inventoryEnvironments{
		items:    map[string]model.Environment{"ssh": remoteEnv, "local": localEnv},
		accesses: map[string]model.EnvironmentAccess{remoteEnv.Id: remoteAccess, localEnv.Id: localAccess},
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
}

func TestCLITerminalSharesQuotaAndRequiresFinalSSHTarget(t *testing.T) {
	terminal, store, projects, _ := newTestTerminalService(t)
	access := NewAccessService(terminal.environments, cliProjects{projects, []model.Project{{Id: store.environment.ProjectId, Code: "production"}}}, terminal)
	var releases []func()
	for range 2 {
		grant, release, err := access.AcquireTerminal(context.Background(), "actor", "production", "")
		if err != nil || !grant.Target.IsSSH() {
			t.Fatal(err)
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
