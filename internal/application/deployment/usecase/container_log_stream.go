package deploymentsvc

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	logdto "github.com/leoninew/pomelo-orbit/internal/application/logstream/dto"
	logstream "github.com/leoninew/pomelo-orbit/internal/application/logstream/usecase"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const maxContainerCursorLen = 2048

type containerCursor struct {
	Scope  string `json:"s"`
	Source string `json:"c"`
	Time   string `json:"t"`
}

type containerStateReader interface {
	ContainerStates(ctx context.Context, target environmentport.Target, project, component string) ([]string, bool, error)
}

type containerObservation struct {
	source     string
	anyRunning bool
}

type logStreamChunk struct {
	data        []byte
	atLineStart bool
}

func (s Service) OpenApplicationLogStream(ctx context.Context, userId, projectId, appId, serviceId, component, cursor string) (logstream.Subscription, error) {
	if _, err := s.loadApplicationForUser(ctx, userId, projectId, appId); err != nil {
		return logstream.Subscription{}, err
	}
	service, err := s.resolveServiceTarget(ctx, projectId, appId, deploymentdto.ServiceTargetInput{ServiceId: serviceId})
	if err != nil {
		return logstream.Subscription{}, err
	}
	if err := s.validateLogComponent(ctx, projectId, service, component); err != nil {
		return logstream.Subscription{}, err
	}
	return s.openContainerLogStream(ctx, userId, projectId, service, component, cursor, time.Time{}, nil)
}

func (s Service) OpenDeploymentContainerLogStream(ctx context.Context, userId, projectId, deploymentId, cursor string) (logstream.Subscription, error) {
	deployment, err := s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
	if err != nil {
		return logstream.Subscription{}, err
	}
	if deployment.OperationType == "stop" {
		return logstream.Subscription{}, apperror.New(apperror.KindValidation, "Container logs are unavailable for stop operations")
	}
	if deployment.ApplicationId == nil {
		return logstream.Subscription{}, apperror.New(apperror.KindNotFound, "Deployment application not found")
	}
	if deployment.ServiceId == nil {
		return logstream.Subscription{}, apperror.New(apperror.KindNotFound, "Deployment service not found")
	}
	service, err := s.resolveServiceTarget(ctx, projectId, *deployment.ApplicationId, deploymentdto.ServiceTargetInput{ServiceId: *deployment.ServiceId})
	if err != nil {
		return logstream.Subscription{}, err
	}
	since := deployment.StartedAt
	return s.openContainerLogStream(ctx, userId, projectId, service, "", cursor, since, &deployment)
}

func (s Service) validateLogComponent(ctx context.Context, projectId string, service model.Service, component string) error {
	if component == "" {
		return nil
	}
	if s.application == nil {
		return apperror.New(apperror.KindInternal, "deployment application store is not configured")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, service.VersionId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load version components", err)
	}
	for _, item := range components {
		if item.Name == component {
			return nil
		}
	}
	return apperror.New(apperror.KindNotFound, "Log component not found")
}

func sameLogTarget(a, b environmentport.Target) bool {
	if a.Environment.Id != b.Environment.Id || a.Environment.TargetRevision != b.Environment.TargetRevision || a.Environment.WorkspaceRoot != b.Environment.WorkspaceRoot {
		return false
	}
	if a.Access.Id != b.Access.Id || a.Access.TargetType != b.Access.TargetType || a.Access.Revision != b.Access.Revision {
		return false
	}
	if a.IsLocal() {
		return true
	}
	return a.IsSSH() && b.IsSSH() && a.Access.SSH.CredentialId == b.Access.SSH.CredentialId && a.Access.SSH.CredentialRevision == b.Access.SSH.CredentialRevision
}

func (s Service) logContainerObservation(ctx context.Context, target environmentport.Target, service model.Service, component, scope string) (containerObservation, error) {
	if s.containerLogs == nil {
		return containerObservation{}, apperror.New(apperror.KindInternal, "container log reader is not configured")
	}
	queryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var (
		ids        []string
		anyRunning bool
		err        error
	)
	if reader, ok := s.containerLogs.(containerStateReader); ok {
		ids, anyRunning, err = reader.ContainerStates(queryCtx, target, service.Code, component)
	} else {
		ids, err = s.containerLogs.ContainerIds(queryCtx, target, service.Code, component)
		anyRunning = len(ids) > 0
	}
	if err != nil {
		return containerObservation{}, err
	}
	if len(ids) == 0 {
		return containerObservation{}, nil
	}
	sort.Strings(ids)
	return containerObservation{
		source:     logstream.SourceId(scope + ":" + strings.Join(ids, ",")),
		anyRunning: anyRunning,
	}, nil
}

