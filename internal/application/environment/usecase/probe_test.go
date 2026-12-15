package environmentsvc

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestProbeForUserRecordsSuccessfulProbeForCurrentAccessRevision(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	store := &probeEnvironmentStore{environment: environment, access: access}
	privateKey := environmentdto.DeploymentSSHPrivateKey{PrivateKey: "private-key"}
	prober := &probeEnvironmentProber{}
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, privateKey.PrivateKey), testCredentialSecret, prober, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	result, err := service.ProbeForUser(context.Background(), "user-1", projectId, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !prober.called || prober.environment.Id != environment.Id || prober.access.Id != access.Id || prober.privateKey.PrivateKey != privateKey.PrivateKey {
		t.Fatalf("probe invocation = %#v", prober)
	}
	if !store.recorded || store.probeRevision != access.Revision || store.status != model.EnvironmentProbeStatusSucceeded {
		t.Fatalf("recorded probe = %#v", store)
	}
	if len(result.Accesses) != 1 || result.Accesses[0].LastProbeStatus == nil || *result.Accesses[0].LastProbeStatus != model.EnvironmentProbeStatusSucceeded ||
		result.Accesses[0].LastProbeRevision == nil || *result.Accesses[0].LastProbeRevision != access.Revision {
		t.Fatalf("probe result = %#v", result)
	}
	if result.Accesses[0].LastProbeDiagnostic == nil || *result.Accesses[0].LastProbeDiagnostic != "Linux SSH and Docker Compose prerequisites are ready." {
		t.Fatalf("probe diagnostic = %#v", result.Accesses[0].LastProbeDiagnostic)
	}
}

func TestProbeForUserRecordsSanitizedFailure(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	store := &probeEnvironmentStore{environment: environment, access: access}
	secret := "private-key-must-not-appear"
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, secret), testCredentialSecret, &probeEnvironmentProber{err: errors.New(secret)}, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	result, err := service.ProbeForUser(context.Background(), "user-1", projectId, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !store.recorded || store.status != model.EnvironmentProbeStatusFailed || store.diagnostic != probeFailureDiagnostic {
		t.Fatalf("recorded probe = %#v", store)
	}
	if len(result.Accesses) != 1 || result.Accesses[0].LastProbeDiagnostic == nil || strings.Contains(*result.Accesses[0].LastProbeDiagnostic, secret) {
		t.Fatalf("probe diagnostic leaks secret: %#v", result.Accesses)
	}
}

func TestProbeForUserProbesLocalAccessWithoutDeploymentCredential(t *testing.T) {
	projectId := "project-1"
	nodeId := testNodeId
	environment := model.Environment{
		Id: "environment-local", ProjectId: projectId, Platform: model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/pomelo-orbit", TargetRevision: 1,
	}
	access := model.EnvironmentAccess{
		Id: "access-local", EnvironmentId: environment.Id, Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeId, Revision: 1,
	}
	store := &probeEnvironmentStore{environment: environment, access: access}
	prober := &localProbeEnvironmentProber{}
	service := New(store, probeProjectReader{}, nil, "", prober, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	result, err := service.ProbeForUser(context.Background(), "user-1", projectId, "")
	if err != nil {
		t.Fatal(err)
	}
	if !prober.localCalled || store.status != model.EnvironmentProbeStatusSucceeded {
		t.Fatalf("local probe = %#v store=%#v", prober, store)
	}
	if len(result.Accesses) != 1 || result.Accesses[0].LastProbeDiagnostic == nil || *result.Accesses[0].LastProbeDiagnostic != "Local Docker and Docker Compose prerequisites are ready." {
		t.Fatalf("local probe result = %#v", result)
	}
}

func TestProbeForUserRejectsLocalAccessOwnedByAnotherNode(t *testing.T) {
	otherNode := "node-b"
	environment := model.Environment{
		Id: "environment-local", ProjectId: "project-1", Platform: model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/pomelo-orbit", TargetRevision: 1,
	}
	access := model.EnvironmentAccess{
		Id: "access-local", EnvironmentId: environment.Id, Name: "local",
		TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &otherNode, Revision: 1,
	}
	store := &probeEnvironmentStore{environment: environment, access: access}
	prober := &localProbeEnvironmentProber{}
	service := New(store, probeProjectReader{}, nil, "", prober, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	_, err := service.ProbeForUser(context.Background(), "user-1", "project-1", access.Id)
	if !apperror.IsKind(err, apperror.KindValidation) || prober.localCalled {
		t.Fatalf("probe other node local access = err:%v called:%t", err, prober.localCalled)
	}
}

func TestProbeForUserRecordsAndLogsRunnerDiagnostic(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	store := &probeEnvironmentStore{environment: environment, access: access}
	diagnostic := "SSH key authentication failed for the configured user: ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain"
	var logBuffer bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuffer, nil))
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, "private-key"), testCredentialSecret, &probeEnvironmentProber{err: testProbeDiagnosticError(diagnostic)}, logger).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	result, err := service.ProbeForUser(context.Background(), "user-1", projectId, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Accesses) != 1 || result.Accesses[0].LastProbeDiagnostic == nil || *result.Accesses[0].LastProbeDiagnostic != diagnostic {
		t.Fatalf("probe diagnostic = %#v", result.Accesses)
	}
	logged := logBuffer.String()
	if !strings.Contains(logged, "project environment probe failed") || !strings.Contains(logged, diagnostic) || !strings.Contains(logged, "project_id=project-1") || !strings.Contains(logged, "environment_id=environment-1") {
		t.Fatalf("probe failure log = %q", logged)
	}
}

