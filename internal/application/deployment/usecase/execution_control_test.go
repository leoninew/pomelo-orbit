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
		err := service.executeDeployment(context.Background(), "project-1", "app-1", "deployment-1", "stop", func(ctx context.Context, _ model.Application, _ model.Deployment) error {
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

type controlCompletion struct{ id, status, message string }
type controlExecutionStore struct {
	deploymentport.ExecutionStore
	current     string
	mu          sync.Mutex
	completions []controlCompletion
}

func (*controlExecutionStore) Application(context.Context, string, string) (model.Application, error) {
	return model.Application{Id: "app-1"}, nil
}
func (*controlExecutionStore) Deployment(_ context.Context, _, id string) (model.Deployment, error) {
	serviceId := "service-1"
	return model.Deployment{Id: id, ServiceId: &serviceId, Status: status.WorkStatusRunning}, nil
}
func (s *controlExecutionStore) Service(context.Context, string, string) (model.Service, error) {
	return model.Service{Id: "service-1", CurrentDeploymentId: &s.current}, nil
}
func (*controlExecutionStore) BeginDeployment(context.Context, string, string) (bool, error) {
	return true, nil
}
func (*controlExecutionStore) CancelSupersededDeployments(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}
func (*controlExecutionStore) CancelObsoleteDeployment(context.Context, string, string) (bool, error) {
	return true, nil
}
func (*controlExecutionStore) UpdateServiceDeploymentResult(context.Context, string, string, string, string, *string) (bool, error) {
	return true, nil
}
func (s *controlExecutionStore) CompleteDeployment(_ context.Context, _, id, state, message string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
