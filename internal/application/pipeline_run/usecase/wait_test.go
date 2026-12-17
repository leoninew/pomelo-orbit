package pipelinerunsvc

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type waitRunStore struct {
	directTriggerPipelineRunStore
	statuses       []string
	stageListCalls int
}

func (store *waitRunStore) PipelineRun(context.Context, string, string) (model.PipelineRun, error) {
	current := store.statuses[0]
	if len(store.statuses) > 1 {
		store.statuses = store.statuses[1:]
	}
	return model.PipelineRun{Id: "run-1", Status: current, VariablesSnapshot: `[]`}, nil
}

func (store *waitRunStore) ListPipelineStageRuns(context.Context, string, string) ([]model.PipelineStageRun, error) {
	store.stageListCalls++
	return []model.PipelineStageRun{{Id: "stage-1"}}, nil
}

func waitTestService(statuses ...string) Service {
	return Service{
		projects:     directTriggerProjectStore{},
		pipelineRuns: &waitRunStore{statuses: statuses},
		pipelines:    &runTargetPipelineStore{snapshot: model.PipelineSnapshot{StagesSnapshot: `[]`}},
	}
}

func TestWaitPipelineRunReturnsTerminalDetail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := waitTestService(status.WorkStatusRunning, status.WorkStatusFaulted)
		start := time.Now()
		got, err := service.WaitPipelineRun(t.Context(), "user-1", "project-1", "run-1", nil)
		if err != nil || got.TimedOut || got.Run.Run.Status != status.WorkStatusFaulted || time.Since(start) != time.Second ||
			len(got.Run.PipelineStageRuns) != 1 || got.Run.PipelineStageRuns[0].Id != "stage-1" {
			t.Fatalf("wait = %+v, elapsed = %v, err = %v", got, time.Since(start), err)
		}
	})
}

func TestWaitPipelineRunAlreadyTerminalReturnsImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, limit := range []time.Duration{time.Second, 1800 * time.Second} {
			service := waitTestService(status.WorkStatusRanToCompletion)
			start := time.Now()
			got, err := service.WaitPipelineRun(t.Context(), "user-1", "project-1", "run-1", &limit)
			if err != nil || got.TimedOut || got.Run.Run.Status != status.WorkStatusRanToCompletion || time.Since(start) != 0 {
				t.Fatalf("limit %v: got %+v after %v, err = %v", limit, got, time.Since(start), err)
			}
		}
	})
}

func TestWaitPipelineRunTimeoutReturnsLatestDetail(t *testing.T) {
	configured := 2 * time.Second
	for _, test := range []struct {
		name    string
		timeout *time.Duration
		elapsed time.Duration
	}{
		{"configured", &configured, configured},
		{"default", nil, 300 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				service := waitTestService(status.WorkStatusWaitingToRun, status.WorkStatusRunning)
				start := time.Now()
				got, err := service.WaitPipelineRun(t.Context(), "user-1", "project-1", "run-1", test.timeout)
				if err != nil || !got.TimedOut || got.Run.Run.Status != status.WorkStatusRunning || time.Since(start) != test.elapsed {
					t.Fatalf("wait = %+v, elapsed = %v, err = %v", got, time.Since(start), err)
				}
			})
		})
	}
}

func TestWaitPipelineRunCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := waitTestService(status.WorkStatusRunning)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(500*time.Millisecond, cancel)
		start := time.Now()
		_, err := service.WaitPipelineRun(ctx, "user-1", "project-1", "run-1", nil)
		if !errors.Is(err, context.Canceled) || time.Since(start) != 500*time.Millisecond {
			t.Fatalf("elapsed = %v, err = %v", time.Since(start), err)
		}
	})
}

func TestWaitPipelineRunRejectsInvalidTimeout(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Millisecond, 1801 * time.Second} {
		_, err := (Service{}).WaitPipelineRun(t.Context(), "user-1", "project-1", "run-1", &timeout)
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("timeout %s: got %v", timeout, err)
		}
	}
}