type testProbeDiagnosticError string

func (e testProbeDiagnosticError) Error() string {
	return string(e)
}

func (e testProbeDiagnosticError) ProbeDiagnostic() string {
	return string(e)
}

func TestProbeForUserRecordsHostKeyFingerprintOnFirstSuccess(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	access.SSH.HostKeyFingerprint = ""
	store := &probeEnvironmentStore{environment: environment, access: access}
	fingerprint := "SHA256:recordedhostkeyfingerprintvalueabcdefghijk="
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, "private-key"), testCredentialSecret, &probeEnvironmentProber{fingerprint: fingerprint}, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	result, err := service.ProbeForUser(context.Background(), "user-1", projectId, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !store.updated || store.access.SSH.HostKeyFingerprint != fingerprint {
		t.Fatalf("recorded fingerprint = %#v", store)
	}
	if len(result.Accesses) != 1 || result.Accesses[0].SSH.HostKeyFingerprint != fingerprint || result.Accesses[0].Revision != access.Revision {
		t.Fatalf("probe result = %#v", result)
	}
	if !store.recorded || store.status != model.EnvironmentProbeStatusSucceeded {
		t.Fatalf("recorded probe = %#v", store)
	}
}

func TestUpdateEnvironmentForUserWorkspaceChangeKeepsSSHAccessIdentity(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	environment.Code = "demo"
	store := &updateEnvironmentStore{environment: environment, access: access}
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, "private-key"), testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	updated, err := service.UpdateEnvironmentForUser(context.Background(), "user-1", projectId, environmentdto.UpdateEnvironmentInput{
		Platform:      model.EnvironmentPlatformLinux,
		WorkspaceRoot: "/srv/pomelo-orbit/next",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !store.updated || store.environment.TargetRevision != environment.TargetRevision+1 || store.environment.WorkspaceRoot != "/srv/pomelo-orbit/next" {
		t.Fatalf("stored environment = %#v", store.environment)
	}
	if len(updated.Accesses) != 1 || updated.Accesses[0].SSH == nil || updated.Accesses[0].SSH.HostKeyFingerprint != access.SSH.HostKeyFingerprint {
		t.Fatalf("SSH identity was not preserved: %#v", updated.Accesses)
	}
}

func TestUpdateAccessForUserKeepsDeploymentCredentialForSSHTargetChange(t *testing.T) {
	projectId := "project-1"
	environment, access := testProbeEnvironment(projectId)
	environment.Code = "environment"
	store := &updateEnvironmentStore{environment: environment, access: access}
	service := New(
		store,
		probeProjectReader{},
		credentialsForAccess(t, access, "private-key"),
		testCredentialSecret,
		nil,
		nil,
	).WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	updated, err := service.UpdateAccessForUser(context.Background(), "user-1", projectId, access.Id, environmentdto.UpdateAccessInput{
		Name: access.Name,
		SSH: &environmentdto.SSHAccessInput{
			Host: "198.51.100.10", Port: 22, Username: "deploy",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !store.accessUpdated || len(updated.Accesses) != 1 || updated.Accesses[0].SSH == nil || updated.Accesses[0].SSH.Host != "198.51.100.10" {
		t.Fatalf("updated access = %#v", updated)
	}
	if store.access.SSH == nil || store.access.SSH.CredentialId != access.SSH.CredentialId || store.access.SSH.CredentialRevision != access.SSH.CredentialRevision {
		t.Fatalf("stored credential binding = %#v", store.access.SSH)
	}
	if store.access.SSH.HostKeyFingerprint != "" {
		t.Fatalf("SSH target change retained host key fingerprint: %#v", store.access.SSH)
	}
	if store.access.Revision != access.Revision+1 {
		t.Fatalf("SSH target change did not bump access revision: %#v", store.access)
	}
}

func TestProbeForUserRejectsStaleResult(t *testing.T) {
	environment, access := testProbeEnvironment("project-1")
	store := &probeEnvironmentStore{environment: environment, access: access, stale: true}
	service := New(store, probeProjectReader{}, credentialsForAccess(t, access, "private-key"), testCredentialSecret, &probeEnvironmentProber{}, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId})

	_, err := service.ProbeForUser(context.Background(), "user-1", environment.ProjectId, access.Id)
	if err == nil || !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("ProbeForUser error = %v", err)
	}
}

func TestProbeForUserRecordsUninitializedSSHTargetWithoutCallingRunner(t *testing.T) {
	environment, access := testProbeEnvironment("project-1")
	access.SSH.CredentialId = ""
	access.SSH.CredentialRevision = 0
	store := &probeEnvironmentStore{environment: environment, access: access}
	prober := &probeEnvironmentProber{}

	result, err := New(store, probeProjectReader{}, &memoryEnvironmentCredentials{}, testCredentialSecret, prober, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
		ProbeForUser(context.Background(), "user-1", environment.ProjectId, access.Id)
	if err != nil {
		t.Fatal(err)
	}
	if prober.called || !store.recorded || store.status != model.EnvironmentProbeStatusFailed || store.diagnostic != probeInitializationDiagnostic {
		t.Fatalf("uninitialized probe = result=%#v prober=%#v store=%#v", result, prober, store)
	}
}

type updateEnvironmentStore struct {
	repository.EnvironmentStore
	environment   model.Environment
	access        model.EnvironmentAccess
	updated       bool
	accessUpdated bool
}

func (s *updateEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return s.environment, nil
}

func (s *updateEnvironmentStore) UpdateEnvironment(_ context.Context, environment model.Environment) error {
	s.updated = true
	s.environment = environment
	return nil
}

func (s *updateEnvironmentStore) ListEnvironmentAccesses(context.Context, string) ([]model.EnvironmentAccess, error) {
	if s.access.Id == "" {
		return nil, nil
	}
	return []model.EnvironmentAccess{s.access}, nil
}

func (s *updateEnvironmentStore) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	if s.access.Id == accessId {
		return s.access, nil
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *updateEnvironmentStore) UpdateEnvironmentAccess(_ context.Context, access model.EnvironmentAccess) error {
	s.accessUpdated = true
	s.access = access
	return nil
}

func (s *updateEnvironmentStore) EnvironmentNodeAccess(_ context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	if s.access.Id == "" {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	return model.EnvironmentNodeAccess{EnvironmentId: environmentId, NodeId: nodeId, AccessId: s.access.Id}, nil
}

type probeEnvironmentStore struct {
	repository.EnvironmentStore
	environment   model.Environment
	access        model.EnvironmentAccess
	recorded      bool
	updated       bool
	stale         bool
	probeRevision int64
	status        string
	diagnostic    string
}

func (s *probeEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return s.environment, nil
}

func (s *probeEnvironmentStore) UpdateEnvironment(_ context.Context, environment model.Environment) error {
	s.updated = true
	s.environment = environment
	return nil
}

func (s *probeEnvironmentStore) ListEnvironmentAccesses(context.Context, string) ([]model.EnvironmentAccess, error) {
	if s.access.Id == "" {
		return nil, nil
	}
	return []model.EnvironmentAccess{s.access}, nil
}

func (s *probeEnvironmentStore) EnvironmentAccess(_ context.Context, accessId string) (model.EnvironmentAccess, error) {
	if s.access.Id == accessId {
		return s.access, nil
	}
	return model.EnvironmentAccess{}, repository.ErrNotFound
}

func (s *probeEnvironmentStore) EnvironmentNodeAccess(_ context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	if s.access.Id == "" {
		return model.EnvironmentNodeAccess{}, repository.ErrNotFound
	}
	return model.EnvironmentNodeAccess{EnvironmentId: environmentId, NodeId: nodeId, AccessId: s.access.Id}, nil
}

func (s *probeEnvironmentStore) RecordAccessHostKey(_ context.Context, access model.EnvironmentAccess, fingerprint string) (bool, error) {
	if s.stale || s.access.Id != access.Id || s.access.Revision != access.Revision || !s.access.IsSSH() ||
		(s.access.SSH.HostKeyFingerprint != "" && s.access.SSH.HostKeyFingerprint != fingerprint) {
		return false, nil
	}
	s.updated = true
	s.access.SSH.HostKeyFingerprint = fingerprint
	return true, nil
}

func (s *probeEnvironmentStore) RecordAccessProbe(_ context.Context, _ string, revision int64, status string, probedAt time.Time, diagnostic string) (bool, error) {
	s.recorded = true
	s.probeRevision = revision
	s.status = status
	s.diagnostic = diagnostic
	if !s.stale {
		s.access.LastProbeRevision = &revision
		s.access.LastProbeStatus = &status
		s.access.LastProbeAt = &probedAt
		s.access.LastProbeDiagnostic = &diagnostic
	}
	return !s.stale, nil
}

type probeProjectReader struct{ repository.ProjectReader }

func (probeProjectReader) Project(_ context.Context, projectId string) (model.Project, error) {
	return model.Project{Id: projectId}, nil
}

func (probeProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type probeEnvironmentProber struct {
	called      bool
	environment model.Environment
	access      model.EnvironmentAccess
	privateKey  environmentdto.DeploymentSSHPrivateKey
	fingerprint string
	err         error
}

type localProbeEnvironmentProber struct {
	localCalled bool
	err         error
}

func (p *localProbeEnvironmentProber) Probe(context.Context, model.Environment, model.EnvironmentAccess, environmentdto.DeploymentSSHPrivateKey) (string, error) {
	return "", p.err
}

func (p *localProbeEnvironmentProber) ProbeLocal(context.Context, model.Environment, model.EnvironmentAccess) error {
	p.localCalled = true
	return p.err
}

func (p *probeEnvironmentProber) ProbeLocal(context.Context, model.Environment, model.EnvironmentAccess) error {
	return p.err
}

func (p *probeEnvironmentProber) Probe(_ context.Context, environment model.Environment, access model.EnvironmentAccess, privateKey environmentdto.DeploymentSSHPrivateKey) (string, error) {
	p.called = true
	p.environment = environment
	p.access = access
	p.privateKey = privateKey
	if p.err != nil {
		return "", p.err
	}
	if p.fingerprint != "" {
		return p.fingerprint, nil
	}
	return "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde=", nil
}

func testProbeEnvironment(projectId string) (model.Environment, model.EnvironmentAccess) {
	env := model.Environment{
		Id:             "environment-1",
		ProjectId:      projectId,
		Code:           "environment",
		Platform:       model.EnvironmentPlatformLinux,
		WorkspaceRoot:  "/srv/pomelo-orbit",
		TargetRevision: 7,
	}
	access := model.EnvironmentAccess{
		Id:            "access-ssh-1",
		EnvironmentId: env.Id,
		Name:          "ssh-primary",
		TargetType:    model.EnvironmentTargetTypeSSH,
		Revision:      5,
		SSH: &model.EnvironmentSSHTarget{
			Host:               "192.0.2.10",
			Port:               22,
			Username:           "deploy",
			CredentialId:       "credential-1",
			CredentialRevision: 3,
			HostKeyFingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde=",
			HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated,
		},
	}
	return env, access
}
