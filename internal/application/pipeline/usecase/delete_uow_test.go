package pipelinesvc

import (
	"context"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type deleteTxKey struct{}

type deleteObservingTxRunner struct {
	calls int
}

func (r *deleteObservingTxRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	r.calls++
	return fn(context.WithValue(ctx, deleteTxKey{}, true))
}

type deletePipelineStore struct {
	usecasePipelineStoreStub
	lockInTx   bool
	deleteInTx bool
}

func (s *deletePipelineStore) LockApplicationPipeline(ctx context.Context, _, _ string) error {
	s.lockInTx = ctx.Value(deleteTxKey{}) == true
	return nil
}

func (s *deletePipelineStore) DeletePipeline(ctx context.Context, _, _ string) error {
	s.deleteInTx = ctx.Value(deleteTxKey{}) == true
	return nil
}

type deleteActivityReader struct {
	repository.PipelineRunActivityReader
	activeInTx bool
}

func (r *deleteActivityReader) PipelineHasActiveRun(ctx context.Context, _, _ string) (bool, error) {
	r.activeInTx = ctx.Value(deleteTxKey{}) == true
	return false, nil
}

func TestDeleteApplicationPipelineRunsLockCheckAndDeleteInSingleTransaction(t *testing.T) {
	projectId := "project-1"
	appPipeline := model.Pipeline{Id: "pipe-1", ProjectId: &projectId, Kind: model.PipelineKindApplication, Name: "App"}
	store := &deletePipelineStore{
		usecasePipelineStoreStub: usecasePipelineStoreStub{
			pipelines: map[string]model.Pipeline{appPipeline.Id: appPipeline},
		},
	}
	runs := &deleteActivityReader{}

	// Fail-closed when TransactionRunner is nil.
	withoutTx := Service{project: &countingProjectStore{}, pipeline: store, pipelineRuns: runs}
	if err := withoutTx.DeletePipeline(t.Context(), "user-1", projectId, appPipeline.Id); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("nil TransactionRunner err = %v, want KindInternal", err)
	}

	runner := &deleteObservingTxRunner{}
	withTx := withoutTx.WithTransactionRunner(runner)
	if err := withTx.DeletePipeline(t.Context(), "user-1", projectId, appPipeline.Id); err != nil {
		t.Fatalf("DeletePipeline err = %v", err)
	}
	if runner.calls != 1 || !store.lockInTx || !runs.activeInTx || !store.deleteInTx {
		t.Fatalf("expected lock/check/delete inside single transaction: calls=%d lock=%v active=%v delete=%v",
			runner.calls, store.lockInTx, runs.activeInTx, store.deleteInTx)
	}
}
