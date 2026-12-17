package deploymentsvc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	logdto "github.com/leoninew/pomelo-orbit/internal/application/logstream/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type containerStreamStore struct {
	*runtimeQueryStore
	mu              sync.Mutex
	deployment      model.Deployment
	member          bool
	membershipCalls int
}

func (s *containerStreamStore) Deployment(context.Context, string, string) (model.Deployment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deployment, nil
}
func (s *containerStreamStore) IsProjectMember(context.Context, string, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.membershipCalls++
	return s.member, nil
}

type containerStreamRuntime struct {
	mu                sync.Mutex
	id                string
	containerIdsCalls int
	requests          []deploymentport.ContainerLogRequest
	closed            int
}

type containerStreamTargetResolver struct {
	target environmentport.Target
}

func (r *containerStreamTargetResolver) ResolveProjectTarget(context.Context, string) (environmentport.Target, error) {
	return r.target, nil
}

func (r *containerStreamRuntime) ContainerIds(context.Context, environmentport.Target, string, string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.containerIdsCalls++
	if r.id == "" {
		return nil, nil
	}
	return []string{r.id}, nil
}
func (r *containerStreamRuntime) Follow(ctx context.Context, _ environmentport.Target, request deploymentport.ContainerLogRequest, output io.Writer) error {
	r.mu.Lock()
	id := r.id
	r.requests = append(r.requests, request)
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.closed++; r.mu.Unlock() }()
	if _, err := fmt.Fprintf(output, "web | 2026-09-30T00:00:00.123456789Z %s\n", id); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func newContainerStreamService() (Service, *containerStreamStore, *containerStreamRuntime) {
	_, queryStore := newRuntimeQueryService()
	queryStore.service.ProjectId = "project-1"
	appId, serviceId := "app-1", "service-1"
	options := "{}"
	queryStore.service.RuntimeDirectory, queryStore.service.RuntimeTargetRevision = "/custom/demo", 1
	store := &containerStreamStore{runtimeQueryStore: queryStore, member: true, deployment: model.Deployment{WorkingDirectory: &queryStore.service.RuntimeDirectory, Id: "deployment-1", ApplicationId: &appId, ServiceId: &serviceId, Status: status.WorkStatusRunning, StartedAt: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}}
	target := testSSHTarget("project-1")
	store.deployment.OptionsJSON = &options
	applyDeploymentTargetSnapshot(&store.deployment, target, nil)
	runtime := &containerStreamRuntime{}
	svc := NewCommandService(store, queryStore, queryStore, store, nil, nil, staticTargetResolver{target: target}, nil, nil, runtime, nil, nil, nil, nil, lifecycleCommandsFake{})
	return svc, store, runtime
}

func TestDeploymentContainerLogsWaitThenFollowRebuildAfterDeploymentCompletes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, store, runtime := newContainerStreamService()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		stream, err := svc.OpenDeploymentContainerLogStream(ctx, "user-1", "project-1", "deployment-1", "")
		if err != nil {
			t.Fatal(err)
		}
		var chunks []string
		var gap bool
		err = stream.Run(ctx, func(event logdto.Event) error {
			switch event.Type {
			case "waiting":
				store.mu.Lock()
				store.deployment.Status = status.WorkStatusRanToCompletion
				store.mu.Unlock()
				runtime.mu.Lock()
				runtime.id = "container-1"
				runtime.mu.Unlock()
			case "gap":
				gap = true
			case "chunk":
				chunks = append(chunks, string(event.Data))
				if len(chunks) == 1 {
					runtime.mu.Lock()
					runtime.id = "container-2"
					runtime.mu.Unlock()
				} else {
					cancel()
				}
			case "complete":
				t.Fatal("deployment completion must not complete container logs")
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("follow result = %v", err)
		}
		if len(chunks) != 2 || !strings.Contains(chunks[0], "container-1") || !strings.Contains(chunks[1], "container-2") || !gap {
			t.Fatalf("chunks=%v, gap=%v", chunks, gap)
		}
		runtime.mu.Lock()
		defer runtime.mu.Unlock()
		if runtime.closed != 2 {
			t.Fatalf("follow commands closed = %d", runtime.closed)
		}
		if len(runtime.requests) != 2 || runtime.requests[0].Since != "2026-09-30T00:00:00Z" || runtime.requests[1].Since != "2026-09-29T23:59:58.123456789Z" {
			t.Fatalf("requests = %v", runtime.requests)
		}
	})
}

