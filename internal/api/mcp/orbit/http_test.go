package orbit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const testMCPInitializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0.0"}}}`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type authRecorder struct {
	mu     sync.Mutex
	tokens map[string]string
	errs   map[string]error
	calls  atomic.Int64
}

func newAuthRecorder(tokens map[string]string) *authRecorder {
	copied := make(map[string]string, len(tokens))
	for k, v := range tokens {
		copied[k] = v
	}
	return &authRecorder{tokens: copied, errs: map[string]error{}}
}

func (a *authRecorder) authenticate(_ context.Context, rawToken string) (string, error) {
	a.calls.Add(1)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err, ok := a.errs[rawToken]; ok {
		return "", err
	}
	if userID, ok := a.tokens[rawToken]; ok {
		return userID, nil
	}
	return "", apperror.New(apperror.KindUnauthorized, "invalid or revoked PAT")
}

func (a *authRecorder) revoke(rawToken string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tokens, rawToken)
}

type multiUserProjectService struct {
	ProjectService
	byUser map[string][]model.Project
	mu     sync.Mutex
	loads  []string
}

func (s *multiUserProjectService) ListByMember(_ context.Context, userID string) ([]model.Project, error) {
	return s.byUser[userID], nil
}

func (s *multiUserProjectService) LoadForUser(_ context.Context, projectID, userID string) (model.Project, error) {
	s.mu.Lock()
	s.loads = append(s.loads, userID+":"+projectID)
	s.mu.Unlock()
	for _, project := range s.byUser[userID] {
		if project.Id == projectID {
			return project, nil
		}
	}
	return model.Project{}, apperror.New(apperror.KindForbidden, "not a member")
}

type httpClientCapture struct {
	mu           sync.Mutex
	sessionID    string
	deleteStatus int
	httpRequests atomic.Int64
}

func newBearerMCPClient(t *testing.T, serverURL, token string, disableStandaloneSSE bool) (*mcp.ClientSession, *httpClientCapture) {
	t.Helper()
	capture := &httpClientCapture{}
	httpClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			cloned := req.Clone(req.Context())
			if token != "" {
				cloned.Header.Set("Authorization", "Bearer "+token)
			}
			capture.httpRequests.Add(1)
			resp, err := http.DefaultTransport.RoundTrip(cloned)
			if err != nil {
				return nil, err
			}
			capture.mu.Lock()
			if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" && capture.sessionID == "" {
				capture.sessionID = sid
			}
			if cloned.Method == http.MethodDelete {
				capture.deleteStatus = resp.StatusCode
			}
			capture.mu.Unlock()
			return resp, nil
		}),
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "orbit-http-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             serverURL,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: disableStandaloneSSE,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}
	return session, capture
}

func newTestHTTPDeps(projects ProjectService) Dependencies {
	return Dependencies{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Project:     projects,
		Environment: missingEnvironmentService{},
		Gateway:     missingGatewayService{},
	}
}

