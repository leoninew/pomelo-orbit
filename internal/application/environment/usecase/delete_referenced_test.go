package environmentsvc

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type referencedDeleteEnvStore struct {
	*memoryEnvironmentStore
}

func (referencedDeleteEnvStore) DeleteEnvironmentAccess(context.Context, string, string) error {
	return repository.ErrReferenced
}

func (referencedDeleteEnvStore) EnvironmentAccessHasActiveWork(context.Context, string) (bool, error) {
	return false, nil
}

func (referencedDeleteEnvStore) DeleteEnvironmentNodeAccessByAccess(context.Context, string) error {
	return nil
}

func TestDeleteAccessForUserMapsErrReferencedToConflict(t *testing.T) {
	env, remote := readyTargetEnvironment()
	activeId := "acc-active"
	active := model.EnvironmentAccess{Id: activeId, EnvironmentId: env.Id, Name: "local", TargetType: model.EnvironmentTargetTypeLocal, Revision: 1}
	base := &memoryEnvironmentStore{
		environments: map[string]model.Environment{env.ProjectId: env},
		accesses:     []model.EnvironmentAccess{active, remote},
		nodeAccess: map[string]model.EnvironmentNodeAccess{
			env.Id + ":" + testNodeId: {EnvironmentId: env.Id, NodeId: testNodeId, AccessId: activeId},
		},
	}
	service := New(referencedDeleteEnvStore{memoryEnvironmentStore: base}, &terminalProjectReader{member: true}, &memoryEnvironmentCredentials{}, "", nil, nil).
		WithTransactionRunner(noopTransactionRunner{})
	_, err := service.DeleteAccessForUser(context.Background(), "actor", env.ProjectId, remote.Id)
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("DeleteAccessForUser() error = %v, want KindConflict", err)
	}
}

type noopTransactionRunner struct{}

func (noopTransactionRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