func (s Service) openContainerLogStream(ctx context.Context, userId, projectId string, service model.Service, component, cursor string, since time.Time, deployment *model.Deployment) (logstream.Subscription, error) {
	if s.containerLogs == nil {
		return logstream.Subscription{}, apperror.New(apperror.KindInternal, "container log reader is not configured")
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return logstream.Subscription{}, err
	}
	if deployment != nil {
		options, err := parseDeployOptions(deployment.OptionsJSON)
		if err != nil {
			return logstream.Subscription{}, apperror.Wrap(apperror.KindValidation, "Invalid deployment options", err)
		}
		if err := verifyDeploymentTargetSnapshot(*deployment, options, target); err != nil {
			return logstream.Subscription{}, apperror.New(apperror.KindConflict, "Deployment log target changed")
		}
	}
	deploymentId := ""
	if deployment != nil {
		deploymentId = deployment.Id
	}
	var credentialRevision int64
	if target.IsSSH() {
		credentialRevision = target.Access.SSH.CredentialRevision
	}
	scope := logstream.SourceId(fmt.Sprintf("container:%s:%s:%s:%s:%s:%s:%d:%d:%d:%s", projectId, service.ApplicationId, service.Id, component, target.Environment.Id, target.Access.Id, target.Environment.TargetRevision, target.Access.Revision, credentialRevision, deploymentId))
	resume := containerCursor{Scope: scope}
	if cursor != "" {
		if len(cursor) > maxContainerCursorLen {
			return logstream.Subscription{}, apperror.New(apperror.KindValidation, "Invalid container log cursor")
		}
		data, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || len(data) > 1024 || json.Unmarshal(data, &resume) != nil {
			return logstream.Subscription{}, apperror.New(apperror.KindValidation, "Invalid container log cursor")
		}
		if resume.Scope != scope {
			return logstream.Subscription{}, apperror.New(apperror.KindConflict, "Container log target changed")
		}
		if _, err := time.Parse(time.RFC3339Nano, resume.Time); err != nil {
			return logstream.Subscription{}, apperror.New(apperror.KindValidation, "Invalid container log timestamp")
		}
	}
	initialObserved, err := s.logContainerObservation(ctx, target, service, component, scope)
	if err != nil {
		return logstream.Subscription{}, err
	}
	initialSource := initialObserved.source
	if initialSource == "" {
		initialSource = scope
	}
	recheckAccess := func(ctx context.Context) (model.Service, error) {
		if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
			return model.Service{}, err
		}
		if deployment != nil {
			if _, err := s.loadDeployment(ctx, projectId, deployment.Id); err != nil {
				return model.Service{}, err
			}
		}
		currentService, err := s.resolveServiceTarget(ctx, projectId, service.ApplicationId, deploymentdto.ServiceTargetInput{ServiceId: service.Id})
		if err != nil {
			return model.Service{}, err
		}
		if currentService.Code != service.Code {
			return model.Service{}, apperror.New(apperror.KindConflict, "Container log service changed")
		}
		if err := s.validateLogComponent(ctx, projectId, currentService, component); err != nil {
			return model.Service{}, err
		}
		return currentService, nil
	}
	return logstream.Subscription{SourceId: initialSource, Close: func() error { return nil }, Run: func(ctx context.Context, emit logdto.Emit) error {
		sessionCtx, closeSession, err := s.openRuntimeSession(ctx, target)
		if err != nil {
			return err
		}
		defer closeSession()

		currentSource := resume.Source
		waiting := false
		firstIteration := true
		var pendingObservation *containerObservation
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			var observation containerObservation
			if firstIteration {
				firstIteration = false
				observation = initialObserved
			} else if pendingObservation != nil {
				observation = *pendingObservation
				pendingObservation = nil
			} else {
				currentService, err := recheckAccess(ctx)
				if err != nil {
					return err
				}
				currentTarget, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
				if err != nil {
					return err
				}
				if !sameLogTarget(target, currentTarget) {
					return apperror.New(apperror.KindConflict, "Container log target changed")
				}
				service = currentService
				observation, err = s.logContainerObservation(sessionCtx, target, service, component, scope)
				if err != nil {
					return err
				}
			}
			if observation.source == "" {
				if !waiting {
					if err := emit(logdto.Event{Type: "waiting", SourceId: initialSource}); err != nil {
						return err
					}
					waiting = true
				}
				if err := logstream.Wait(ctx, logstream.RecheckInterval); err != nil {
					return err
				}
				continue
			}
			waiting = false
			source := observation.source
			if currentSource != "" && source != currentSource {
				if err := emit(logdto.Event{Type: "source_changed", SourceId: source}); err != nil {
					return err
				}
				if err := emit(logdto.Event{Type: "gap", SourceId: source, Message: "Container source changed; removed logs cannot be recovered"}); err != nil {
					return err
				}
			} else if currentSource == "" && source != initialSource {
				if err := emit(logdto.Event{Type: "source_changed", SourceId: source}); err != nil {
					return err
				}
			}
			currentSource = source
			resume.Source = source
			request := deploymentport.ContainerLogRequest{Project: service.Code, Component: component}
			if resume.Time != "" {
				lastTime, _ := time.Parse(time.RFC3339Nano, resume.Time)
				request.Since = lastTime.Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)
			} else if !since.IsZero() {
				request.Since = since.UTC().Format(time.RFC3339Nano)
			} else {
				request.Tail = 200
			}
			if err := emit(logdto.Event{Type: "ready", SourceId: source}); err != nil {
				return err
			}
			check := func(ctx context.Context) error {
				_, err := recheckAccess(ctx)
				return err
			}
			changed, err := s.followContainerLogs(sessionCtx, target, service, component, scope, source, request, &resume, emit, check)
			if err != nil {
				return err
			}
			if changed {
				continue
			}
			afterObs, err := s.logContainerObservation(sessionCtx, target, service, component, scope)
			if err != nil {
				return err
			}
			if afterObs.source != source {
				pendingObservation = &afterObs
				continue
			}
			if !afterObs.anyRunning {
				// All containers have exited; wait silently for container state/source changes instead of replaying logs.
				for {
					if err := logstream.Wait(ctx, logstream.RecheckInterval); err != nil {
						return err
					}
					currentService, err := recheckAccess(ctx)
					if err != nil {
						return err
					}
					currentTarget, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
					if err != nil {
						return err
					}
					if !sameLogTarget(target, currentTarget) {
						return apperror.New(apperror.KindConflict, "Container log target changed")
					}
					service = currentService
					nextObs, err := s.logContainerObservation(sessionCtx, target, service, component, scope)
					if err != nil {
						return err
					}
					if nextObs.source != source || nextObs.anyRunning {
						pendingObservation = &nextObs
						break
					}
				}
				continue
			}
			if err := logstream.Wait(ctx, logstream.RecheckInterval); err != nil {
				return err
			}
		}
	}}, nil
}

