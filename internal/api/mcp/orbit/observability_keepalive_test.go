package orbit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type auditSecretService struct {
	ServiceService
	outputSecret string
}

func (s auditSecretService) UpdateServiceEnv(_ context.Context, _, _, _ string, input servicedto.ServiceEnvUpdateInput) (servicedto.ServiceView, error) {
	if len(input.Env) == 0 {
		return servicedto.ServiceView{}, apperror.New(apperror.KindNotFound, "missing service")
	}
	return servicedto.ServiceView{
		Service: model.Service{Id: "svc-1", ApplicationId: "app-1", Code: s.outputSecret, Status: "running"},
	}, nil
}

type blockingWaitDeploymentService struct {
	DeploymentService
	started chan struct{}
	release <-chan struct{}
	once    sync.Once
}

func (s *blockingWaitDeploymentService) WaitDeployment(ctx context.Context, _, _, deploymentID string, _ *time.Duration) (deploymentdto.DeploymentWaitResult, error) {
	s.once.Do(func() {
		if s.started != nil {
			close(s.started)
		}
	})
	if s.release != nil {
		select {
		case <-s.release:
		case <-ctx.Done():
			return deploymentdto.DeploymentWaitResult{}, ctx.Err()
		}
	}
	return deploymentdto.DeploymentWaitResult{
		Deployment: model.Deployment{Id: deploymentID, Status: "succeeded"},
	}, nil
}

type blockingWaitPipelineRunService struct {
	PipelineRunService
	started chan struct{}
	release <-chan struct{}
	once    sync.Once
}

func (s *blockingWaitPipelineRunService) WaitPipelineRun(ctx context.Context, _, _, runID string, _ *time.Duration) (pipelinerundto.PipelineRunWaitResult, error) {
	s.once.Do(func() {
		if s.started != nil {
			close(s.started)
		}
	})
	if s.release != nil {
		select {
		case <-s.release:
		case <-ctx.Done():
			return pipelinerundto.PipelineRunWaitResult{}, ctx.Err()
		}
	}
	return pipelinerundto.PipelineRunWaitResult{
		Run: pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: runID, Status: "succeeded"}},
	}, nil
}