func newTestHTTPHandler(t *testing.T, deps Dependencies, auth PATAuthenticator, opts HTTPHandlerOptions) *httptest.Server {
	t.Helper()
	if opts.SessionTimeout == 0 {
		opts.SessionTimeout = time.Minute
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	handler, err := NewHTTPHandler(deps, auth, opts)
	if err != nil {
		t.Fatalf("NewHTTPHandler() error = %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func doMCPRequest(t *testing.T, method, url, token, sessionID, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, url, reader)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	switch method {
	case http.MethodPost:
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	case http.MethodGet:
		req.Header.Set("Accept", "text/event-stream")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("http.Do(%s %s) error = %v", method, url, err)
	}
	return resp
}

func TestNewHTTPHandlerValidation(t *testing.T) {
	auth := newAuthRecorder(nil).authenticate
	deps := newTestHTTPDeps(&multiUserProjectService{})

	for _, tc := range []struct {
		name string
		auth PATAuthenticator
		opts HTTPHandlerOptions
	}{
		{"nil authenticator", nil, HTTPHandlerOptions{SessionTimeout: time.Minute}},
		{"zero session timeout", auth, HTTPHandlerOptions{SessionTimeout: 0}},
		{"negative session timeout", auth, HTTPHandlerOptions{SessionTimeout: -time.Second}},
		{"invalid toolset", auth, HTTPHandlerOptions{SessionTimeout: time.Minute, SessionOptions: SessionOptions{Toolsets: []Toolset{"bad"}}}},
		{"invalid public url scheme", auth, HTTPHandlerOptions{SessionTimeout: time.Minute, AllowedPublicURL: "ftp://orbit.example.com"}},
		{"invalid public url missing host", auth, HTTPHandlerOptions{SessionTimeout: time.Minute, AllowedPublicURL: "https://"}},
		{"invalid allowed origin with path", auth, HTTPHandlerOptions{SessionTimeout: time.Minute, AllowedOrigins: []string{"https://orbit.example.com/path"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewHTTPHandler(deps, tc.auth, tc.opts); err == nil {
				t.Fatalf("NewHTTPHandler(%s) error = nil, want error", tc.name)
			}
		})
	}
}

func TestHTTPHandlerFullSessionLifecycle(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	projects := &multiUserProjectService{
		byUser: map[string][]model.Project{
			"user-alice": {{Id: "project-1", Name: "Alpha", Code: "alpha", IsActive: true}},
		},
	}
	server := newTestHTTPHandler(t, newTestHTTPDeps(projects), auth.authenticate, HTTPHandlerOptions{
		SessionOptions: SessionOptions{Toolsets: []Toolset{ToolsetCore}},
	})

	session, capture := newBearerMCPClient(t, server.URL, "pat-alice", false)

	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	toolNames := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	for _, expected := range []string{"orbit_list_projects", "orbit_select_project", "orbit_get_current_project"} {
		if !slices.Contains(toolNames, expected) {
			t.Fatalf("ListTools() missing %q, got %v", expected, toolNames)
		}
	}

	listed, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_list_projects"})
	if err != nil || listed.IsError {
		t.Fatalf("orbit_list_projects result=%+v err=%v", listed, err)
	}
	listedProjects := structuredOutput(t, listed)["projects"].([]any)
	if len(listedProjects) != 1 || listedProjects[0].(map[string]any)["id"] != "project-1" {
		t.Fatalf("orbit_list_projects output = %#v", listedProjects)
	}

	selected, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "orbit_select_project",
		Arguments: map[string]any{"project_id": "project-1"},
	})
	if err != nil || selected.IsError {
		t.Fatalf("orbit_select_project result=%+v err=%v", selected, err)
	}
	if structuredOutput(t, selected)["project"].(map[string]any)["id"] != "project-1" {
		t.Fatalf("orbit_select_project output = %#v", structuredOutput(t, selected))
	}

	current, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
	if err != nil || current.IsError {
		t.Fatalf("orbit_get_current_project result=%+v err=%v", current, err)
	}
	if structuredOutput(t, current)["project"].(map[string]any)["id"] != "project-1" {
		t.Fatalf("orbit_get_current_project output = %#v", structuredOutput(t, current))
	}

	if err := session.Close(); err != nil {
		t.Fatalf("session.Close() error = %v", err)
	}
	capture.mu.Lock()
	sessionID := capture.sessionID
	deleteStatus := capture.deleteStatus
	capture.mu.Unlock()
	if sessionID == "" {
		t.Fatal("expected non-empty Mcp-Session-Id")
	}
	if deleteStatus != http.StatusNoContent {
		t.Fatalf("DELETE status = %d, want %d", deleteStatus, http.StatusNoContent)
	}
	if gotAuth, gotHTTP := auth.calls.Load(), capture.httpRequests.Load(); gotAuth != gotHTTP {
		t.Fatalf("authenticator calls = %d, want equal to HTTP requests = %d (zero duplicate lookup)", gotAuth, gotHTTP)
	}

	afterClose := doMCPRequest(t, http.MethodPost, server.URL, "pat-alice", sessionID, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	defer func() { _ = afterClose.Body.Close() }()
	if afterClose.StatusCode != http.StatusNotFound {
		t.Fatalf("POST after DELETE status = %d, want %d", afterClose.StatusCode, http.StatusNotFound)
	}
}

func TestHTTPHandlerConcurrentSessionIsolation(t *testing.T) {
	auth := newAuthRecorder(map[string]string{
		"pat-alice": "user-alice",
		"pat-bob":   "user-bob",
	})
	projects := &multiUserProjectService{
		byUser: map[string][]model.Project{
			"user-alice": {
				{Id: "project-1", Name: "Alpha", Code: "alpha", IsActive: true},
				{Id: "project-2", Name: "Beta", Code: "beta", IsActive: true},
			},
			"user-bob": {
				{Id: "project-3", Name: "Gamma", Code: "gamma", IsActive: true},
			},
		},
	}
	server := newTestHTTPHandler(t, newTestHTTPDeps(projects), auth.authenticate, HTTPHandlerOptions{
		SessionOptions: SessionOptions{Toolsets: []Toolset{ToolsetCore}},
	})

	sessAlice1, _ := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = sessAlice1.Close() }()
	sessAlice2, _ := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = sessAlice2.Close() }()
	sessBob, _ := newBearerMCPClient(t, server.URL, "pat-bob", true)
	defer func() { _ = sessBob.Close() }()

	for _, pair := range []struct {
		sess      *mcp.ClientSession
		projectID string
	}{
		{sessAlice1, "project-1"},
		{sessAlice2, "project-2"},
		{sessBob, "project-3"},
	} {
		res, err := pair.sess.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "orbit_select_project",
			Arguments: map[string]any{"project_id": pair.projectID},
		})
		if err != nil || res.IsError {
			t.Fatalf("select %s result=%+v err=%v", pair.projectID, res, err)
		}
	}

	for _, pair := range []struct {
		sess      *mcp.ClientSession
		projectID string
	}{
		{sessAlice1, "project-1"},
		{sessAlice2, "project-2"},
		{sessBob, "project-3"},
	} {
		res, err := pair.sess.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
		if err != nil || res.IsError {
			t.Fatalf("get current %s result=%+v err=%v", pair.projectID, res, err)
		}
		if got := structuredOutput(t, res)["project"].(map[string]any)["id"]; got != pair.projectID {
			t.Fatalf("session current project = %v, want %s", got, pair.projectID)
		}
	}

	projects.mu.Lock()
	loads := slices.Clone(projects.loads)
	projects.mu.Unlock()
	for _, want := range []string{"user-alice:project-1", "user-alice:project-2", "user-bob:project-3"} {
		if !slices.Contains(loads, want) {
			t.Fatalf("LoadForUser calls %v missing %q", loads, want)
		}
	}
}

