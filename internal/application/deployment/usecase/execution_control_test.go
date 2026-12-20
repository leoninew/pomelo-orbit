package deploymentsvc

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestSupersededCancellationReturnsBeforeUnresponsiveStore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release, exited := make(chan struct{}), make(chan struct{})
		defer close(release)
		service := ExecutionService{
			executionStore: blockedTakeoverCancellation{release: release, exited: exited},
			cancelTimeout:  30 * time.Millisecond,
		}
		service.cancelSupersededDeployments(context.Background(), "project-1", "service-1", "deployment-1")
		select {
		case <-exited:
			t.Fatal("cancellation waited for the unresponsive store")
		default:
		}
	})
}

func TestDeploymentExecutionTimeoutReleasesWaitAndPreservesTerminalResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &controlExecutionStore{current: "deployment-1"}
		service := NewExecutionService(store, slog.New(slog.DiscardHandler), nil, nil, nil, 5*time.Millisecond, 30*time.Millisecond, 200*time.Millisecond, controlTransaction{}, nil, nil, nil, nil)
		release := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(release) })
		err := service.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "stop", 1, func(ctx context.Context, _ model.Application, _ model.Deployment) error {
			setDeploymentStage(ctx, "compose_stop")
			<-release
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("timeout result=%v", err)
		}
		completions := store.results()
		if len(completions) != 1 || completions[0].id != store.current || completions[0].status != status.WorkStatusFaulted || !strings.Contains(completions[0].message, "30ms") || !strings.Contains(completions[0].message, "compose_stop") {
			t.Fatalf("timeout completion=%+v", completions)
		}
		releaseOnce.Do(func() { close(release) })
		synctest.Wait()
		after := store.results()
		if len(after) != 1 || after[0] != completions[0] {
			t.Fatalf("late result changed completion: %+v", after)
		}
	})
}

func TestPreBeginExecutionFailureFaultsWaitingDeploymentAndReturnsError(t *testing.T) {
	for _, tc := range []struct {
		name     string
		appErr   error
		beginErr error
		wantMsg  string
	}{
		{name: "load_execution failure", appErr: errors.New("app load failed"), wantMsg: "app load failed"},
		{name: "begin_execution error", beginErr: errors.New("begin write failed"), wantMsg: "begin write failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &controlExecutionStore{
				current:          "deployment-1",
				deploymentStatus: status.WorkStatusWaitingToRun,
				appErr:           tc.appErr,
				beginErr:         tc.beginErr,
			}
			service := NewExecutionService(store, slog.New(slog.DiscardHandler), nil, nil, nil, 5*time.Millisecond, time.Second, 200*time.Millisecond, controlTransaction{}, nil, nil, nil, nil)
			err := service.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "deploy", 1, func(context.Context, model.Application, model.Deployment) error {
				t.Fatal("body must not run when pre-begin fails")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("executeDeployment error = %v, want %q", err, tc.wantMsg)
			}
			completions := store.results()
			if len(completions) != 1 || completions[0].status != status.WorkStatusFaulted || !strings.Contains(completions[0].message, tc.wantMsg) {
				t.Fatalf("completions = %+v, want faulted with %q", completions, tc.wantMsg)
			}
			if store.serviceStatus != status.ServiceStatusFaulted {
				t.Fatalf("serviceStatus = %q, want faulted", store.serviceStatus)
			}
		})
	}
}

func TestCancellationWaitsBrieflyForBodyBeforeReconcilingService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := deploymentTestTarget(1)
		optionsJSON := "{}"
		dep := model.Deployment{Id: "deployment-1", Status: status.WorkStatusRunning, OptionsJSON: &optionsJSON}
		applyDeploymentTargetSnapshot(&dep, target, nil)
		bodyExited := false
		store := &controlExecutionStore{
			current:          "deployment-1",
			deploymentStatus: status.WorkStatusRunning,
			baseDeployment:   &dep,
		}
		var bodyExitedAtReconcile bool
		observer := &reconcileOrderObserver{onObserve: func() { bodyExitedAtReconcile = bodyExited }}
		service := NewExecutionService(store, slog.New(slog.DiscardHandler), staticTargetResolver{target: target}, nil, nil, 5*time.Millisecond, time.Second, 200*time.Millisecond, controlTransaction{}, nil, nil, observer, nil)

		err := service.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "deploy", 1, func(ctx context.Context, _ model.Application, _ model.Deployment) error {
			store.setStatus(status.WorkStatusCanceled)
			<-ctx.Done()
			time.Sleep(10 * time.Millisecond)
			bodyExited = true
			return ctx.Err()
		})
		if err != nil {
			t.Fatalf("canceled execution returned error: %v", err)
		}
		if !bodyExitedAtReconcile {
			t.Fatal("reconcileCanceledService ran before canceled body finished within grace window")
		}
	})
}