func decodeJSONLogLines(t *testing.T, content string) []map[string]any {
	t.Helper()
	raw := strings.TrimSpace(content)
	if raw == "" {
		t.Fatal("expected structured JSON log output")
	}
	lines := strings.Split(raw, "\n")
	entries := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func findAuditEntry(entries []map[string]any, msg, tool string) map[string]any {
	for _, entry := range entries {
		if entry["msg"] == msg && entry["tool"] == tool {
			return entry
		}
	}
	return nil
}

func TestAuditLogsAcrossTransportsAndRedaction(t *testing.T) {
	const (
		inputSecret  = "sentinel-input-secret-9988"
		outputSecret = "sentinel-output-secret-7766"
		patSecret    = "pat-sentinel-secret-5544"
	)

	assertAuditFields := func(t *testing.T, entry map[string]any, wantTransport, wantUser, wantProject, wantOutcome, wantCode, wantLevel string) {
		t.Helper()
		if entry == nil {
			t.Fatalf("missing audit log entry for transport=%q outcome=%q", wantTransport, wantOutcome)
		}
		if entry["level"] != wantLevel {
			t.Fatalf("level = %v, want %s", entry["level"], wantLevel)
		}
		if entry["transport"] != wantTransport {
			t.Fatalf("transport = %v, want %s", entry["transport"], wantTransport)
		}
		if entry["user_id"] != wantUser {
			t.Fatalf("user_id = %v, want %s", entry["user_id"], wantUser)
		}
		if entry["project_id"] != wantProject {
			t.Fatalf("project_id = %v, want %s", entry["project_id"], wantProject)
		}
		if entry["outcome"] != wantOutcome {
			t.Fatalf("outcome = %v, want %s", entry["outcome"], wantOutcome)
		}
		duration, ok := entry["duration_ms"].(float64)
		if !ok || duration < 0 {
			t.Fatalf("duration_ms = %#v, want non-negative number", entry["duration_ms"])
		}
		if wantCode != "" {
			if entry["code"] != wantCode {
				t.Fatalf("code = %v, want %s", entry["code"], wantCode)
			}
		} else if _, hasCode := entry["code"]; hasCode {
			t.Fatalf("did not expect code on success entry: %+v", entry)
		}
	}

	assertNoSecrets := func(t *testing.T, raw string) {
		t.Helper()
		for _, secret := range []string{inputSecret, outputSecret, patSecret, "Authorization"} {
			if strings.Contains(raw, secret) {
				t.Fatalf("audit log leaked %q: %s", secret, raw)
			}
		}
	}

	for _, tc := range []struct {
		name          string
		transport     string
		wantTransport string
	}{
		{"stdio", TransportStdio, TransportStdio},
		{"inmemory", TransportInMemory, TransportInMemory},
		{"empty defaults to unknown", "", TransportUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
			deps := withReadyScope(Dependencies{
				Logger:            logger,
				Transport:         tc.transport,
				ActorUserId:       "user-alice",
				SelectedProjectId: "",
				Service:           auditSecretService{outputSecret: outputSecret},
			})
			deps.SelectedProjectId = ""
			server, err := NewServer(deps, SessionOptions{})
			if err != nil {
				t.Fatal(err)
			}
			session := connectInMemory(t, server)

			// First call with no project selected yet.
			if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_list_projects"}); err != nil || res.IsError {
				t.Fatalf("orbit_list_projects result=%+v err=%v", res, err)
			}
			if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "orbit_select_project",
				Arguments: map[string]any{"project_id": "project-1"},
			}); err != nil || res.IsError {
				t.Fatalf("orbit_select_project result=%+v err=%v", res, err)
			}
			if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name: "orbit_update_service_env",
				Arguments: map[string]any{
					"service_id": "svc-1",
					"env":        []map[string]any{{"key": "DB_PASSWORD", "value": inputSecret}},
				},
			}); err != nil || res.IsError {
				t.Fatalf("orbit_update_service_env result=%+v err=%v", res, err)
			}
			failRes, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "orbit_update_service_env",
				Arguments: map[string]any{"service_id": "svc-1", "env": []map[string]any{}},
			})
			if err != nil || !failRes.IsError {
				t.Fatalf("expected error tool result, got result=%+v err=%v", failRes, err)
			}

			rawLogs := logBuf.String()
			assertNoSecrets(t, rawLogs)
			entries := decodeJSONLogLines(t, rawLogs)
			assertAuditFields(t, findAuditEntry(entries, "MCP tool call completed", "orbit_list_projects"), tc.wantTransport, "user-alice", "", "ok", "", "INFO")
			assertAuditFields(t, findAuditEntry(entries, "MCP tool call completed", "orbit_update_service_env"), tc.wantTransport, "user-alice", "project-1", "ok", "", "INFO")
			assertAuditFields(t, findAuditEntry(entries, "MCP tool call failed", "orbit_update_service_env"), tc.wantTransport, "user-alice", "project-1", "error", "not_found", "WARN")
		})
	}

	t.Run("http", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
		auth := newAuthRecorder(map[string]string{patSecret: "user-alice"})
		deps := withReadyScope(Dependencies{
			Logger:    logger,
			Transport: "ignored-caller-value",
			Project:   &readyProjectService{projects: []model.Project{{Id: "project-1", Name: "Demo", Code: "demo", IsActive: true}}},
			Service:   auditSecretService{outputSecret: outputSecret},
		})
		deps.SelectedProjectId = ""
		server := newTestHTTPHandler(t, deps, auth.authenticate, HTTPHandlerOptions{
			Logger: logger,
		})

		// Trigger an unauthorized HTTP log as well.
		unauthResp := doMCPRequest(t, http.MethodPost, server.URL, "bad-token-"+patSecret, "", testMCPInitializeBody)
		_ = unauthResp.Body.Close()
		if unauthResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauth status = %d, want 401", unauthResp.StatusCode)
		}

		session, _ := newBearerMCPClient(t, server.URL, patSecret, true)
		defer func() { _ = session.Close() }()

		if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "orbit_select_project",
			Arguments: map[string]any{"project_id": "project-1"},
		}); err != nil || res.IsError {
			t.Fatalf("orbit_select_project result=%+v err=%v", res, err)
		}
		if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "orbit_update_service_env",
			Arguments: map[string]any{
				"service_id": "svc-1",
				"env":        []map[string]any{{"key": "DB_PASSWORD", "value": inputSecret}},
			},
		}); err != nil || res.IsError {
			t.Fatalf("orbit_update_service_env result=%+v err=%v", res, err)
		}
		failRes, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "orbit_update_service_env",
			Arguments: map[string]any{"service_id": "svc-1", "env": []map[string]any{}},
		})
		if err != nil || !failRes.IsError {
			t.Fatalf("expected error result, got result=%+v err=%v", failRes, err)
		}

		rawLogs := logBuf.String()
		assertNoSecrets(t, rawLogs)
		entries := decodeJSONLogLines(t, rawLogs)
		assertAuditFields(t, findAuditEntry(entries, "MCP tool call completed", "orbit_update_service_env"), TransportHTTP, "user-alice", "project-1", "ok", "", "INFO")
		assertAuditFields(t, findAuditEntry(entries, "MCP tool call failed", "orbit_update_service_env"), TransportHTTP, "user-alice", "project-1", "error", "not_found", "WARN")

		sawHTTPAuthReject := false
		for _, entry := range entries {
			if entry["msg"] == "MCP HTTP authentication rejected" && entry["transport"] == TransportHTTP && entry["code"] == "unauthorized" {
				sawHTTPAuthReject = true
			}
		}
		if !sawHTTPAuthReject {
			t.Fatalf("expected HTTP auth rejection log with transport=http and code=unauthorized, got: %s", rawLogs)
		}
	})
}

