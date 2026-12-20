package environmentsvc

import (
	"context"
	"strconv"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestSaveInitializationPersistsSSHWithoutCreatingCredential(t *testing.T) {
	projectId := "project-1"
	credentials := &memoryEnvironmentCredentials{}
	store := &memoryEnvironmentStore{credentials: credentials}

	view, err := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
		WithTransactionRunner(accessTestTxRunner{}).
		SaveInitialization(context.Background(), "user-1", projectId, environmentdto.InitializationInput{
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
	if len(credentials.items) != 0 || len(store.accesses) != 1 || store.accesses[0].SSH == nil || store.accesses[0].SSH.CredentialId != "" {
		t.Fatalf("save created a credential: accesses=%#v credentials=%#v", store.accesses, credentials.items)
	}
	if len(view.Accesses) != 1 || view.Accesses[0].SSH == nil || view.Accesses[0].SSH.Host != "192.0.2.10" || view.Accesses[0].SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyNegotiated {
		t.Fatalf("saved environment = %#v", view)
	}
	if view.ActiveAccessId == nil || *view.ActiveAccessId != view.Accesses[0].Id {
		t.Fatalf("initialization did not activate access on node: %#v", view)
	}
}

func TestPrepareSSHInitializationCreatesAndReusesAccessCredential(t *testing.T) {
	projectId := "project-1"
	credentials := &memoryEnvironmentCredentials{}
	store := &memoryEnvironmentStore{credentials: credentials}
	service := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Host: "orbit-control"}).
		WithTransactionRunner(accessTestTxRunner{})
	first, err := service.PrepareSSHInitialization(context.Background(), "user-1", projectId, environmentdto.InitializationInput{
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
	if first.PublicKey == "" || len(credentials.items) != 1 || first.Access.SSH == nil || first.Environment.Platform != model.EnvironmentPlatformLinux || first.Access.SSH.HostIdentityPolicy != model.EnvironmentHostIdentityPolicyNegotiated {
		t.Fatalf("first SSH command = view=%#v key=%q credentials=%#v", first, first.PublicKey, credentials.items)
	}
	if first.KeyCreatedAt.IsZero() || !first.KeyCreatedAt.Equal(credentials.items[0].CreatedAt) || first.SourceHost != "orbit-control" {
		t.Fatalf("SSH key attribution = %#v", first)
	}
	credentialId, revision := credentials.items[0].Id, credentials.items[0].Revision
	store.accesses[0].SSH.HostKeyFingerprint = "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde="

	second, err := service.PrepareSSHInitialization(context.Background(), "user-1", projectId, environmentdto.InitializationInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/orbit-next",
		SSH: &environmentdto.SSHAccessInput{
			Host: "192.0.2.20", Port: 22, Username: "deploy",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.PublicKey != first.PublicKey || len(credentials.items) != 1 || credentials.items[0].Id != credentialId || credentials.items[0].Revision != revision {
		t.Fatalf("credential was not reused: accesses=%#v credentials=%#v", store.accesses, credentials.items)
	}
	if !second.KeyCreatedAt.Equal(first.KeyCreatedAt) || second.SourceHost != first.SourceHost {
		t.Fatalf("reused key attribution changed: first=%#v second=%#v", first, second)
	}
	if second.Environment.TargetRevision != first.Environment.TargetRevision+1 || store.accesses[0].SSH.HostKeyFingerprint != "" {
		t.Fatalf("target change did not reset target state: env=%#v access=%#v", store.environment, store.accesses[0])
	}
}

func TestPrepareSSHInitializationAcceptsWindowsTarget(t *testing.T) {
	projectId := "project-1"
	credentials := &memoryEnvironmentCredentials{}
	store := &memoryEnvironmentStore{credentials: credentials}
	command, err := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
		WithTransactionRunner(accessTestTxRunner{}).
		PrepareSSHInitialization(context.Background(), "user-1", projectId, environmentdto.InitializationInput{
			TargetType:    model.EnvironmentTargetTypeSSH,
			Platform:      model.EnvironmentPlatformWindows,
			WorkspaceRoot: `C:\orbit`,
			SSH: &environmentdto.SSHAccessInput{
				Host: "192.0.2.10", Port: 2222, Username: "orbit",
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	if command.PublicKey == "" || command.Access.SSH == nil || command.Environment.Platform != model.EnvironmentPlatformWindows || command.Access.SSH.Port != 2222 {
		t.Fatalf("prepared Windows environment = %#v", command)
	}
}

func TestDefaultAccessNameIncrementsPastNine(t *testing.T) {
	existing := []model.EnvironmentAccess{{Id: "1", Name: "SSH"}}
	for index := 2; index <= 9; index++ {
		existing = append(existing, model.EnvironmentAccess{Id: strconv.Itoa(index), Name: "SSH " + strconv.Itoa(index)})
	}
	if got := defaultAccessName(model.EnvironmentTargetTypeSSH, existing); got != "SSH 10" {
		t.Fatalf("defaultAccessName = %q, want %q", got, "SSH 10")
	}
}

type initializationProjectReader struct{ probeProjectReader }

func (initializationProjectReader) Project(_ context.Context, projectId string) (model.Project, error) {
	return model.Project{Id: projectId, Code: "demo"}, nil
}
