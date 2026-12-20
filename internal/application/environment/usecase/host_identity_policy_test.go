package environmentsvc

import (
	"context"
	"reflect"
	"testing"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestHostIdentityPolicyLifecycleAcrossSaveEntrypoints(t *testing.T) {
	for _, entrypoint := range []string{"initialization", "update", "prepare"} {
		t.Run(entrypoint, func(t *testing.T) {
			for _, scenario := range []struct {
				name     string
				before   string
				incoming *string
				changed  bool
			}{
				{name: "omitted", before: model.EnvironmentHostIdentityPolicyStable},
				{name: "same", before: model.EnvironmentHostIdentityPolicyStable, incoming: policyPointer(model.EnvironmentHostIdentityPolicyStable)},
				{name: "enable", before: model.EnvironmentHostIdentityPolicyNegotiated, incoming: policyPointer(model.EnvironmentHostIdentityPolicyStable), changed: true},
				{name: "disable", before: model.EnvironmentHostIdentityPolicyStable, incoming: policyPointer(model.EnvironmentHostIdentityPolicyNegotiated), changed: true},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					beforeEnv, beforeAccess := testProbeEnvironment("project-1")
					beforeAccess.SSH.HostIdentityPolicy = scenario.before
					revision, status := beforeAccess.Revision, model.EnvironmentProbeStatusSucceeded
					beforeAccess.LastProbeRevision, beforeAccess.LastProbeStatus = &revision, &status
					credentials := credentialsForAccess(t, beforeAccess, "private-key")
					originalCredential := credentials.items[0]
					store := &memoryEnvironmentStore{
						environment: beforeEnv,
						accesses:    []model.EnvironmentAccess{beforeAccess},
						nodeAccess: map[string]model.EnvironmentNodeAccess{
							beforeEnv.Id + ":" + testNodeId: {EnvironmentId: beforeEnv.Id, NodeId: testNodeId, AccessId: beforeAccess.Id},
						},
						credentials: credentials,
						found:       true,
					}
					prober := &probeEnvironmentProber{}
					service := New(store, initializationProjectReader{}, credentials, testCredentialSecret, prober, nil).
						WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
						WithTransactionRunner(accessTestTxRunner{})
					sshInput := &environmentdto.SSHAccessInput{
						Host: beforeAccess.SSH.Host, Port: beforeAccess.SSH.Port,
						Username: beforeAccess.SSH.Username, HostIdentityPolicy: scenario.incoming,
					}
					var view environmentdto.View
					var err error
					switch entrypoint {
					case "initialization":
						view, err = service.SaveInitialization(context.Background(), "user", beforeEnv.ProjectId, environmentdto.InitializationInput{
							TargetType:    model.EnvironmentTargetTypeSSH,
							Platform:      beforeEnv.Platform,
							WorkspaceRoot: beforeEnv.WorkspaceRoot,
							AccessName:    beforeAccess.Name,
							SSH:           sshInput,
						})
					case "update":
						view, err = service.UpdateAccessForUser(context.Background(), "user", beforeEnv.ProjectId, beforeAccess.Id, environmentdto.UpdateAccessInput{
							Name: beforeAccess.Name,
							SSH:  sshInput,
						})
					case "prepare":
						var command environmentdto.SSHCommandView
						command, err = service.PrepareSSHInitialization(context.Background(), "user", beforeEnv.ProjectId, environmentdto.InitializationInput{
							TargetType:    model.EnvironmentTargetTypeSSH,
							Platform:      beforeEnv.Platform,
							WorkspaceRoot: beforeEnv.WorkspaceRoot,
							AccessName:    beforeAccess.Name,
							SSH:           sshInput,
						})
						view = command.Environment
					}
					if err != nil {
						t.Fatal(err)
					}
					expectedPolicy, expectedPin, expectedRevision := scenario.before, beforeAccess.SSH.HostKeyFingerprint, beforeAccess.Revision
					if scenario.incoming != nil {
						expectedPolicy = *scenario.incoming
					}
					if scenario.changed {
						expectedPin, expectedRevision = "", expectedRevision+1
					}
					if len(view.Accesses) != 1 || view.Accesses[0].SSH == nil {
						t.Fatalf("unexpected accesses: %+v", view.Accesses)
					}
					got := view.Accesses[0]
					if got.SSH.HostIdentityPolicy != expectedPolicy || got.SSH.HostKeyFingerprint != expectedPin || got.Revision != expectedRevision {
						t.Fatalf("policy lifecycle: access=%+v ssh=%+v", got, got.SSH)
					}
					if got.LastProbeRevision == nil || *got.LastProbeRevision != revision || got.LastProbeStatus == nil || *got.LastProbeStatus != status {
						t.Fatalf("save rewrote probe history: %+v", got)
					}
					if prober.called || len(credentials.items) != 1 || !reflect.DeepEqual(credentials.items[0], originalCredential) {
						t.Fatal("save connected to SSH or changed deployment credentials")
					}
				})
			}
		})
	}
}

func TestHostIdentityPolicyRejectsInvalidExternalValuesBeforeSaving(t *testing.T) {
	for _, policy := range []string{"", "unknown"} {
		t.Run(policy, func(t *testing.T) {
			beforeEnv, beforeAccess := testProbeEnvironment("project-1")
			store := &memoryEnvironmentStore{environment: beforeEnv, access: beforeAccess}
			_, err := New(store, probeProjectReader{}, nil, "", nil, nil).
				WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId}).
				UpdateAccessForUser(context.Background(), "user", beforeEnv.ProjectId, beforeAccess.Id, environmentdto.UpdateAccessInput{
					Name: beforeAccess.Name,
					SSH: &environmentdto.SSHAccessInput{
						Host: beforeAccess.SSH.Host, Port: beforeAccess.SSH.Port,
						Username: beforeAccess.SSH.Username, HostIdentityPolicy: &policy,
					},
				})
			if !apperror.IsKind(err, apperror.KindValidation) || store.accessUpdated {
				t.Fatalf("invalid policy: err=%v saved=%v", err, store.accessUpdated)
			}
		})
	}
}

func policyPointer(policy string) *string {
	return &policy
}
