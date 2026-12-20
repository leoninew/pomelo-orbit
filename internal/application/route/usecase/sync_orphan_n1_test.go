package routesvc

import (
	"context"
	"testing"

	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type orphanNoLookupRouteStore struct {
	repository.RouteStore
	routes     []model.Route
	routeCalls int
}

func (s *orphanNoLookupRouteStore) ListAllRoutes(context.Context, string) ([]model.Route, error) {
	return s.routes, nil
}

func (s *orphanNoLookupRouteStore) Route(context.Context, string, string) (model.Route, error) {
	s.routeCalls++
	return model.Route{}, repository.ErrNotFound
}

type orphanOwnersPublisher struct {
	routeport.RouteConfigPublisher
	owners map[string][]routeport.Publication
}

func (p orphanOwnersPublisher) FindPublicationOwners(context.Context, string, model.GatewayConfig, []string) (map[string][]routeport.Publication, error) {
	return p.owners, nil
}

func TestBuildOrphanSyncPlanSkipsPerOwnerRouteLookups(t *testing.T) {
	store := &orphanNoLookupRouteStore{
		routes: []model.Route{{Id: "live-route-1", Name: "other-live"}},
	}
	pub := orphanOwnersPublisher{
		owners: map[string][]routeport.Publication{
			"orphan-api": {
				{Route: model.Route{Id: "live-route-1", Name: "renamed-orphan"}},
				{Route: model.Route{Id: "deleted-route-1", Name: "orphan-api"}},
			},
		},
	}
	service := Service{route: store, routePublisher: pub}
	_, err := service.buildOrphanSyncPlan(context.Background(), "proj-1", "orphan-api", model.GatewayConfig{})
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("buildOrphanSyncPlan() error = %v, want KindConflict", err)
	}
	if store.routeCalls != 0 {
		t.Fatalf("Route() lookup calls = %d, want 0", store.routeCalls)
	}
}