func TestWaitToolsSendProgressNotificationsAndExitCleanly(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tool  string
		args  map[string]any
		token string
	}{
		{"wait deployment", "orbit_wait_deployment", map[string]any{"deployment_id": "dep-1"}, "dep-prog-1"},
		{"wait pipeline run", "orbit_wait_pipeline_run", map[string]any{"run_id": "run-1"}, "run-prog-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := make(chan struct{})
			depSvc := &blockingWaitDeploymentService{release: release}
			runSvc := &blockingWaitPipelineRunService{release: release}
			deps := withReadyScope(Dependencies{
				Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
				Transport:   TransportInMemory,
				Deployment:  depSvc,
				PipelineRun: runSvc,
			})
			server, err := newServer(deps, SessionOptions{}, 15*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}

			progressCh := make(chan *mcp.ProgressNotificationParams, 4)
			client := mcp.NewClient(&mcp.Implementation{Name: "progress-client", Version: "1.0.0"}, &mcp.ClientOptions{
				ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
					if req != nil && req.Params != nil {
						progressCh <- req.Params
					}
				},
			})
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			serverSession, err := server.Connect(t.Context(), serverTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = serverSession.Close() })
			clientSession, err := client.Connect(t.Context(), clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = clientSession.Close() })

			doneCh := make(chan error, 1)
			go func() {
				params := &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args}
				params.SetProgressToken(tc.token)
				res, callErr := clientSession.CallTool(t.Context(), params)
				if callErr == nil && res.IsError {
					callErr = apperror.New(apperror.KindInternal, "unexpected tool error")
				}
				doneCh <- callErr
			}()

			select {
			case notif := <-progressCh:
				if notif.ProgressToken != tc.token || notif.Message != "waiting" || notif.Progress <= 0 {
					t.Fatalf("unexpected progress notification: %+v", notif)
				}
				close(release)
			case <-time.After(time.Second):
				close(release)
				t.Fatal("timed out waiting for progress notification")
			}

			select {
			case callErr := <-doneCh:
				if callErr != nil {
					t.Fatalf("CallTool(%s) error = %v", tc.tool, callErr)
				}
			case <-time.After(time.Second):
				t.Fatalf("timed out waiting for %s to complete", tc.tool)
			}

			// Calling without progressToken succeeds with no notification.
			res, err := clientSession.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil || res.IsError {
				t.Fatalf("CallTool(%s without token) result=%+v err=%v", tc.tool, res, err)
			}
		})
	}
}