func TestContainerLogSubscriptionStopsWhenMembershipIsRevoked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, store, runtime := newContainerStreamService()
		runtime.id = "container-1"
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stream, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
		if err != nil {
			t.Fatal(err)
		}
		err = stream.Run(ctx, func(event logdto.Event) error {
			if event.Type == "chunk" {
				store.mu.Lock()
				store.member = false
				store.mu.Unlock()
			}
			return nil
		})
		if err == nil || !strings.Contains(err.Error(), "Permission denied") {
			t.Fatalf("membership revocation = %v", err)
		}
		runtime.mu.Lock()
		defer runtime.mu.Unlock()
		if runtime.closed != 1 {
			t.Fatal("revoked subscription left follower running")
		}
	})
}

func TestLocalApplicationContainerLogs(t *testing.T) {
	svc, store, runtime := newContainerStreamService()
	target := testSSHTarget("project-1")
	target.Access.TargetType = model.EnvironmentTargetTypeLocal
	target.Access.SSH = nil
	target.Environment.WorkspaceRoot = t.TempDir()
	svc.targetResolver = staticTargetResolver{target: target}
	store.version = model.Version{Id: "version-1"}
	store.components = []model.VersionComponent{{VersionId: "version-1", Name: "web"}}
	runtime.id = "container-1"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	subscription, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "web", "")
	if err != nil {
		t.Fatal(err)
	}
	var chunk logdto.Event
	err = subscription.Run(ctx, func(event logdto.Event) error {
		if event.Type == "chunk" {
			chunk = event
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("follow result = %v", err)
	}
	if !strings.Contains(string(chunk.Data), "container-1") || chunk.Cursor == "" {
		t.Fatalf("chunk = %+v", chunk)
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.closed != 1 || len(runtime.requests) != 1 {
		t.Fatalf("closed=%d, requests=%v", runtime.closed, runtime.requests)
	}
	if runtime.requests[0] != (deploymentport.ContainerLogRequest{Project: "demo-default", Component: "web", Tail: 200}) {
		t.Fatalf("request = %+v", runtime.requests[0])
	}
}

func TestStoppedServiceContainerLogs(t *testing.T) {
	for _, targetType := range []string{model.EnvironmentTargetTypeLocal, model.EnvironmentTargetTypeSSH} {
		t.Run(targetType, func(t *testing.T) {
			svc, store, runtime := newContainerStreamService()
			store.service.Status = status.ServiceStatusStopped
			store.service.RuntimeDirectory, store.service.RuntimeTargetRevision = "", 0
			store.version = model.Version{Id: "version-1"}
			store.components = []model.VersionComponent{{VersionId: "version-1", Name: "web"}}
			target := testSSHTarget("project-1")
			if targetType == model.EnvironmentTargetTypeLocal {
				target.Access.TargetType = targetType
				target.Access.SSH = nil
			}
			svc.targetResolver = staticTargetResolver{target: target}
			runtime.id = "manually-started-container"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			subscription, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "web", "")
			if err != nil {
				t.Fatal(err)
			}
			var chunk logdto.Event
			err = subscription.Run(ctx, func(event logdto.Event) error {
				if event.Type == "chunk" {
					chunk = event
					cancel()
				}
				return nil
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("follow result = %v", err)
			}
			if !strings.Contains(string(chunk.Data), runtime.id) || chunk.Cursor == "" {
				t.Fatalf("stopped service log chunk = %+v", chunk)
			}
			if len(runtime.requests) != 1 || runtime.requests[0] != (deploymentport.ContainerLogRequest{Project: "demo-default", Component: "web", Tail: 200}) || runtime.closed != 1 {
				t.Fatalf("requests = %v, closed = %d", runtime.requests, runtime.closed)
			}
		})
	}
}

func TestContainerLogSubscriptionRejectsChangedTarget(t *testing.T) {
	for _, targetType := range []string{model.EnvironmentTargetTypeLocal, model.EnvironmentTargetTypeSSH} {
		t.Run(targetType, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc, _, runtime := newContainerStreamService()
				target := testSSHTarget("project-1")
				if targetType == model.EnvironmentTargetTypeLocal {
					target.Access.TargetType = targetType
					target.Access.SSH = nil
				}
				resolver := &containerStreamTargetResolver{target: target}
				svc.targetResolver = resolver
				runtime.id = "container-1"
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				subscription, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
				if err != nil {
					t.Fatal(err)
				}
				err = subscription.Run(ctx, func(event logdto.Event) error {
					if event.Type == "chunk" {
						if targetType == model.EnvironmentTargetTypeLocal {
							resolver.target.Environment.TargetRevision++
						} else {
							ssh := *target.Access.SSH
							ssh.CredentialRevision++
							resolver.target.Access.SSH = &ssh
						}
					}
					return nil
				})
				if err == nil || !strings.Contains(err.Error(), "Container log target changed") {
					t.Fatalf("target change result = %v", err)
				}
				runtime.mu.Lock()
				defer runtime.mu.Unlock()
				if runtime.closed != 1 {
					t.Fatalf("changed target left follower running: closed=%d", runtime.closed)
				}
			})
		})
	}
}

