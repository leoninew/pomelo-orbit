package orbit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// PATAuthenticator validates a bearer personal access token for a single HTTP
// MCP request and returns the authenticated Orbit user ID.
type PATAuthenticator func(ctx context.Context, rawToken string) (string, error)

// HTTPHandlerOptions configures the Streamable HTTP MCP transport adapter.
type HTTPHandlerOptions struct {
	SessionTimeout    time.Duration
	KeepaliveInterval time.Duration
	AllowedPublicURL  string
	AllowedOrigins    []string
	Logger            *slog.Logger
	SessionOptions    SessionOptions
}

type httpAuthContextKey struct{}

type httpAuthContext struct {
	userID       string
	armKeepalive func()
}

const tokenInfoArmKeepaliveKey = "orbit_arm_sse_keepalive"

// NewHTTPHandler constructs a stateful Streamable HTTP MCP handler protected by
// Host/Origin checks, per-request PAT authentication, and SDK session ownership
// binding. It does not depend on internal/config.
func NewHTTPHandler(deps Dependencies, authenticator PATAuthenticator, options HTTPHandlerOptions) (http.Handler, error) {
	if authenticator == nil {
		return nil, errors.New("mcp PAT authenticator is required")
	}
	if options.SessionTimeout <= 0 {
		return nil, errors.New("mcp http session_timeout must be positive")
	}
	if options.KeepaliveInterval < 0 {
		return nil, errors.New("mcp http keepalive_interval must not be negative")
	}
	keepaliveInterval := options.KeepaliveInterval
	if keepaliveInterval == 0 {
		keepaliveInterval = defaultKeepaliveInterval
	}
	if err := options.SessionOptions.validate(); err != nil {
		return nil, err
	}
	guard, err := newHTTPOriginGuard(options.AllowedPublicURL, options.AllowedOrigins)
	if err != nil {
		return nil, err
	}

	logger := options.Logger
	if logger == nil {
		logger = deps.Logger
	}
	if logger == nil {
		logger = slog.Default()
	}

	getServer := func(req *http.Request) *mcp.Server {
		tokenInfo := sdkauth.TokenInfoFromContext(req.Context())
		if tokenInfo == nil || strings.TrimSpace(tokenInfo.UserID) == "" {
			logger.ErrorContext(req.Context(), "MCP HTTP session missing authenticated user context",
				"transport", TransportHTTP,
				"code", "unauthorized",
			)
			return nil
		}
		userID := strings.TrimSpace(tokenInfo.UserID)
		sessionDeps := deps
		sessionDeps.Logger = logger
		sessionDeps.Transport = TransportHTTP
		sessionDeps.ActorUserId = userID
		sessionDeps.ActorAuthenticator = nil
		sessionDeps.SelectedProjectId = ""
		sessionDeps.ScopeFixed = false

		server, err := newServer(sessionDeps, options.SessionOptions, keepaliveInterval)
		if err != nil {
			logger.ErrorContext(req.Context(), "MCP HTTP failed to build session server",
				"transport", TransportHTTP,
				"user_id", userID,
				"code", "internal_error",
				"error", err,
			)
			return nil
		}
		return server
	}

	streamableHandler := mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{
		Stateless:                    false,
		JSONResponse:                 false,
		SessionTimeout:               options.SessionTimeout,
		PropagateRequestCancellation: true,
		DisableLocalhostProtection:   true,
		Logger:                       logger,
	})

	// Bridge the already-authenticated user ID and this request's SSE keepalive
	// arm callback into SDK TokenInfo so StreamableHTTPHandler.lookupSession
	// enforces session ownership without re-authenticating and tool handlers can
	// arm keepalive strictly after servePOST finalizes SSE headers.
	sdkAuthMiddleware := sdkauth.RequireBearerToken(
		func(ctx context.Context, _ string, _ *http.Request) (*sdkauth.TokenInfo, error) {
			authCtx, ok := ctx.Value(httpAuthContextKey{}).(httpAuthContext)
			if !ok || authCtx.userID == "" {
				return nil, sdkauth.ErrInvalidToken
			}
			extra := map[string]any{}
			if authCtx.armKeepalive != nil {
				extra[tokenInfoArmKeepaliveKey] = authCtx.armKeepalive
			}
			return &sdkauth.TokenInfo{UserID: authCtx.userID, Extra: extra}, nil
		},
		&sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true},
	)
	protectedStreamable := sdkAuthMiddleware(streamableHandler)

	authenticatedHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rawToken, ok := extractBearerToken(req.Header.Get("Authorization"))
		if !ok {
			logger.WarnContext(req.Context(), "MCP HTTP authentication rejected",
				"transport", TransportHTTP,
				"code", "unauthorized",
			)
			writeHTTPUnauthorized(w)
			return
		}
		userID, err := authenticator(req.Context(), rawToken)
		if err != nil {
			switch {
			case apperror.IsKind(err, apperror.KindUnauthorized):
				logger.WarnContext(req.Context(), "MCP HTTP authentication rejected",
					"transport", TransportHTTP,
					"code", "unauthorized",
				)
				writeHTTPUnauthorized(w)
			case apperror.IsKind(err, apperror.KindUnavailable):
				logger.ErrorContext(req.Context(), "MCP HTTP authentication unavailable",
					"transport", TransportHTTP,
					"code", "service_unavailable",
					"error", err,
				)
				http.Error(w, "Service unavailable", http.StatusServiceUnavailable)
			default:
				logger.ErrorContext(req.Context(), "MCP HTTP authentication failed",
					"transport", TransportHTTP,
					"code", "internal_error",
					"error", err,
				)
				http.Error(w, "Internal server error", http.StatusInternalServerError)
			}
			return
		}
		userID = strings.TrimSpace(userID)
		if userID == "" {
			logger.ErrorContext(req.Context(), "MCP HTTP authenticator returned an empty user ID",
				"transport", TransportHTTP,
				"code", "internal_error",
			)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		kw := newSSEKeepaliveResponseWriter(w, req.Context(), keepaliveInterval)
		defer kw.close()
		req = req.WithContext(context.WithValue(req.Context(), httpAuthContextKey{}, httpAuthContext{
			userID:       userID,
			armKeepalive: kw.armKeepalive,
		}))
		protectedStreamable.ServeHTTP(kw, req)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !guard.allowHost(req) {
			http.Error(w, "Forbidden: invalid Host header", http.StatusForbidden)
			return
		}
		if !guard.allowOrigin(req) {
			http.Error(w, "Forbidden: invalid Origin header", http.StatusForbidden)
			return
		}
		authenticatedHandler.ServeHTTP(w, req)
	}), nil
}

