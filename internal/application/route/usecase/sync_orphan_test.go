package routesvc

import (
	"context"
	"os"
	"reflect"
	"testing"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRecreatedRouteSyncAutomaticallyWithdrawsDeletedPublication(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			service, publisher, _, facts := newRouteRuleService("minio")
			current := facts.routes["minio"]
			old := current
			old.Id = "previous-minio"
			facts.routes[old.Id] = old
			delete(facts.routes, current.Id)
			confirmPreview(t, service, selectedPreview(t, service, old.Id))
			delete(facts.routes, old.Id)
			publisher.owners = map[string][]string{current.Name: {old.Id}}
			current.Enabled, current.TargetUrl = enabled, "http://new-minio:9001"
			facts.routes[current.Id] = current
			publisher.attempts, publisher.published = nil, nil
			preview, err := service.PreviewRouteSync(context.Background(), routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: current.Id})
			if err != nil {
				t.Fatal(err)
			}
			action := "withdraw"
			wantAttempts := []string{old.Id}
			if enabled {
				action = "publish"
				wantAttempts = append(wantAttempts, current.Id)
			}
			if preview.Item.RouteId != current.Id || preview.Item.Action != action {
				t.Fatalf("recreated Route exposed historical IDs or skipped cleanup: %+v", preview)
			}
			result, err := service.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, confirmInput(preview))
			if err != nil || result.Code != "route_sync_completed" || result.Result.RouteId != current.Id || !reflect.DeepEqual(publisher.attempts, wantAttempts) {
				t.Fatalf("result=%+v err=%v attempts=%v", result, err, publisher.attempts)
			}
			if publisher.publications[old.Id].Route.Enabled || enabled && publisher.publications[current.Id].Route.TargetUrl != current.TargetUrl {
				t.Fatalf("publication did not reach the current desired state: %+v", publisher.publications)
			}
		})
	}
}

func TestOrphanPublicationChangeExpiresRecreatedRoutePreview(t *testing.T) {
	for _, change := range []string{"file", "owner restored"} {
		t.Run(change, func(t *testing.T) {
			service, publisher, _, facts := newRouteRuleService("minio")
			old := facts.routes["minio"]
			old.Id = "previous-minio"
			publisher.publications = map[string]routeport.Publication{old.Id: {Route: old, Phase: "confirmed", Fingerprint: "original", ActualFingerprint: "original"}}
			publisher.owners = map[string][]string{"minio": {old.Id}}
			preview := selectedPreview(t, service, "minio")
			if change == "file" {
				publication := publisher.publications[old.Id]
				publication.ActualFingerprint = "external edit"
				publisher.publications[old.Id] = publication
			} else {
				facts.routes[old.Id] = old
			}
			_, err := service.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, confirmInput(preview))
			if err == nil || apperror.Classify(err).Code != routeSyncPreviewExpiredCode || len(publisher.attempts) != 0 {
				t.Fatalf("changed orphan state was published: err=%v attempts=%v", err, publisher.attempts)
			}
		})
	}
}

func TestOrphanWithdrawalFailureStopsCurrentRouteAndAllowsRetry(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("minio", "other")
	old := facts.routes["minio"]
	old.Id = "previous-minio"
	publisher.publications = map[string]routeport.Publication{old.Id: {Route: old, Phase: "confirmed"}}
	publisher.owners = map[string][]string{"minio": {old.Id}}
	publisher.failures = map[string]error{old.Id: os.ErrPermission}
	result := confirmPreview(t, service, selectedPreview(t, service, "minio"))
	if result.Code != "route_sync_incomplete" || result.Result.RouteId != "minio" || result.Result.Code != routeSyncPermissionDeniedCode || !reflect.DeepEqual(publisher.attempts, []string{old.Id}) {
		t.Fatalf("cleanup failure did not stop publication of its Route: result=%+v attempts=%v", result, publisher.attempts)
	}
	otherResult := confirmPreview(t, service, selectedPreview(t, service, "other"))
	if otherResult.Code != "route_sync_completed" || !reflect.DeepEqual(publisher.attempts, []string{old.Id, "other"}) {
		t.Fatalf("other route was blocked by unrelated failure: result=%+v attempts=%v", otherResult, publisher.attempts)
	}
	publisher.failures, publisher.attempts = nil, nil
	result = confirmPreview(t, service, selectedPreview(t, service, "minio"))
	if result.Code != "route_sync_completed" || !reflect.DeepEqual(publisher.attempts, []string{old.Id, "minio"}) {
		t.Fatalf("retry=%+v attempts=%v", result, publisher.attempts)
	}
}

