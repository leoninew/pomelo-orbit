package servicesvc

import (
	"context"
	"testing"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type referencedServiceStore struct {
	repository.ServiceStore
}

func (referencedServiceStore) Service(context.Context, string, string) (model.Service, error) {
	return model.Service{Id: "svc-1", ProjectId: "proj-1", Status: status.ServiceStatusStopped}, nil
}

func (referencedServiceStore) DeleteService(context.Context, string, string) error {
	return repository.ErrReferenced
}

type memberProjectReader struct {
	repository.ProjectReader
}

func (memberProjectReader) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "proj-1"}, nil
}

func (memberProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func TestDeleteAndRemoveServiceMapErrReferencedToConflict(t *testing.T) {
	svc := Service{project: memberProjectReader{}, service: referencedServiceStore{}}
	if err := svc.DeleteService(context.Background(), "user-1", "proj-1", "svc-1"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("DeleteService() error = %v, want KindConflict", err)
	}
	if err := svc.RemoveService(context.Background(), "user-1", "proj-1", "svc-1"); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("RemoveService() error = %v, want KindConflict", err)
	}
}