func extractBearerToken(authHeader string) (string, bool) {
	fields := strings.Fields(authHeader)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "bearer") {
		return "", false
	}
	return fields[1], true
}

func writeHTTPUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

type httpOriginGuard struct {
	allowedPublicScheme   string
	allowedPublicHostPort string
	allowedPublicOrigin   string
	allowedOrigins        map[string]struct{}
}

func newHTTPOriginGuard(allowedPublicURL string, allowedOrigins []string) (httpOriginGuard, error) {
	guard := httpOriginGuard{
		allowedOrigins: make(map[string]struct{}, len(allowedOrigins)),
	}
	if trimmed := strings.TrimSpace(allowedPublicURL); trimmed != "" {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Opaque != "" || parsed.User != nil {
			return httpOriginGuard{}, fmt.Errorf("invalid allowed_public_url %q", allowedPublicURL)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return httpOriginGuard{}, fmt.Errorf("allowed_public_url must use http or https: %q", allowedPublicURL)
		}
		hostPort, ok := canonicalHostPort(parsed.Host, scheme)
		if !ok {
			return httpOriginGuard{}, fmt.Errorf("invalid host in allowed_public_url %q", allowedPublicURL)
		}
		guard.allowedPublicScheme = scheme
		guard.allowedPublicHostPort = hostPort
		guard.allowedPublicOrigin = scheme + "://" + hostPort
	}
	for _, raw := range allowedOrigins {
		trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
		if trimmed == "" {
			continue
		}
		origin, _, _, ok := parseCanonicalOrigin(trimmed)
		if !ok {
			return httpOriginGuard{}, fmt.Errorf("invalid allowed origin %q", raw)
		}
		guard.allowedOrigins[origin] = struct{}{}
	}
	return guard, nil
}

