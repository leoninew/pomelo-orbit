package projectsvc

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type referencedProjectStore struct {
	stubProjectStore
}

func (referencedProjectStore) HasApplicationsOrServices(context.Context, string) (bool, error) {
	return false, nil
}

func (referencedProjectStore) DeleteProject(context.Context, string) error {
	return repository.ErrReferenced
}

func TestDeleteProjectMapsErrReferencedToConflict(t *testing.T) {
	service := New(&referencedProjectStore{}, nil)
	err := service.Delete(context.Background(), model.Project{Id: "proj-1", IsActive: false})
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("Delete() error = %v, want KindConflict", err)
	}
}