func TestRecreatedRouteRetriesAfterOrphanWasWithdrawnButPublishFailed(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("minio")
	old := facts.routes["minio"]
	old.Id = "previous-minio"
	publisher.publications = map[string]routeport.Publication{old.Id: {Route: old, Phase: "confirmed"}}
	publisher.owners = map[string][]string{"minio": {old.Id}}
	publisher.failures = map[string]error{"minio": os.ErrPermission}
	result := confirmPreview(t, service, selectedPreview(t, service, "minio"))
	if result.Code != "route_sync_incomplete" || publisher.publications[old.Id].Route.Enabled || !reflect.DeepEqual(publisher.attempts, []string{old.Id, "minio"}) {
		t.Fatalf("result=%+v attempts=%v", result, publisher.attempts)
	}
	publisher.failures, publisher.attempts = nil, nil
	result = confirmPreview(t, service, selectedPreview(t, service, "minio"))
	if result.Code != "route_sync_completed" || !reflect.DeepEqual(publisher.attempts, []string{"minio"}) {
		t.Fatalf("retry repeated cleanup or failed to publish: result=%+v attempts=%v", result, publisher.attempts)
	}
}

func TestSelectedRouteDoesNotWithdrawLiveOwnerOrUnrelatedOrphans(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("minio", "renamed")
	live := facts.routes["renamed"]
	live.Name = "minio" // Its stored publication predates an unsynced business rename.
	unrelated := facts.routes["minio"]
	unrelated.Id, unrelated.Name = "deleted-other", "other"
	publisher.publications = map[string]routeport.Publication{
		live.Id: {Route: live, Phase: "confirmed"}, unrelated.Id: {Route: unrelated, Phase: "confirmed"},
	}
	publisher.owners = map[string][]string{"minio": {live.Id}, "other": {unrelated.Id}}
	confirmPreview(t, service, selectedPreview(t, service, "minio"))
	if !reflect.DeepEqual(publisher.attempts, []string{"minio"}) || !publisher.publications[live.Id].Route.Enabled || !publisher.publications[unrelated.Id].Route.Enabled {
		t.Fatalf("selected sync changed another Route's publication: attempts=%v publications=%+v", publisher.attempts, publisher.publications)
	}
}

type restoreOwnerPublisher struct {
	*recordingRoutePublisher
	facts *routeRuleFacts
	owner model.Route
}

func (p *restoreOwnerPublisher) ValidateGateway(ctx context.Context, projectId string, gateway model.GatewayConfig, routes []model.Route) (string, error) {
	p.facts.routes[p.owner.Id] = p.owner
	return p.recordingRoutePublisher.ValidateGateway(ctx, projectId, gateway, routes)
}

func TestOrphanOwnerIsRecheckedBeforePublication(t *testing.T) {
	service, publisher, client, facts := newRouteRuleService("minio")
	old := facts.routes["minio"]
	old.Id = "previous-minio"
	publisher.publications = map[string]routeport.Publication{old.Id: {Route: old, Phase: "confirmed"}}
	publisher.owners = map[string][]string{"minio": {old.Id}}
	preview := selectedPreview(t, service, "minio")
	hooked := &restoreOwnerPublisher{recordingRoutePublisher: publisher, facts: facts, owner: old}
	service = New(facts, nil, nil, facts, facts, hooked, nil, client, testRouteSyncTimeouts())
	result := confirmPreview(t, service, preview)
	if result.Code != "route_sync_incomplete" || result.Result.Code != routeSyncPreviewExpiredCode || len(publisher.attempts) != 0 {
		t.Fatalf("restored owner was withdrawn after state load: result=%+v attempts=%v", result, publisher.attempts)
	}
}

func TestPendingRenameOwnershipIsPartOfEachAffectedRouteSync(t *testing.T) {
	for _, id := range []string{"api", "new-api"} {
		t.Run(id, func(t *testing.T) {
			service, publisher, _, facts := newRouteRuleService("api", "new-api")
			previous := facts.routes["api"]
			previous.Id = "deleted-owner"
			candidate := previous
			candidate.Name = "new-api"
			publisher.publications = map[string]routeport.Publication{previous.Id: {
				Route: candidate, Phase: "pending", Previous: &routeport.Publication{Route: previous, Phase: "confirmed", ActualFingerprint: "original"},
			}}
			publisher.owners = map[string][]string{"api": {previous.Id}, "new-api": {previous.Id}}
			preview := selectedPreview(t, service, id)
			if preview.Item.RouteId != id {
				t.Fatalf("pending owner leaked into selected scope: %+v", preview)
			}
			result := confirmPreview(t, service, preview)
			wantAttempts := []string{previous.Id, id}
			if result.Code != "route_sync_completed" || !reflect.DeepEqual(publisher.attempts, wantAttempts) {
				t.Fatalf("pending owner was omitted or withdrawn more than once: result=%+v attempts=%v", result, publisher.attempts)
			}
		})
	}
}

