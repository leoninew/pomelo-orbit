package gatewaysvc

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type referencedConfigStore struct {
	*spyConfigStore
}

func (referencedConfigStore) DeleteGatewayConfig(context.Context, string) error {
	return repository.ErrReferenced
}

func TestRemoveGatewayMapsErrReferencedToConflict(t *testing.T) {
	service, _, cfgStore, _, _, _, _ := newGatewayUsecaseFixture()
	service.config = referencedConfigStore{spyConfigStore: cfgStore}
	if err := service.RemoveGateway(context.Background(), "user-1", "project-1", "gateway-app-1"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("RemoveGateway() error = %v, want KindConflict", err)
	}
}