func TestHTTPHandlerAuthenticationResponses(t *testing.T) {
	const rawSecretToken = "orbit_pat_secret_never_echo"
	const dbDSN = "postgres://admin:supersecret@db.internal:5432/orbit"

	auth := newAuthRecorder(map[string]string{"pat-valid": "user-alice"})
	auth.errs["pat-expired"] = apperror.New(apperror.KindUnauthorized, "expired "+rawSecretToken)
	auth.errs["pat-db-down"] = apperror.Wrap(apperror.KindUnavailable, "database unavailable", errors.New(dbDSN))
	auth.errs["pat-boom"] = errors.New("unexpected internal secret detail")
	auth.tokens["pat-empty-user"] = "   "

	var logBuf bytes.Buffer
	server := newTestHTTPHandler(t, newTestHTTPDeps(&multiUserProjectService{}), auth.authenticate, HTTPHandlerOptions{
		Logger: slog.New(slog.NewTextHandler(&logBuf, nil)),
	})

	for _, tc := range []struct {
		name           string
		authHeader     string
		wantStatus     int
		wantWWWAuth    bool
		wantAuthCalled int64
		forbidInBody   []string
	}{
		{"missing authorization", "", http.StatusUnauthorized, true, 0, nil},
		{"non-bearer scheme", "Basic dXNlcjpwYXNz", http.StatusUnauthorized, true, 0, nil},
		{"empty bearer token", "Bearer   ", http.StatusUnauthorized, true, 0, nil},
		{"token with whitespace", "Bearer foo bar", http.StatusUnauthorized, true, 0, []string{"foo", "bar"}},
		{"invalid pat", "Bearer " + rawSecretToken, http.StatusUnauthorized, true, 1, []string{rawSecretToken}},
		{"expired pat", "Bearer pat-expired", http.StatusUnauthorized, true, 1, []string{rawSecretToken, "pat-expired"}},
		{"db unavailable", "Bearer pat-db-down", http.StatusServiceUnavailable, false, 1, []string{"postgres://", "supersecret", "db.internal"}},
		{"unexpected error", "Bearer pat-boom", http.StatusInternalServerError, false, 1, []string{"unexpected internal secret detail"}},
		{"empty user id", "Bearer pat-empty-user", http.StatusInternalServerError, false, 1, nil},
		{"case-insensitive bearer", "bearer pat-valid", http.StatusOK, false, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := auth.calls.Load()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader(testMCPInitializeBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			bodyBytes, _ := io.ReadAll(resp.Body)
			body := string(bodyBytes)

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%q)", resp.StatusCode, tc.wantStatus, body)
			}
			if gotWWW := resp.Header.Get("WWW-Authenticate"); tc.wantWWWAuth && gotWWW != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q, want Bearer", gotWWW)
			}
			if gotCalls := auth.calls.Load() - before; gotCalls != tc.wantAuthCalled {
				t.Fatalf("authenticator calls = %d, want %d", gotCalls, tc.wantAuthCalled)
			}
			for _, forbidden := range tc.forbidInBody {
				if strings.Contains(body, forbidden) {
					t.Fatalf("response body leaked %q: %q", forbidden, body)
				}
			}
			if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
				delResp := doMCPRequest(t, http.MethodDelete, server.URL, "pat-valid", sid, "")
				_ = delResp.Body.Close()
			}
		})
	}

	if strings.Contains(logBuf.String(), rawSecretToken) {
		t.Fatalf("server logs leaked raw token: %q", logBuf.String())
	}
}

