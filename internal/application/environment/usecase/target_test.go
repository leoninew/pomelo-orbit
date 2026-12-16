package environmentsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testNodeId = "node-a"

type targetEnvironmentStore struct {
	repository.EnvironmentStore
	environment model.Environment
	access      model.EnvironmentAccess
	accesses    []model.EnvironmentAccess
	noActive    bool
	err         error
}

func (s *targetEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return s.environment, s.err
}

func (s *targetEnvironmentStore) EnvironmentNodeAccess(_ context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	if s.noActive {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	return model.EnvironmentNodeAccess{
		EnvironmentId: environmentId,
		NodeId:        nodeId,
		AccessId:      s.access.Id,
	}, nil
}

func (s *targetEnvironmentStore) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	if s.access.Id == accessId {
		return s.access, nil
	}
	for _, item := range s.accesses {
		if item.Id == accessId {
			return item, nil
		}
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *targetEnvironmentStore) ListEnvironmentAccesses(context.Context, string) ([]model.EnvironmentAccess, error) {
	if len(s.accesses) > 0 {
		return append([]model.EnvironmentAccess(nil), s.accesses...), nil
	}
	if s.access.Id != "" {
		return []model.EnvironmentAccess{s.access}, nil
	}
	return nil, nil
}

func TestTargetResolverRejectsUnavailableTargets(t *testing.T) {
	env, baseAccess := readyTargetEnvironment()
	cases := []struct {
		name   string
		access model.EnvironmentAccess
		want   string
	}{
		{name: "missing host key fingerprint", access: withHostKeyFingerprint(baseAccess, ""), want: "fingerprint is not pinned"},
		{name: "credential revision mismatch", access: withCredentialRevisionOnAccess(baseAccess, baseAccess.SSH.CredentialRevision+1), want: "credential binding is invalid"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			resolver := NewTargetResolver(&targetEnvironmentStore{environment: env, access: tt.access}, credentialsForAccess(t, baseAccess, "secret-key"), testCredentialSecret, testNodeId)
			_, err := resolver.ResolveProjectTarget(context.Background(), env.ProjectId)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ResolveProjectTarget error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestTargetResolverRejectsUnselectedNodeAccessWithoutLocalFallback(t *testing.T) {
	env, localAccess := readyLocalTargetEnvironment()
	resolver := NewTargetResolver(&targetEnvironmentStore{
		environment: env,
		access:      localAccess,
		noActive:    true,
	}, nil, "", testNodeId)
	_, err := resolver.ResolveProjectTarget(context.Background(), env.ProjectId)
	if !apperror.IsKind(err, apperror.KindValidation) || apperror.Classify(err).Code != "environment_access_not_selected" {
		t.Fatalf("ResolveProjectTarget without active access error = %v (code=%q), want validation environment_access_not_selected", err, apperror.Classify(err).Code)
	}
}

func TestTargetResolverRejectsLocalAccessOwnedByAnotherNode(t *testing.T) {
	env, localAccess := readyLocalTargetEnvironment()
	otherNode := "node-other"
	localAccess.LocalNodeId = &otherNode
	resolver := NewTargetResolver(&targetEnvironmentStore{
		environment: env,
		access:      localAccess,
	}, nil, "", testNodeId)
	_, err := resolver.ResolveProjectTarget(context.Background(), env.ProjectId)
	if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "not bound to the current Orbit node") {
		t.Fatalf("ResolveProjectTarget for another node local access = %v", err)
	}
}

func TestTargetResolverReturnsLocalTargetWithoutCredential(t *testing.T) {
	env, localAccess := readyLocalTargetEnvironment()
	target, err := NewTargetResolver(&targetEnvironmentStore{environment: env, access: localAccess}, nil, "", testNodeId).ResolveProjectTarget(context.Background(), env.ProjectId)
	if err != nil {
		t.Fatal(err)
	}
	if target.Environment != env || target.Access.Id != localAccess.Id || target.PrivateKey != nil {
		t.Fatalf("local target = %#v", target)
	}
}

func TestTargetResolverRejectsLocalTargetWithoutWorkspaceRoot(t *testing.T) {
	env, localAccess := readyLocalTargetEnvironment()
	env.WorkspaceRoot = ""
	_, err := NewTargetResolver(&targetEnvironmentStore{environment: env, access: localAccess}, nil, "", testNodeId).ResolveProjectTarget(context.Background(), env.ProjectId)
	if err == nil || !strings.Contains(err.Error(), "workspace_root must be configured") {
		t.Fatalf("ResolveProjectTarget error = %v", err)
	}
}

func TestTargetResolverMapsMissingEnvironmentToValidation(t *testing.T) {
	resolver := NewTargetResolver(&targetEnvironmentStore{err: repository.ErrNotFound}, nil, "", testNodeId)
	_, err := resolver.ResolveProjectTarget(context.Background(), "project-1")
	if err == nil || !strings.Contains(err.Error(), "not configured") || errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("ResolveProjectTarget error = %v", err)
	}
}

func TestTargetResolverResolvesExplicitAccessById(t *testing.T) {
	env, sshAccess := readyTargetEnvironment()
	_, localAccess := readyLocalTargetEnvironment()
	resolver := NewTargetResolver(&targetEnvironmentStore{
		environment: env,
		access:      localAccess,
		accesses:    []model.EnvironmentAccess{localAccess, sshAccess},
	}, credentialsForAccess(t, sshAccess, "secret-key"), testCredentialSecret, testNodeId)

	target, err := resolver.ResolveProjectTargetByAccess(context.Background(), env.ProjectId, sshAccess.Id)
	if err != nil || target.Access.Id != sshAccess.Id || target.PrivateKey == nil {
		t.Fatalf("ResolveProjectTargetByAccess(%q) = %+v, err = %v", sshAccess.Id, target, err)
	}
}

func TestTargetResolverUsesCurrentEnvironmentRegardlessOfProbeHistory(t *testing.T) {
	failed, succeeded := model.EnvironmentProbeStatusFailed, model.EnvironmentProbeStatusSucceeded
	staleRevision := int64(1)
	for _, targetType := range []string{model.EnvironmentTargetTypeLocal, model.EnvironmentTargetTypeSSH} {
		for _, test := range []struct {
			name   string
			status *string
		}{
			{name: "never probed"},
			{name: "failed probe", status: &failed},
			{name: "stale successful probe", status: &succeeded},
		} {
			t.Run(targetType+"/"+test.name, func(t *testing.T) {
				var env model.Environment
				var access model.EnvironmentAccess
				var credentials *memoryEnvironmentCredentials
				if targetType == model.EnvironmentTargetTypeLocal {
					env, access = readyLocalTargetEnvironment()
				} else {
					env, access = readyTargetEnvironment()
					credentials = credentialsForAccess(t, access, "secret-key")
				}
				access.LastProbeStatus, access.LastProbeRevision = test.status, &staleRevision
				if test.status == nil {
					access.LastProbeRevision = nil
				}
				resolver := NewTargetResolver(&targetEnvironmentStore{environment: env, access: access}, credentials, testCredentialSecret, testNodeId)
				target, err := resolver.ResolveProjectTarget(context.Background(), env.ProjectId)
				if err != nil {
					t.Fatal(err)
				}
				if target.Environment != env || target.Access.Id != access.Id || (targetType == model.EnvironmentTargetTypeSSH && target.PrivateKey == nil) {
					t.Fatalf("resolved target = %#v", target)
				}
			})
		}
	}
}

func readyTargetEnvironment() (model.Environment, model.EnvironmentAccess) {
	revision := int64(2)
	status := model.EnvironmentProbeStatusSucceeded
	env := model.Environment{
		Id: "environment-1", ProjectId: "project-1",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/orbit", TargetRevision: revision,
	}
	access := model.EnvironmentAccess{
		Id: "access-ssh-1", EnvironmentId: env.Id, Name: "ssh-primary",
		TargetType: model.EnvironmentTargetTypeSSH, Revision: revision,
		LastProbeRevision: &revision, LastProbeStatus: &status,
		SSH: &model.EnvironmentSSHTarget{
			Host: "host.example.test", Port: 22, Username: "orbit",
			CredentialId: "credential-1", CredentialRevision: revision,
			HostKeyFingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde=",
			HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated,
		},
	}
	return env, access
}

func readyLocalTargetEnvironment() (model.Environment, model.EnvironmentAccess) {
	revision := int64(2)
	status := model.EnvironmentProbeStatusSucceeded
	nodeId := testNodeId
	env := model.Environment{
		Id: "environment-1", ProjectId: "project-1",
		Platform: model.EnvironmentPlatformLinux, WorkspaceRoot: "/srv/pomelo-orbit", TargetRevision: revision,
	}
	access := model.EnvironmentAccess{
		Id: "access-local-1", EnvironmentId: env.Id, Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeId,
		Revision: revision, LastProbeRevision: &revision, LastProbeStatus: &status,
	}
	return env, access
}

func withCredentialRevisionOnAccess(access model.EnvironmentAccess, revision int64) model.EnvironmentAccess {
	ssh := *access.SSH
	ssh.CredentialRevision = revision
	access.SSH = &ssh
	return access
}

func withHostKeyFingerprint(access model.EnvironmentAccess, fingerprint string) model.EnvironmentAccess {
	ssh := *access.SSH
	ssh.HostKeyFingerprint = fingerprint
	access.SSH = &ssh
	return access
}