func TestHTTPKeepaliveEmitsCommentsOnSlowSSEAndDecodesResult(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	t.Run("raw SSE stream receives keepalive before tool returns", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
		})
		deps := withReadyScope(Dependencies{
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			Deployment: &blockingWaitDeploymentService{started: started, release: release},
		})
		deps.SelectedProjectId = ""
		server := newTestHTTPHandler(t, deps, auth.authenticate, HTTPHandlerOptions{
			KeepaliveInterval: 20 * time.Millisecond,
		})

		session, capture := newBearerMCPClient(t, server.URL, "pat-alice", true)
		defer func() { _ = session.Close() }()
		if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "orbit_select_project",
			Arguments: map[string]any{"project_id": "project-1"},
		}); err != nil || res.IsError {
			t.Fatalf("orbit_select_project result=%+v err=%v", res, err)
		}
		capture.mu.Lock()
		sessionID := capture.sessionID
		capture.mu.Unlock()

		resp := doMCPRequest(t, http.MethodPost, server.URL, "pat-alice", sessionID, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"orbit_wait_deployment","arguments":{"deployment_id":"dep-live"}}}`)
		defer func() { _ = resp.Body.Close() }()

		<-started
		reader := bufio.NewReader(resp.Body)
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading live SSE keepalive error = %v", err)
		}
		if line != ": keepalive\n" {
			t.Fatalf("first live SSE line = %q, want %q", line, ": keepalive\\n")
		}
		close(release)

		rest, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("reading remaining SSE body error = %v", err)
		}
		if !strings.Contains(string(rest), `"dep-live"`) || !strings.Contains(string(rest), `"succeeded"`) {
			t.Fatalf("remaining SSE body missing final JSON-RPC result: %q", string(rest))
		}
	})

	t.Run("StreamableClientTransport decodes result and receives progress alongside keepalive", func(t *testing.T) {
		release := make(chan struct{})
		deps := withReadyScope(Dependencies{
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			Deployment: &blockingWaitDeploymentService{release: release},
		})
		deps.SelectedProjectId = ""
		server := newTestHTTPHandler(t, deps, auth.authenticate, HTTPHandlerOptions{
			KeepaliveInterval: 20 * time.Millisecond,
		})

		progressCh := make(chan *mcp.ProgressNotificationParams, 4)
		var sawKeepalive sync.Mutex
		keepaliveSeen := false
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				cloned := req.Clone(req.Context())
				cloned.Header.Set("Authorization", "Bearer pat-alice")
				resp, err := http.DefaultTransport.RoundTrip(cloned)
				if err != nil {
					return nil, err
				}
				if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
					origBody := resp.Body
					pr, pw := io.Pipe()
					go func() {
						defer func() { _ = origBody.Close() }()
						buf := make([]byte, 1024)
						for {
							n, readErr := origBody.Read(buf)
							if n > 0 {
								if bytes.Contains(buf[:n], sseKeepaliveFrame) {
									sawKeepalive.Lock()
									keepaliveSeen = true
									sawKeepalive.Unlock()
								}
								_, _ = pw.Write(buf[:n])
							}
							if readErr != nil {
								_ = pw.CloseWithError(readErr)
								return
							}
						}
					}()
					resp.Body = pr
				}
				return resp, nil
			}),
		}
		client := mcp.NewClient(&mcp.Implementation{Name: "keepalive-client", Version: "1.0.0"}, &mcp.ClientOptions{
			ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
				if req != nil && req.Params != nil {
					progressCh <- req.Params
				}
			},
		})
		session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint:             server.URL,
			HTTPClient:           httpClient,
			DisableStandaloneSSE: true,
			MaxRetries:           -1,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = session.Close() }()

		if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "orbit_select_project",
			Arguments: map[string]any{"project_id": "project-1"},
		}); err != nil || res.IsError {
			t.Fatalf("orbit_select_project result=%+v err=%v", res, err)
		}

		go func() {
			time.Sleep(75 * time.Millisecond)
			close(release)
		}()

		params := &mcp.CallToolParams{
			Name:      "orbit_wait_deployment",
			Arguments: map[string]any{"deployment_id": "dep-sdk"},
		}
		params.SetProgressToken("sdk-prog-1")
		res, err := session.CallTool(t.Context(), params)
		if err != nil || res.IsError {
			t.Fatalf("orbit_wait_deployment result=%+v err=%v", res, err)
		}
		if structuredOutput(t, res)["deployment_id"] != "dep-sdk" {
			t.Fatalf("unexpected result output: %#v", structuredOutput(t, res))
		}
		sawKeepalive.Lock()
		gotKeepalive := keepaliveSeen
		sawKeepalive.Unlock()
		if !gotKeepalive {
			t.Fatal("expected SSE keepalive comment frame during slow tools/call")
		}
		select {
		case notif := <-progressCh:
			if notif.ProgressToken != "sdk-prog-1" || notif.Message != "waiting" {
				t.Fatalf("unexpected progress notification: %+v", notif)
			}
		default:
			t.Fatal("expected progress notification alongside SSE keepalive")
		}
	})
}

func TestHTTPKeepaliveNeverPollutesErrorOrNonSSEResponses(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	server := newTestHTTPHandler(t, newTestHTTPDeps(&multiUserProjectService{}), auth.authenticate, HTTPHandlerOptions{
		KeepaliveInterval: 15 * time.Millisecond,
	})

	// 401 unauthorized
	unauthResp := doMCPRequest(t, http.MethodPost, server.URL, "invalid-token", "", testMCPInitializeBody)
	unauthBody, _ := io.ReadAll(unauthResp.Body)
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized || bytes.Contains(unauthBody, []byte(": keepalive")) {
		t.Fatalf("401 response polluted: status=%d body=%q", unauthResp.StatusCode, string(unauthBody))
	}

	// 403 invalid Host
	forbidReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader(testMCPInitializeBody))
	if err != nil {
		t.Fatal(err)
	}
	forbidReq.Host = "evil.example.com"
	forbidResp, err := http.DefaultClient.Do(forbidReq)
	if err != nil {
		t.Fatal(err)
	}
	forbidBody, _ := io.ReadAll(forbidResp.Body)
	_ = forbidResp.Body.Close()
	if forbidResp.StatusCode != http.StatusForbidden || bytes.Contains(forbidBody, []byte(": keepalive")) {
		t.Fatalf("403 response polluted: status=%d body=%q", forbidResp.StatusCode, string(forbidBody))
	}

	// 400 unsupported protocol version
	badReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader(testMCPInitializeBody))
	if err != nil {
		t.Fatal(err)
	}
	badReq.Header.Set("Authorization", "Bearer pat-alice")
	badReq.Header.Set("MCP-Protocol-Version", "1999-01-01")
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Accept", "application/json, text/event-stream")
	badResp, err := http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badBody, _ := io.ReadAll(badResp.Body)
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest || bytes.Contains(badBody, []byte(": keepalive")) {
		t.Fatalf("400 response polluted: status=%d body=%q", badResp.StatusCode, string(badBody))
	}

	// Slow JSON response wrapped directly in sseKeepaliveResponseWriter must stay clean JSON even if armKeepalive is called.
	rec := httptest.NewRecorder()
	kw := newSSEKeepaliveResponseWriter(rec, t.Context(), 10*time.Millisecond)
	kw.Header().Set("Content-Type", "application/json")
	kw.armKeepalive()
	kw.WriteHeader(http.StatusOK)
	time.Sleep(45 * time.Millisecond)
	_, _ = kw.Write([]byte(`{"ok":true}`))
	kw.close()
	if bytes.Contains(rec.Body.Bytes(), []byte(": keepalive")) || rec.Body.String() != `{"ok":true}` {
		t.Fatalf("JSON response polluted: %q", rec.Body.String())
	}
}

func TestHTTPKeepaliveStopsCleanlyOnClientCancel(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	closeRelease := func() { releaseOnce.Do(func() { close(release) }) }

	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	deps := withReadyScope(Dependencies{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deployment: &blockingWaitDeploymentService{started: started, release: release},
	})
	deps.SelectedProjectId = ""

	handler, err := NewHTTPHandler(deps, auth.authenticate, HTTPHandlerOptions{
		SessionTimeout:    time.Minute,
		KeepaliveInterval: 15 * time.Millisecond,
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	handlerReturned := make(chan struct{}, 1)
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if r.Method == http.MethodPost && r.Header.Get("Mcp-Session-Id") != "" {
				select {
				case handlerReturned <- struct{}{}:
				default:
				}
			}
		}()
		handler.ServeHTTP(w, r)
	})
	server := httptest.NewServer(wrapped)
	defer server.Close()

	session, capture := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = session.Close() }()
	// LIFO: release WaitDeployment before session.Close() / server.Close().
	defer closeRelease()
	if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "orbit_select_project",
		Arguments: map[string]any{"project_id": "project-1"},
	}); err != nil || res.IsError {
		t.Fatalf("orbit_select_project result=%+v err=%v", res, err)
	}
	capture.mu.Lock()
	sessionID := capture.sessionID
	capture.mu.Unlock()

	// Drain earlier notifications.
	for len(handlerReturned) > 0 {
		<-handlerReturned
	}

	reqCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, server.URL, strings.NewReader(`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"orbit_wait_deployment","arguments":{"deployment_id":"dep-cancel"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer pat-alice")
	req.Header.Set("Mcp-Session-Id", sessionID)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || line != ": keepalive\n" {
		_ = resp.Body.Close()
		t.Fatalf("expected keepalive before cancel, got line=%q err=%v", line, err)
	}
	cancel()
	_ = resp.Body.Close()

	select {
	case <-handlerReturned:
	case <-time.After(time.Second):
		t.Fatal("handler did not exit promptly after client cancel (keepalive goroutine may be stuck)")
	}
}