func TestInterruptedDeploymentSelfHealsWithoutReplayingBody(t *testing.T) {
	store := &controlExecutionStore{
		current:          "deployment-1",
		deploymentStatus: status.WorkStatusRunning,
		beginResult:      false,
		beginOverride:    true,
	}
	service := NewExecutionService(store, slog.New(slog.DiscardHandler), nil, nil, nil, 5*time.Millisecond, time.Second, 200*time.Millisecond, controlTransaction{}, nil, nil, nil, nil)

	err := service.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "deploy", 2, func(context.Context, model.Application, model.Deployment) error {
		t.Fatal("reclaimed running deployment must not replay external body")
		return nil
	})
	if err == nil || !errors.Is(err, errDeploymentInterrupted) {
		t.Fatalf("err = %v, want errDeploymentInterrupted", err)
	}
	completions := store.results()
	if len(completions) != 1 || completions[0].status != status.WorkStatusFaulted || completions[0].message != deploymentInterruptedMessage {
		t.Fatalf("completions = %+v, want faulted with interrupted message %q", completions, deploymentInterruptedMessage)
	}
	if store.serviceStatus != status.ServiceStatusFaulted {
		t.Fatalf("serviceStatus = %q, want faulted", store.serviceStatus)
	}

	// On first attempt (not a reclaim), already-running deployment is skipped cleanly.
	skipStore := &controlExecutionStore{
		current:          "deployment-1",
		deploymentStatus: status.WorkStatusRunning,
		beginResult:      false,
		beginOverride:    true,
	}
	skipService := NewExecutionService(skipStore, slog.New(slog.DiscardHandler), nil, nil, nil, 5*time.Millisecond, time.Second, 200*time.Millisecond, controlTransaction{}, nil, nil, nil, nil)
	if err := skipService.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "deploy", 1, func(context.Context, model.Application, model.Deployment) error {
		t.Fatal("already-running deployment must not replay body")
		return nil
	}); err != nil {
		t.Fatalf("attempt=1 skipped err = %v, want nil", err)
	}
	if len(skipStore.results()) != 0 {
		t.Fatalf("attempt=1 skip must not fault deployment: %+v", skipStore.results())
	}
}

type reconcileOrderObserver struct {
	deploymentport.ContainerObserver
	onObserve func()
}

func (o *reconcileOrderObserver) Containers(context.Context, deploymentport.RuntimeScope) (deploymentport.ContainerObservation, error) {
	if o.onObserve != nil {
		o.onObserve()
	}
	return deploymentport.ContainerObservation{}, nil
}

type controlCompletion struct{ id, status, message string }
type controlExecutionStore struct {
	deploymentport.ExecutionStore
	current          string
	deploymentStatus string
	baseDeployment   *model.Deployment
	appErr           error
	beginErr         error
	beginOverride    bool
	beginResult      bool
	serviceStatus    string
	mu               sync.Mutex
	completions      []controlCompletion
}

func (s *controlExecutionStore) setStatus(next string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deploymentStatus = next
}

func (s *controlExecutionStore) Application(context.Context, string, string) (model.Application, error) {
	if s.appErr != nil {
		return model.Application{}, s.appErr
	}
	return model.Application{Id: "app-1"}, nil
}
func (s *controlExecutionStore) Deployment(_ context.Context, _, id string) (model.Deployment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	serviceId := "service-1"
	st := s.deploymentStatus
	if st == "" {
		st = status.WorkStatusRunning
	}
	if s.baseDeployment != nil {
		dep := *s.baseDeployment
		dep.Id = id
		dep.ServiceId = &serviceId
		dep.Status = st
		return dep, nil
	}
	return model.Deployment{Id: id, ServiceId: &serviceId, Status: st}, nil
}
func (s *controlExecutionStore) Service(context.Context, string, string) (model.Service, error) {
	return model.Service{Id: "service-1", Code: "demo", RuntimeDirectory: "/custom/demo", CurrentDeploymentId: &s.current}, nil
}
func (s *controlExecutionStore) BeginDeployment(context.Context, string, string) (bool, error) {
	if s.beginErr != nil {
		return false, s.beginErr
	}
	if s.beginOverride {
		return s.beginResult, nil
	}
	s.setStatus(status.WorkStatusRunning)
	return true, nil
}
func (*controlExecutionStore) CancelSupersededDeployments(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}
func (*controlExecutionStore) CancelObsoleteDeployment(context.Context, string, string) (bool, error) {
	return true, nil
}
func (s *controlExecutionStore) UpdateServiceDeploymentResult(_ context.Context, _, _, _, state string, _ *string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deploymentStatus != status.WorkStatusRunning && (state != status.ServiceStatusFaulted || s.deploymentStatus != status.WorkStatusWaitingToRun) {
		return false, nil
	}
	s.serviceStatus = state
	return true, nil
}
func (s *controlExecutionStore) ReconcileServiceAfterCancellation(_ context.Context, _, _, _, state string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serviceStatus = state
	return true, nil
}
func (s *controlExecutionStore) CompleteDeployment(_ context.Context, _, id, state, message string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deploymentStatus != status.WorkStatusRunning && (state != status.WorkStatusFaulted || s.deploymentStatus != status.WorkStatusWaitingToRun) {
		return false, nil
	}
	s.deploymentStatus = state
	s.completions = append(s.completions, controlCompletion{id: id, status: state, message: message})
	return true, nil
}
func (s *controlExecutionStore) results() []controlCompletion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]controlCompletion(nil), s.completions...)
}

type controlTransaction struct{}

func (controlTransaction) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type blockedTakeoverCancellation struct {
	deploymentport.ExecutionStore
	release <-chan struct{}
	exited  chan<- struct{}
}

func (s blockedTakeoverCancellation) CancelSupersededDeployments(context.Context, string, string, string) ([]string, error) {
	defer close(s.exited)
	<-s.release
	return nil, nil
}