func (s Service) followContainerLogs(ctx context.Context, target environmentport.Target, service model.Service, component, scope, source string, request deploymentport.ContainerLogRequest, resume *containerCursor, emit logdto.Emit, check func(context.Context) error) (bool, error) {
	commandCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	done := make(chan error, 1)
	go func() {
		err := s.containerLogs.Follow(commandCtx, target, request, writer)
		_ = writer.CloseWithError(err)
		done <- err
	}()
	chunks := make(chan logStreamChunk, 1)
	scanDone := make(chan error, 1)
	go func() {
		defer close(chunks)
		bufReader := bufio.NewReaderSize(reader, logstream.ChunkSize)
		atLineStart := true
		for {
			slice, err := bufReader.ReadSlice('\n')
			if len(slice) > 0 {
				chunk := logStreamChunk{
					data:        append([]byte(nil), slice...),
					atLineStart: atLineStart,
				}
				atLineStart = !errors.Is(err, bufio.ErrBufferFull)
				select {
				case chunks <- chunk:
				case <-commandCtx.Done():
					scanDone <- commandCtx.Err()
					return
				}
			}
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					scanDone <- nil
				} else {
					scanDone <- err
				}
				return
			}
		}
	}()
	scanWaited := false
	defer func() {
		cancel()
		_ = reader.Close()
		<-done
		if !scanWaited {
			<-scanDone
		}
	}()
	ticker := time.NewTicker(logstream.RecheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case chunk, ok := <-chunks:
			if !ok {
				err := <-scanDone
				scanWaited = true
				if err != nil {
					if ctx.Err() != nil {
						return false, ctx.Err()
					}
					if !errors.Is(err, context.Canceled) {
						return false, apperror.Wrap(apperror.KindUnavailable, "Container log read failed", err)
					}
				}
				return false, nil
			}
			if chunk.atLineStart {
				if timestamp, parsed := extractComposeLineTimestamp(chunk.data); parsed {
					last, _ := time.Parse(time.RFC3339Nano, resume.Time)
					if timestamp.After(last) {
						resume.Time = timestamp.UTC().Format(time.RFC3339Nano)
					}
				}
			}
			var cursor string
			if resume.Time != "" {
				data, _ := json.Marshal(resume)
				cursor = base64.RawURLEncoding.EncodeToString(data)
			}
			if err := emit(logdto.Event{Type: "chunk", SourceId: source, Cursor: cursor, Data: chunk.data}); err != nil {
				return false, err
			}
		case <-ticker.C:
			if err := check(ctx); err != nil {
				return false, err
			}
			current, err := resolveProjectTarget(ctx, s.targetResolver, service.ProjectId)
			if err != nil {
				return false, err
			}
			if !sameLogTarget(target, current) {
				return false, apperror.New(apperror.KindConflict, "Container log target changed")
			}
			observed, err := s.logContainerObservation(ctx, target, service, component, scope)
			if err != nil {
				return false, err
			}
			if observed.source != source {
				return true, nil
			}
		}
	}
}

func extractComposeLineTimestamp(line []byte) (time.Time, bool) {
	prefix := line
	if len(prefix) > 256 {
		prefix = prefix[:256]
	}
	text := string(prefix)
	if idx := strings.IndexByte(text, '|'); idx >= 0 {
		candidate := strings.TrimSpace(text[:idx])
		if candidate != "" && !strings.ContainsAny(candidate, " \t\r\n") {
			text = text[idx+1:]
		}
	}
	text = strings.TrimLeft(text, " \t")
	token, _, _ := strings.Cut(text, " ")
	token = strings.TrimRight(token, "\r\n")
	if token == "" {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339Nano, token)
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}
