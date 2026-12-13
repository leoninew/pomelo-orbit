//go:build !unit

package routesvc

import (
	"context"
	"reflect"
	"testing"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestSingleRouteSyncPublishesAndWithdraws(t *testing.T) {
	s, publisher, _, database := newRouteIntegrationService(t)
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	route := createSyncTestRoute(t, s, "a")
	publishPreview := selectedPreview(t, s, route.Id)
	if publishPreview.Item.Action != "publish" {
		t.Fatalf("publish preview=%+v", publishPreview)
	}
	if res := confirmPreview(t, s, publishPreview); res.Code != "route_sync_completed" || res.Result.RouteId != route.Id {
		t.Fatalf("publish confirm=%+v", res)
	}
	if _, err := s.DisableRoute(ctx, routeTestUserId, routeTestProjectId, route.Id); err != nil {
		t.Fatal(err)
	}
	withdrawPreview := selectedPreview(t, s, route.Id)
	if withdrawPreview.Item.Action != "withdraw" {
		t.Fatalf("withdraw preview=%+v", withdrawPreview)
	}
	if res := confirmPreview(t, s, withdrawPreview); res.Code != "route_sync_completed" || res.Result.RouteId != route.Id {
		t.Fatalf("withdraw confirm=%+v", res)
	}
	if !reflect.DeepEqual(publisher.attempts, []string{route.Id, route.Id}) || len(publisher.published) != 2 || publisher.published[1].Enabled {
		t.Fatalf("attempts=%v published=%+v", publisher.attempts, publisher.published)
	}
}

func TestOrphanRouteNameWithdrawsDeletedPublishedRoute(t *testing.T) {
	s, publisher, _, database := newRouteIntegrationService(t)
	defer func() { _ = database.Close() }()
	route := createSyncTestRoute(t, s, "deleted")
	confirmPreview(t, s, selectedPreview(t, s, route.Id))
	publisher.owners = map[string][]string{route.Name: {route.Id}}
	if _, err := s.DisableRoute(context.Background(), routeTestUserId, routeTestProjectId, route.Id); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRoute(context.Background(), routeTestUserId, routeTestProjectId, route.Id); err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewRouteSync(context.Background(), routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{OrphanRouteName: route.Name})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Item.RouteId != route.Id || preview.Item.Action != "withdraw" {
		t.Fatalf("orphan preview=%+v", preview)
	}
	result := confirmPreview(t, s, preview)
	if result.Code != "route_sync_completed" || publisher.published[1].Enabled {
		t.Fatalf("orphan confirm=%+v published=%+v", result, publisher.published)
	}
}

func TestDisabledUnpublishedRouteSkipsPublicationAndEstablishesBaseline(t *testing.T) {
	s, publisher, _, database := newRouteIntegrationService(t)
	defer func() { _ = database.Close() }()
	route := createSyncTestRoute(t, s, "disabled")
	if _, err := s.DisableRoute(context.Background(), routeTestUserId, routeTestProjectId, route.Id); err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewRouteSync(context.Background(), routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: route.Id})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Item.Action != "skip" {
		t.Fatalf("preview=%+v", preview)
	}
	result, err := s.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, confirmInput(preview))
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != "route_sync_completed" || result.Result.FileCommit != "not_applicable" || len(publisher.attempts) != 0 || len(publisher.publications) != 0 {
		t.Fatalf("result=%+v publisher=%+v", result, publisher)
	}
	saved, err := s.RouteForUser(context.Background(), routeTestUserId, routeTestProjectId, route.Id)
	if err != nil || saved.Enabled || saved.SyncStatus != model.RouteSyncStatusSynced || saved.SyncedAt == nil {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
}

func createSyncTestRoute(t *testing.T, s Service, name string) model.Route {
	t.Helper()
	route, err := s.CreateRoute(context.Background(), routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{Name: name, Protocol: "http", Domain: name + ".example.test", PathPrefix: "/", TargetUrl: "http://" + name + ":8080", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return route.Route
}