func TestHTTPHandlerRevokedPATRejectedMidSession(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	projects := &multiUserProjectService{
		byUser: map[string][]model.Project{
			"user-alice": {{Id: "project-1", Name: "Alpha", Code: "alpha", IsActive: true}},
		},
	}
	server := newTestHTTPHandler(t, newTestHTTPDeps(projects), auth.authenticate, HTTPHandlerOptions{})
	session, capture := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_list_projects"})
	if err != nil || res.IsError {
		t.Fatalf("initial orbit_list_projects result=%+v err=%v", res, err)
	}
	capture.mu.Lock()
	sessionID := capture.sessionID
	capture.mu.Unlock()

	auth.revoke("pat-alice")

	resp := doMCPRequest(t, http.MethodPost, server.URL, "pat-alice", sessionID, `{"jsonrpc":"2.0","id":9,"method":"tools/list"}`)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("revoked PAT mid-session status=%d WWW-Authenticate=%q, want 401 Bearer", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
}

func TestHTTPHandlerCrossUserSessionHijackRejected(t *testing.T) {
	auth := newAuthRecorder(map[string]string{
		"pat-alice": "user-alice",
		"pat-bob":   "user-bob",
	})
	projects := &multiUserProjectService{
		byUser: map[string][]model.Project{
			"user-alice": {{Id: "project-1", Name: "Alpha", Code: "alpha", IsActive: true}},
			"user-bob":   {{Id: "project-2", Name: "Beta", Code: "beta", IsActive: true}},
		},
	}
	server := newTestHTTPHandler(t, newTestHTTPDeps(projects), auth.authenticate, HTTPHandlerOptions{})
	aliceSession, aliceCapture := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = aliceSession.Close() }()

	if res, err := aliceSession.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "orbit_select_project",
		Arguments: map[string]any{"project_id": "project-1"},
	}); err != nil || res.IsError {
		t.Fatalf("alice select project result=%+v err=%v", res, err)
	}

	aliceCapture.mu.Lock()
	aliceSessionID := aliceCapture.sessionID
	aliceCapture.mu.Unlock()

	for _, tc := range []struct {
		method string
		body   string
	}{
		{http.MethodPost, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
		{http.MethodGet, ""},
		{http.MethodDelete, ""},
	} {
		resp := doMCPRequest(t, tc.method, server.URL, "pat-bob", aliceSessionID, tc.body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("bob %s with alice session status = %d, want %d", tc.method, resp.StatusCode, http.StatusForbidden)
		}
	}

	current, err := aliceSession.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_current_project"})
	if err != nil || current.IsError {
		t.Fatalf("alice session after hijack attempts result=%+v err=%v", current, err)
	}
	if got := structuredOutput(t, current)["project"].(map[string]any)["id"]; got != "project-1" {
		t.Fatalf("alice current project = %v, want project-1", got)
	}
}

