package environmentsvc

import (
	"context"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestSaveInitializationPersistsSSHWithoutCreatingCredential(t *testing.T) {
	projectId := "project-1"
	store := &initializationEnvironmentStore{}
	credentials := &memoryEnvironmentCredentials{}
	store.credentials = credentials

	view, err := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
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
	store := &initializationEnvironmentStore{}
	credentials := &memoryEnvironmentCredentials{}
	store.credentials = credentials
	service := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Host: "orbit-control"})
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
	store := &initializationEnvironmentStore{}
	credentials := &memoryEnvironmentCredentials{}
	store.credentials = credentials
	command, err := New(store, initializationProjectReader{}, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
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

type initializationProjectReader struct{ probeProjectReader }

func (initializationProjectReader) Project(_ context.Context, projectId string) (model.Project, error) {
	return model.Project{Id: projectId, Code: "demo"}, nil
}

type initializationEnvironmentStore struct {
	repository.EnvironmentStore
	environment model.Environment
	accesses    []model.EnvironmentAccess
	nodeAccess  map[string]model.EnvironmentNodeAccess
	credentials *memoryEnvironmentCredentials
	found       bool
	created     bool
	updated     bool
}

func (s *initializationEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	if !s.found {
		return model.Environment{}, repository.ErrNotFound
	}
	return s.environment, nil
}

func (s *initializationEnvironmentStore) CreateEnvironment(_ context.Context, environment model.Environment) error {
	s.created = true
	s.found = true
	s.environment = environment
	return nil
}

func (s *initializationEnvironmentStore) UpdateEnvironment(_ context.Context, environment model.Environment) error {
	s.updated = true
	s.environment = environment
	return nil
}

func (s *initializationEnvironmentStore) hydrateAccess(access model.EnvironmentAccess) model.EnvironmentAccess {
	if access.SSH != nil && s.credentials != nil {
		ssh := *access.SSH
		access.SSH = &ssh
		access.SSH.CredentialId, access.SSH.CredentialRevision = "", 0
		for _, credential := range s.credentials.items {
			if credential.AccessId == access.Id {
				access.SSH.CredentialId, access.SSH.CredentialRevision = credential.Id, credential.Revision
			}
		}
	}
	return access
}

func (s *initializationEnvironmentStore) ListEnvironmentAccesses(context.Context, string) ([]model.EnvironmentAccess, error) {
	out := make([]model.EnvironmentAccess, 0, len(s.accesses))
	for _, access := range s.accesses {
		out = append(out, s.hydrateAccess(access))
	}
	return out, nil
}

func (s *initializationEnvironmentStore) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	for _, access := range s.accesses {
		if access.Id == accessId {
			return s.hydrateAccess(access), nil
		}
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *initializationEnvironmentStore) CreateEnvironmentAccess(_ context.Context, access model.EnvironmentAccess) error {
	s.accesses = append(s.accesses, access)
	return nil
}

func (s *initializationEnvironmentStore) UpdateEnvironmentAccess(_ context.Context, access model.EnvironmentAccess) error {
	for index := range s.accesses {
		if s.accesses[index].Id == access.Id {
			s.accesses[index] = access
			return nil
		}
	}
	return repository.ErrNotFound
}

func (s *initializationEnvironmentStore) DeleteEnvironmentAccess(_ context.Context, _ string, accessId string) error {
	for index := range s.accesses {
		if s.accesses[index].Id == accessId {
			s.accesses = append(s.accesses[:index], s.accesses[index+1:]...)
			return nil
		}
	}
	return nil
}

func (s *initializationEnvironmentStore) EnvironmentNodeAccess(_ context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	if s.nodeAccess == nil {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	binding, ok := s.nodeAccess[environmentId+":"+nodeId]
	if !ok {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	return binding, nil
}

func (s *initializationEnvironmentStore) SetEnvironmentNodeAccess(_ context.Context, binding model.EnvironmentNodeAccess) error {
	if s.nodeAccess == nil {
		s.nodeAccess = make(map[string]model.EnvironmentNodeAccess)
	}
	s.nodeAccess[binding.EnvironmentId+":"+binding.NodeId] = binding
	return nil
}

func (s *initializationEnvironmentStore) DeleteEnvironmentNodeAccessByAccess(_ context.Context, accessId string) error {
	for key, binding := range s.nodeAccess {
		if binding.AccessId == accessId {
			delete(s.nodeAccess, key)
		}
	}
	return nil
}
