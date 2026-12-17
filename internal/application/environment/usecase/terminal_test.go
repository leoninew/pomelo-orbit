package environmentsvc

import (
	"context"
	"testing"
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type terminalProjectReader struct {
	repository.ProjectReader
	member       bool
	memberChecks int
}

func (p *terminalProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}

func (p *terminalProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	p.memberChecks++
	return p.member, nil
}

func newTestTerminalService(t *testing.T) (*TerminalService, *memoryEnvironmentStore, *terminalProjectReader, *memoryEnvironmentCredentials) {
	t.Helper()
	env, access := readyTargetEnvironment()
	env.Code = "project"
	store := &memoryEnvironmentStore{environment: env, access: access}
	projects := &terminalProjectReader{member: true}
	credentials := credentialsForAccess(t, store.access, "managed-private-key")
	environments := New(store, projects, credentials, testCredentialSecret, nil, nil).
		WithLocalDisplay(environmentdto.LocalDisplaySnapshot{NodeId: testNodeId, Platform: model.EnvironmentPlatformLinux, Username: "orbit"})
	return NewTerminalService(environments), store, projects, credentials
}

func TestTerminalTicketBindsManagedIdentityAndCannotBeReplayed(t *testing.T) {
	svc, store, _, _ := newTestTerminalService(t)
	ctx := context.Background()
	ticket, err := svc.IssueTicket(ctx, "orbit-user", store.environment.ProjectId)
	if err != nil {
		t.Fatal(err)
	}
	grant, release, err := svc.RedeemTicket(ctx, store.environment.ProjectId, ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if grant.ActorId != "orbit-user" || grant.Target.Access.SSH.Username != "orbit" ||
		grant.Target.Access.SSH.Host != store.access.SSH.Host || grant.Target.PrivateKey.PrivateKey != "managed-private-key" {
		t.Fatal("terminal did not bind the actor and managed SSH identity")
	}
	if _, _, err := svc.RedeemTicket(ctx, store.environment.ProjectId, ticket); !apperror.IsKind(err, apperror.KindUnauthorized) {
		t.Fatalf("replayed ticket error = %v", err)
	}
}

func TestTerminalConnectsIndependentlyOfDockerProbe(t *testing.T) {
	for _, scenario := range []string{"local", "stale probe", "failed probe", "never probed"} {
		t.Run(scenario, func(t *testing.T) {
			svc, store, _, _ := newTestTerminalService(t)
			switch scenario {
			case "local":
				nodeId := testNodeId
				store.access.TargetType = model.EnvironmentTargetTypeLocal
				store.access.LocalNodeId = &nodeId
				store.access.SSH = nil
			case "stale probe":
				store.environment.TargetRevision++
			case "failed probe":
				store.access.LastProbeStatus = policyPointer(model.EnvironmentProbeStatusFailed)
			case "never probed":
				store.access.LastProbeStatus, store.access.LastProbeRevision = nil, nil
			}
			ctx := context.Background()
			ticket, err := svc.IssueTicket(ctx, "actor", store.environment.ProjectId)
			if err != nil {
				t.Fatal(err)
			}
			grant, release, err := svc.RedeemTicket(ctx, store.environment.ProjectId, ticket)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			store.access.LastProbeStatus = policyPointer(model.EnvironmentProbeStatusFailed)
			if err := svc.ValidateSession(ctx, grant); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTerminalRejectsNonMember(t *testing.T) {
	svc, store, projects, _ := newTestTerminalService(t)
	projects.member = false
	if _, err := svc.IssueTicket(context.Background(), "actor", store.environment.ProjectId); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member ticket error = %v", err)
	}
}

func TestTerminalTicketExpiresAndPinsTargetRevision(t *testing.T) {
	for _, scenario := range []string{"expired", "target changed", "credential changed", "membership removed"} {
		t.Run(scenario, func(t *testing.T) {
			svc, store, projects, credentials := newTestTerminalService(t)
			ticket, err := svc.IssueTicket(context.Background(), "actor", store.environment.ProjectId)
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "expired":
				for key, value := range svc.tickets {
					value.expiresAt = time.Now().Add(-time.Second)
					svc.tickets[key] = value
				}
			case "target changed":
				store.environment.TargetRevision++
				store.access.LastProbeRevision = &store.access.Revision
			case "credential changed":
				credentials.items[0].Revision++
			case "membership removed":
				projects.member = false
			}
			if _, _, err := svc.RedeemTicket(context.Background(), store.environment.ProjectId, ticket); err == nil {
				t.Fatal("redeemed an expired or stale terminal ticket")
			}
		})
	}
}

func TestTerminalQuotaIsReleasedOnce(t *testing.T) {
	svc, store, _, _ := newTestTerminalService(t)
	ctx := context.Background()
	issue := func() string {
		t.Helper()
		ticket, err := svc.IssueTicket(ctx, "actor", store.environment.ProjectId)
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	var releases []func()
	for range maxUserTerminals {
		_, release, err := svc.RedeemTicket(ctx, store.environment.ProjectId, issue())
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
		defer release()
	}
	if _, _, err := svc.RedeemTicket(ctx, store.environment.ProjectId, issue()); !apperror.IsKind(err, apperror.KindUnavailable) {
		t.Fatalf("over-quota ticket error = %v", err)
	}
	releases[0]()
	releases[0]()
	_, release, err := svc.RedeemTicket(ctx, store.environment.ProjectId, issue())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
}

func TestTerminalSessionRejectsRevokedMembershipTargetOrCredential(t *testing.T) {
	for _, scenario := range []string{"membership", "target", "credential"} {
		t.Run(scenario, func(t *testing.T) {
			svc, store, projects, credentials := newTestTerminalService(t)
			ctx := context.Background()
			ticket, err := svc.IssueTicket(ctx, "actor", store.environment.ProjectId)
			if err != nil {
				t.Fatal(err)
			}
			grant, release, err := svc.RedeemTicket(ctx, store.environment.ProjectId, ticket)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			if err := svc.ValidateSession(ctx, grant); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "membership":
				projects.member = false
			case "target":
				store.environment.TargetRevision++
			case "credential":
				credentials.items[0].Revision++
			}
			if err := svc.ValidateSession(ctx, grant); err == nil {
				t.Fatal("continued terminal session after access or target changed")
			}
		})
	}
}

func TestTerminalIssueTicketCapsPendingTicketsPerUser(t *testing.T) {
	svc, store, _, _ := newTestTerminalService(t)
	ctx := context.Background()

	var actorATickets []string
	for range maxUserTerminalTickets + 2 {
		ticket, err := svc.IssueTicket(ctx, "actor-a", store.environment.ProjectId)
		if err != nil {
			t.Fatalf("IssueTicket(actor-a): %v", err)
		}
		actorATickets = append(actorATickets, ticket)
		time.Sleep(time.Millisecond)
	}

	actorBTicket, err := svc.IssueTicket(ctx, "actor-b", store.environment.ProjectId)
	if err != nil {
		t.Fatalf("IssueTicket(actor-b): %v", err)
	}

	svc.mu.Lock()
	totalPending := len(svc.tickets)
	svc.mu.Unlock()
	if totalPending != maxUserTerminalTickets+1 {
		t.Fatalf("total pending tickets = %d, want %d", totalPending, maxUserTerminalTickets+1)
	}

	// The two oldest tickets for actor-a must have been evicted.
	for i := range 2 {
		if _, _, err := svc.RedeemTicket(ctx, store.environment.ProjectId, actorATickets[i]); !apperror.IsKind(err, apperror.KindUnauthorized) {
			t.Fatalf("evicted ticket[%d] redeem err = %v, want unauthorized", i, err)
		}
	}

	// Actor B's ticket remains untouched and redeemable.
	_, releaseB, err := svc.RedeemTicket(ctx, store.environment.ProjectId, actorBTicket)
	if err != nil {
		t.Fatalf("actor-b ticket redeem err = %v", err)
	}
	releaseB()

	// The newest ticket for actor-a remains redeemable.
	_, releaseA, err := svc.RedeemTicket(ctx, store.environment.ProjectId, actorATickets[len(actorATickets)-1])
	if err != nil {
		t.Fatalf("newest actor-a ticket redeem err = %v", err)
	}
	releaseA()
}

func TestTerminalGuardsNilSSHConfig(t *testing.T) {
	svc, store, _, _ := newTestTerminalService(t)
	ctx := context.Background()

	grant := TerminalGrant{
		ActorId:   "actor",
		ProjectId: store.environment.ProjectId,
		Target:    testGrantTargetWithoutSSH(store),
	}
	if username := svc.RuntimeUsername(grant); username != "" {
		t.Fatalf("RuntimeUsername with nil SSH = %q, want empty", username)
	}
	if err := svc.ValidateSession(ctx, grant); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("ValidateSession with nil SSH err = %v, want KindConflict", err)
	}
	if _, err := svc.ConfirmConnection(ctx, grant, "SHA256:abc"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("ConfirmConnection with nil SSH err = %v, want KindConflict", err)
	}
}

func testGrantTargetWithoutSSH(store *memoryEnvironmentStore) environmentport.Target {
	return environmentport.Target{
		Environment: store.environment,
		Access: model.EnvironmentAccess{
			Id:            store.access.Id,
			EnvironmentId: store.environment.Id,
			TargetType:    model.EnvironmentTargetTypeSSH,
			Revision:      store.access.Revision,
			SSH:           nil,
		},
	}
}