func TestHTTPHandlerSessionTimeoutExpiresIdleSession(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	projects := &multiUserProjectService{
		byUser: map[string][]model.Project{
			"user-alice": {{Id: "project-1", Name: "Alpha", Code: "alpha", IsActive: true}},
		},
	}
	server := newTestHTTPHandler(t, newTestHTTPDeps(projects), auth.authenticate, HTTPHandlerOptions{
		SessionTimeout: 50 * time.Millisecond,
	})
	session, capture := newBearerMCPClient(t, server.URL, "pat-alice", true)
	defer func() { _ = session.Close() }()

	if res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_list_projects"}); err != nil || res.IsError {
		t.Fatalf("initial orbit_list_projects result=%+v err=%v", res, err)
	}
	capture.mu.Lock()
	sessionID := capture.sessionID
	capture.mu.Unlock()

	time.Sleep(150 * time.Millisecond)

	resp := doMCPRequest(t, http.MethodPost, server.URL, "pat-alice", sessionID, `{"jsonrpc":"2.0","id":99,"method":"tools/list"}`)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST after SessionTimeout status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestHTTPHandlerHostAndOriginGuards(t *testing.T) {
	auth := newAuthRecorder(map[string]string{"pat-alice": "user-alice"})
	handler, err := NewHTTPHandler(newTestHTTPDeps(&multiUserProjectService{}), auth.authenticate, HTTPHandlerOptions{
		SessionTimeout:   time.Minute,
		AllowedPublicURL: "https://orbit.example.com",
		AllowedOrigins:   []string{"https://CONSOLE.EXAMPLE.COM/"},
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("NewHTTPHandler() error = %v", err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	serverHost := server.Listener.Addr().String()
	_, serverPort, err := net.SplitHostPort(serverHost)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name           string
		host           string
		origins        []string
		wantStatus     int
		wantAuthCalled int64
	}{
		{"loopback host without origin", serverHost, nil, http.StatusOK, 1},
		{"localhost host without origin", "localhost:" + serverPort, nil, http.StatusOK, 1},
		{"ipv6 loopback host without origin", "[::1]:" + serverPort, nil, http.StatusOK, 1},
		{"allowed public url host", "orbit.example.com", nil, http.StatusOK, 1},
		{"allowed public url host default port uppercase", "ORBIT.EXAMPLE.COM:443", nil, http.StatusOK, 1},
		{"allowed public url host wrong port", "orbit.example.com:9443", nil, http.StatusForbidden, 0},
		{"external host rejected before auth", "evil.example.com", nil, http.StatusForbidden, 0},
		{"malformed host rejected", "localhost:80:90", nil, http.StatusForbidden, 0},
		{"same origin allowed", serverHost, []string{"http://" + serverHost}, http.StatusOK, 1},
		{"allowed public url origin behind proxy", "orbit.example.com", []string{"https://orbit.example.com"}, http.StatusOK, 1},
		{"origin scheme mismatch rejected", serverHost, []string{"https://" + serverHost}, http.StatusForbidden, 0},
		{"whitelisted origin normalized", serverHost, []string{"https://console.example.com:443/"}, http.StatusOK, 1},
		{"cross origin rejected", serverHost, []string{"https://evil.example.com"}, http.StatusForbidden, 0},
		{"null origin rejected", serverHost, []string{"null"}, http.StatusForbidden, 0},
		{"multiple origin headers rejected", serverHost, []string{"http://" + serverHost, "https://evil.example.com"}, http.StatusForbidden, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := auth.calls.Load()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader(testMCPInitializeBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Host = tc.host
			req.Header.Set("Authorization", "Bearer pat-alice")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			for _, origin := range tc.origins {
				req.Header.Add("Origin", origin)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if gotCalls := auth.calls.Load() - before; gotCalls != tc.wantAuthCalled {
				t.Fatalf("auth calls = %d, want %d", gotCalls, tc.wantAuthCalled)
			}
			if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
				delReq, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, server.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				delReq.Host = tc.host
				delReq.Header.Set("Authorization", "Bearer pat-alice")
				delReq.Header.Set("Mcp-Session-Id", sid)
				for _, origin := range tc.origins {
					delReq.Header.Add("Origin", origin)
				}
				delResp, err := http.DefaultClient.Do(delReq)
				if err != nil {
					t.Fatal(err)
				}
				_ = delResp.Body.Close()
			}
		})
	}

	t.Run("non-loopback listener permits external host but still blocks disallowed origin", func(t *testing.T) {
		nonLoopback := &net.TCPAddr{IP: net.ParseIP("10.0.0.10"), Port: 9021}

		okReq := httptest.NewRequest(http.MethodPost, "http://internal.orbit.local/api/mcp", strings.NewReader(testMCPInitializeBody))
		okReq = okReq.WithContext(context.WithValue(okReq.Context(), http.LocalAddrContextKey, nonLoopback))
		okReq.Host = "internal.orbit.local"
		okRec := httptest.NewRecorder()
		handler.ServeHTTP(okRec, okReq)
		if okRec.Code != http.StatusUnauthorized {
			t.Fatalf("non-loopback external host status = %d, want %d", okRec.Code, http.StatusUnauthorized)
		}

		badReq := httptest.NewRequest(http.MethodPost, "http://internal.orbit.local/api/mcp", strings.NewReader(testMCPInitializeBody))
		badReq = badReq.WithContext(context.WithValue(badReq.Context(), http.LocalAddrContextKey, nonLoopback))
		badReq.Host = "internal.orbit.local"
		badReq.Header.Set("Origin", "https://evil.example.com")
		badRec := httptest.NewRecorder()
		handler.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusForbidden {
			t.Fatalf("non-loopback disallowed origin status = %d, want %d", badRec.Code, http.StatusForbidden)
		}
	})
}