func TestNewHTTPHandlerNegativeKeepaliveIntervalRejected(t *testing.T) {
	auth := newAuthRecorder(nil).authenticate
	deps := newTestHTTPDeps(&multiUserProjectService{})
	if _, err := NewHTTPHandler(deps, auth, HTTPHandlerOptions{
		SessionTimeout:    time.Minute,
		KeepaliveInterval: -time.Second,
	}); err == nil {
		t.Fatal("expected error for negative KeepaliveInterval")
	}
}

type failOnHeaderAfterCloseWriter struct {
	header      http.Header
	closed      bool
	headerCalls int
	writeCalls  int
}

func (w *failOnHeaderAfterCloseWriter) Header() http.Header {
	w.headerCalls++
	if w.closed {
		panic("ResponseWriter.Header() accessed after HTTP handler returned")
	}
	return w.header
}

func (w *failOnHeaderAfterCloseWriter) Write(p []byte) (int, error) {
	w.writeCalls++
	if w.closed {
		panic("ResponseWriter.Write() accessed after HTTP handler returned")
	}
	return len(p), nil
}

func (w *failOnHeaderAfterCloseWriter) WriteHeader(int) {
	if w.closed {
		panic("ResponseWriter.WriteHeader() accessed after HTTP handler returned")
	}
}

func TestHTTPKeepaliveArmAfterCloseDoesNotTouchResponseWriter(t *testing.T) {
	rw := &failOnHeaderAfterCloseWriter{
		header: http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	kw := newSSEKeepaliveResponseWriter(rw, t.Context(), 10*time.Millisecond)
	kw.close()
	rw.closed = true

	// Simulates a detached MCP session goroutine calling armKeepalive after the
	// HTTP POST handler already exited and net/http reclaimed the ResponseWriter.
	kw.armKeepalive()
	time.Sleep(35 * time.Millisecond)

	if rw.headerCalls != 0 || rw.writeCalls != 0 {
		t.Fatalf("closed keepalive writer touched underlying ResponseWriter: headerCalls=%d writeCalls=%d", rw.headerCalls, rw.writeCalls)
	}
}