func TestPendingRenamePreviousFileChangeExpiresPreview(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("api")
	previous := facts.routes["api"]
	previous.Id = "deleted-owner"
	candidate := previous
	candidate.Name = "new-api"
	publisher.publications = map[string]routeport.Publication{previous.Id: {
		Route: candidate, Phase: "pending", Previous: &routeport.Publication{Route: previous, Phase: "confirmed", ActualFingerprint: "original"},
	}}
	publisher.owners = map[string][]string{"api": {previous.Id}}
	preview := selectedPreview(t, service, "api")
	publication := publisher.publications[previous.Id]
	publication.Previous.ActualFingerprint = "external edit"
	publisher.publications[previous.Id] = publication
	_, err := service.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, confirmInput(preview))
	if err == nil || apperror.Classify(err).Code != routeSyncPreviewExpiredCode || len(publisher.attempts) != 0 {
		t.Fatalf("previous file change was not frozen into the preview: err=%v attempts=%v", err, publisher.attempts)
	}
}

func TestOrphanRouteNamePreviewConfirmAndRejections(t *testing.T) {
	ctx := context.Background()

	t.Run("requires exactly one of route_id or orphan_route_name", func(t *testing.T) {
		service, _, _, _ := newRouteRuleService("api")
		for _, input := range []routedto.RouteSyncPreviewInput{
			{},
			{RouteId: "api", OrphanRouteName: "orphan"},
		} {
			_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, input)
			if err == nil || !apperror.IsKind(err, apperror.KindValidation) {
				t.Fatalf("input=%+v err=%v, want validation error", input, err)
			}
		}
	})

	t.Run("rejects live route name collision", func(t *testing.T) {
		service, _, _, _ := newRouteRuleService("api")
		_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: "api"})
		if err == nil || !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("err=%v, want conflict error", err)
		}
	})

	t.Run("rejects unmanaged file without publication owner", func(t *testing.T) {
		service, _, _, _ := newRouteRuleService()
		_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: "foreign"})
		if err == nil || apperror.Classify(err).Code != "route_sync_orphan_unmanaged" {
			t.Fatalf("err=%v, want route_sync_orphan_unmanaged", err)
		}
	})

	t.Run("rejects publication owned by a live renamed route", func(t *testing.T) {
		service, publisher, _, facts := newRouteRuleService("renamed")
		live := facts.routes["renamed"]
		live.Name = "stale-api"
		publisher.publications = map[string]routeport.Publication{live.Id: {Route: live, Phase: "confirmed"}}
		publisher.owners = map[string][]string{"stale-api": {live.Id}}
		_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: "stale-api"})
		if err == nil || apperror.Classify(err).Code != "route_sync_orphan_owned_by_live_route" {
			t.Fatalf("err=%v, want route_sync_orphan_owned_by_live_route", err)
		}
	})

	t.Run("rejects multiple deleted owners claiming the same name", func(t *testing.T) {
		service, publisher, _, facts := newRouteRuleService("a", "b")
		first, second := facts.routes["a"], facts.routes["b"]
		first.Name, second.Name = "shared", "shared"
		delete(facts.routes, first.Id)
		delete(facts.routes, second.Id)
		publisher.publications = map[string]routeport.Publication{
			first.Id:  {Route: first, Phase: "confirmed"},
			second.Id: {Route: second, Phase: "confirmed"},
		}
		publisher.owners = map[string][]string{"shared": {first.Id, second.Id}}
		_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: "shared"})
		if err == nil || apperror.Classify(err).Code != "route_sync_publication_ownership_conflict" {
			t.Fatalf("err=%v, want route_sync_publication_ownership_conflict", err)
		}
	})

	t.Run("previews external change and confirms withdrawal without writing baseline", func(t *testing.T) {
		service, publisher, _, facts := newRouteRuleService("old-api")
		old := facts.routes["old-api"]
		old.Id = "deleted-old-api"
		delete(facts.routes, "old-api")
		publisher.publications = map[string]routeport.Publication{
			old.Id: {Route: old, Phase: "confirmed", Fingerprint: "fp-expected", ActualFingerprint: "fp-external"},
		}
		publisher.owners = map[string][]string{old.Name: {old.Id}}

		preview, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: old.Name})
		if err != nil {
			t.Fatal(err)
		}
		if preview.Item.RouteId != old.Id || preview.Item.RouteName != old.Name || preview.Item.Action != "withdraw" || !preview.Item.ExternalFileChanged {
			t.Fatalf("orphan preview item = %+v", preview.Item)
		}

		input := confirmInput(preview)
		input.ForceOverwrite = true
		result, err := service.ConfirmRouteSync(ctx, routeTestUserId, routeTestProjectId, input)
		if err != nil || result.Code != "route_sync_completed" || result.Result.RouteId != old.Id {
			t.Fatalf("orphan confirm result=%+v err=%v", result, err)
		}
		if !reflect.DeepEqual(publisher.forceOverwrite, []bool{true}) || !reflect.DeepEqual(publisher.attempts, []string{old.Id}) {
			t.Fatalf("forceOverwrite=%v attempts=%v", publisher.forceOverwrite, publisher.attempts)
		}
		if publisher.publications[old.Id].Route.Enabled {
			t.Fatalf("deleted publication was not withdrawn: %+v", publisher.publications[old.Id])
		}
		if facts.baselineUpdates != 0 {
			t.Fatalf("expected no baseline update for deleted route, got %d", facts.baselineUpdates)
		}
	})
}
