package routesvc

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type referencedRouteStore struct {
	repository.RouteStore
}

func (referencedRouteStore) DeleteRoute(context.Context, string, string) error {
	return repository.ErrReferenced
}

func TestRemoveRouteMapsErrReferencedToConflict(t *testing.T) {
	svc := Service{route: referencedRouteStore{}}
	if err := svc.removeRoute(context.Background(), "proj-1", "route-1"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("removeRoute() error = %v, want KindConflict", err)
	}
}