func TestDeploymentContainerLogStreamAvoidsFirstRoundDuplicateChecks(t *testing.T) {
	svc, store, runtime := newContainerStreamService()
	runtime.id = "container-1"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := svc.OpenDeploymentContainerLogStream(ctx, "user-1", "project-1", "deployment-1", "")
	if err != nil {
		t.Fatal(err)
	}
	err = stream.Run(ctx, func(event logdto.Event) error {
		if event.Type == "chunk" {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stream error = %v", err)
	}
	if runtime.containerIdsCalls != 1 {
		t.Fatalf("ContainerIds calls = %d, want 1 (reused from Open on first Run iteration)", runtime.containerIdsCalls)
	}
	// 1 in OpenDeploymentContainerLogStream + 0 redundant check on first Run iteration.
	if store.membershipCalls != 1 {
		t.Fatalf("IsProjectMember calls = %d, want 1 (no redundant first-round recheck)", store.membershipCalls)
	}
}

type stateAwareContainerRuntime struct {
	mu          sync.Mutex
	id          string
	running     bool
	followCalls int
	payload     string
	exitCleanly bool
}

func (r *stateAwareContainerRuntime) ContainerIds(ctx context.Context, target environmentport.Target, project, component string) ([]string, error) {
	ids, _, err := r.ContainerStates(ctx, target, project, component)
	return ids, err
}

func (r *stateAwareContainerRuntime) ContainerStates(context.Context, environmentport.Target, string, string) ([]string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.id == "" {
		return nil, false, nil
	}
	return []string{r.id}, r.running, nil
}

func (r *stateAwareContainerRuntime) Follow(ctx context.Context, _ environmentport.Target, _ deploymentport.ContainerLogRequest, output io.Writer) error {
	r.mu.Lock()
	r.followCalls++
	payload := r.payload
	exitCleanly := r.exitCleanly
	r.mu.Unlock()
	if payload != "" {
		if _, err := io.WriteString(output, payload); err != nil {
			return err
		}
	}
	if exitCleanly {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

type sessionCountingRuntime struct {
	deploymentport.WorkspaceReader
	mu          sync.Mutex
	openCalls   int
	closedCalls int
}

func (s *sessionCountingRuntime) OpenSession(ctx context.Context, _ environmentport.Target) (context.Context, func(), error) {
	s.mu.Lock()
	s.openCalls++
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		s.closedCalls++
		s.mu.Unlock()
	}, nil
}

func TestContainerLogStreamLongLinePrefixTimestampExitedSilenceAndSessionReuse(t *testing.T) {
	t.Run("oversized cursor rejected before decode", func(t *testing.T) {
		svc, _, _ := newContainerStreamService()
		oversized := strings.Repeat("a", maxContainerCursorLen+1)
		if _, err := svc.OpenApplicationLogStream(t.Context(), "user-1", "project-1", "app-1", "service-1", "", oversized); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("oversized cursor err = %v, want KindValidation", err)
		}
	})

	t.Run("streams lines over 1MiB without ErrTooLong and ignores body future timestamps", func(t *testing.T) {
		svc, _, _ := newContainerStreamService()
		longBody := strings.Repeat("x", 1200*1024)
		line := "web | 2026-09-30T00:00:01Z body mentions 2099-01-01T00:00:00Z " + longBody + "\n"
		rt := &stateAwareContainerRuntime{id: "c1", running: true, payload: line}
		svc.containerLogs = rt
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		sub, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
		if err != nil {
			t.Fatal(err)
		}
		var received strings.Builder
		var lastCursor string
		err = sub.Run(ctx, func(event logdto.Event) error {
			if event.Type == "chunk" {
				received.Write(event.Data)
				lastCursor = event.Cursor
				if received.Len() >= len(line) {
					cancel()
				}
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("long line stream err = %v", err)
		}
		if received.String() != line {
			t.Fatalf("received len = %d, want %d", received.Len(), len(line))
		}
		rawCursor, err := base64.RawURLEncoding.DecodeString(lastCursor)
		if err != nil {
			t.Fatal(err)
		}
		var decoded containerCursor
		if err := json.Unmarshal(rawCursor, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Time != "2026-09-30T00:00:01Z" {
			t.Fatalf("cursor timestamp polluted: got %q, want 2026-09-30T00:00:01Z", decoded.Time)
		}
	})

	t.Run("exited container waits silently without replay storm and reuses runtime session", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, _ := newContainerStreamService()
			rt := &stateAwareContainerRuntime{
				id:          "c-exited",
				running:     false,
				payload:     "web | 2026-09-30T00:00:00Z finished\n",
				exitCleanly: true,
			}
			sessions := &sessionCountingRuntime{}
			svc.containerLogs = rt
			svc.runtime = sessions
			ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
			defer cancel()
			sub, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
			if err != nil {
				t.Fatal(err)
			}
			chunks := 0
			err = sub.Run(ctx, func(event logdto.Event) error {
				if event.Type == "chunk" {
					chunks++
				}
				return nil
			})
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("exited stream err = %v, want DeadlineExceeded", err)
			}
			rt.mu.Lock()
			follows := rt.followCalls
			rt.mu.Unlock()
			if follows != 1 || chunks != 1 {
				t.Fatalf("exited container replayed logs: followCalls=%d chunks=%d, want 1", follows, chunks)
			}
			if sessions.openCalls != 1 || sessions.closedCalls != 1 {
				t.Fatalf("expected single reused session, got open=%d close=%d", sessions.openCalls, sessions.closedCalls)
			}
		})
	})

	t.Run("deduplicates waiting events when no containers exist", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, _ := newContainerStreamService()
			rt := &stateAwareContainerRuntime{}
			svc.containerLogs = rt
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			sub, err := svc.OpenApplicationLogStream(ctx, "user-1", "project-1", "app-1", "service-1", "", "")
			if err != nil {
				t.Fatal(err)
			}
			waitingCount := 0
			err = sub.Run(ctx, func(event logdto.Event) error {
				if event.Type == "waiting" {
					waitingCount++
				}
				return nil
			})
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("waiting stream err = %v", err)
			}
			if waitingCount != 1 {
				t.Fatalf("waiting events = %d, want 1 (deduplicated)", waitingCount)
			}
		})
	})
}