func (g httpOriginGuard) allowHost(req *http.Request) bool {
	localAddr, ok := req.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || localAddr == nil || !isLoopbackLocalAddr(localAddr.String()) {
		return true
	}
	if isLoopbackRequestHost(req.Host) {
		return true
	}
	if g.allowedPublicHostPort != "" {
		if reqHostPort, ok := canonicalHostPort(req.Host, g.allowedPublicScheme); ok && reqHostPort == g.allowedPublicHostPort {
			return true
		}
	}
	return false
}

func (g httpOriginGuard) allowOrigin(req *http.Request) bool {
	origins := req.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) > 1 {
		return false
	}
	raw := strings.TrimRight(strings.TrimSpace(origins[0]), "/")
	if raw == "" {
		return false
	}
	origin, scheme, hostPort, ok := parseCanonicalOrigin(raw)
	if !ok {
		return false
	}
	if _, allowed := g.allowedOrigins[origin]; allowed {
		return true
	}

	reqScheme := "http"
	if req.TLS != nil {
		reqScheme = "https"
	}
	if scheme == reqScheme {
		reqHostPort, ok := canonicalHostPort(req.Host, reqScheme)
		return ok && hostPort == reqHostPort
	}
	if req.TLS == nil && g.allowedPublicOrigin != "" && origin == g.allowedPublicOrigin {
		reqHostPort, ok := canonicalHostPort(req.Host, scheme)
		return ok && reqHostPort == g.allowedPublicHostPort
	}
	return false
}

func isLoopbackLocalAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = strings.Trim(addr, "[]")
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func isLoopbackRequestHost(hostPort string) bool {
	normalized, ok := canonicalHostPort(hostPort, "http")
	if !ok {
		return false
	}
	host, _, err := net.SplitHostPort(normalized)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func parseCanonicalOrigin(raw string) (origin string, scheme string, hostPort string, ok bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", "", false
	}
	scheme = strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", "", false
	}
	hostPort, ok = canonicalHostPort(parsed.Host, scheme)
	if !ok {
		return "", "", "", false
	}
	return scheme + "://" + hostPort, scheme, hostPort, true
}

func canonicalHostPort(hostPort string, scheme string) (string, bool) {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return "", false
	}
	defaultPort := "80"
	if scheme == "https" {
		defaultPort = "443"
	}

	var host, port string
	switch {
	case strings.HasPrefix(hostPort, "["):
		if strings.HasSuffix(hostPort, "]") {
			host = hostPort[1 : len(hostPort)-1]
			if _, err := netip.ParseAddr(host); err != nil {
				return "", false
			}
			port = defaultPort
		} else {
			var err error
			host, port, err = net.SplitHostPort(hostPort)
			if err != nil {
				return "", false
			}
			if _, err := netip.ParseAddr(host); err != nil {
				return "", false
			}
		}
	case strings.Contains(hostPort, ":"):
		var err error
		host, port, err = net.SplitHostPort(hostPort)
		if err != nil {
			return "", false
		}
	default:
		host = hostPort
		port = defaultPort
	}

	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || !isValidHostToken(host) {
		return "", false
	}
	if port == "" {
		port = defaultPort
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return "", false
	}
	return net.JoinHostPort(host, strconv.Itoa(portNum)), true
}

func isValidHostToken(host string) bool {
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("/?#@\\*", r) {
			return false
		}
	}
	return true
}

var sseKeepaliveFrame = []byte(": keepalive\n\n")

type sseKeepaliveResponseWriter struct {
	rw       http.ResponseWriter
	ctx      context.Context
	interval time.Duration

	mu          sync.Mutex
	wroteHeader bool
	disabled    bool
	closed      bool
	started     bool
	stopCh      chan struct{}
	wg          sync.WaitGroup
}

func newSSEKeepaliveResponseWriter(rw http.ResponseWriter, ctx context.Context, interval time.Duration) *sseKeepaliveResponseWriter {
	return &sseKeepaliveResponseWriter{
		rw:       rw,
		ctx:      ctx,
		interval: interval,
	}
}

func (w *sseKeepaliveResponseWriter) Header() http.Header {
	return w.rw.Header()
}

func (w *sseKeepaliveResponseWriter) Unwrap() http.ResponseWriter {
	return w.rw
}

func (w *sseKeepaliveResponseWriter) WriteHeader(statusCode int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.rw.WriteHeader(statusCode)
	if statusCode == http.StatusOK && isSSEContentType(w.rw.Header().Get("Content-Type")) {
		w.startKeepaliveLocked()
	} else {
		w.disableLocked()
	}
}

func (w *sseKeepaliveResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.wroteHeader {
		w.wroteHeader = true
		if isSSEContentType(w.rw.Header().Get("Content-Type")) {
			w.startKeepaliveLocked()
		} else {
			w.disableLocked()
		}
	}
	return w.rw.Write(p)
}

func (w *sseKeepaliveResponseWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = http.NewResponseController(w.rw).Flush()
}

// armKeepalive starts periodic SSE keepalive frames for an in-flight POST tool
// call. Callers invoke it only after go-sdk has finished setting response
// headers and dispatched the request over the session channel, guaranteeing
// happens-before visibility of Content-Type without concurrent Header mutation.
func (w *sseKeepaliveResponseWriter) armKeepalive() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.disabled || w.started || w.ctx.Err() != nil {
		return
	}
	if !isSSEContentType(w.rw.Header().Get("Content-Type")) {
		w.disableLocked()
		return
	}
	w.startKeepaliveLocked()
}

func (w *sseKeepaliveResponseWriter) startKeepaliveLocked() {
	if w.started || w.disabled || w.closed || w.interval <= 0 || w.ctx.Err() != nil {
		return
	}
	w.started = true
	stopCh := make(chan struct{})
	w.stopCh = stopCh
	w.wg.Add(1)
	go w.runKeepalive(stopCh)
}

func (w *sseKeepaliveResponseWriter) disableLocked() {
	w.disabled = true
	if w.stopCh != nil {
		close(w.stopCh)
		w.stopCh = nil
	}
}

func (w *sseKeepaliveResponseWriter) close() {
	w.mu.Lock()
	w.closed = true
	if w.stopCh != nil {
		close(w.stopCh)
		w.stopCh = nil
	}
	w.mu.Unlock()
	w.wg.Wait()
}

func (w *sseKeepaliveResponseWriter) runKeepalive(stopCh <-chan struct{}) {
	defer w.wg.Done()
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			if !w.writeKeepalive() {
				return
			}
		}
	}
}

func (w *sseKeepaliveResponseWriter) writeKeepalive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.disabled || w.ctx.Err() != nil {
		return false
	}
	if !w.wroteHeader {
		w.wroteHeader = true
		w.rw.WriteHeader(http.StatusOK)
	}
	if _, err := w.rw.Write(sseKeepaliveFrame); err != nil {
		w.disableLocked()
		return false
	}
	_ = http.NewResponseController(w.rw).Flush()
	return true
}

func isSSEContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/event-stream")
	}
	return strings.EqualFold(mediaType, "text/event-stream")
}
