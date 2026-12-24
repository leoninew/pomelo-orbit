package orbit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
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
	SessionTimeout   time.Duration
	AllowedPublicURL string
	AllowedOrigins   []string
	Logger           *slog.Logger
	SessionOptions   SessionOptions
}

type authenticatedUserIDKey struct{}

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
			logger.ErrorContext(req.Context(), "MCP HTTP session missing authenticated user context")
			return nil
		}
		sessionDeps := deps
		sessionDeps.Logger = logger
		sessionDeps.ActorUserId = strings.TrimSpace(tokenInfo.UserID)
		sessionDeps.ActorAuthenticator = nil
		sessionDeps.SelectedProjectId = ""
		sessionDeps.ScopeFixed = false

		server, err := NewServer(sessionDeps, options.SessionOptions)
		if err != nil {
			logger.ErrorContext(req.Context(), "MCP HTTP failed to build session server", "error", err)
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

	// Bridge the already-authenticated user ID into SDK TokenInfo so
	// StreamableHTTPHandler.lookupSession enforces session ownership without
	// invoking the PAT authenticator a second time.
	sdkAuthMiddleware := sdkauth.RequireBearerToken(
		func(ctx context.Context, _ string, _ *http.Request) (*sdkauth.TokenInfo, error) {
			userID, ok := ctx.Value(authenticatedUserIDKey{}).(string)
			if !ok || userID == "" {
				return nil, sdkauth.ErrInvalidToken
			}
			return &sdkauth.TokenInfo{UserID: userID}, nil
		},
		&sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true},
	)

	authenticatedHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rawToken, ok := extractBearerToken(req.Header.Get("Authorization"))
		if !ok {
			writeHTTPUnauthorized(w)
			return
		}
		userID, err := authenticator(req.Context(), rawToken)
		if err != nil {
			switch {
			case apperror.IsKind(err, apperror.KindUnauthorized):
				logger.WarnContext(req.Context(), "MCP HTTP authentication rejected", "code", "unauthorized")
				writeHTTPUnauthorized(w)
			case apperror.IsKind(err, apperror.KindUnavailable):
				logger.ErrorContext(req.Context(), "MCP HTTP authentication unavailable", "code", "service_unavailable", "error", err)
				http.Error(w, "Service unavailable", http.StatusServiceUnavailable)
			default:
				logger.ErrorContext(req.Context(), "MCP HTTP authentication failed", "code", "internal_error", "error", err)
				http.Error(w, "Internal server error", http.StatusInternalServerError)
			}
			return
		}
		userID = strings.TrimSpace(userID)
		if userID == "" {
			logger.ErrorContext(req.Context(), "MCP HTTP authenticator returned an empty user ID", "code", "internal_error")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		req = req.WithContext(context.WithValue(req.Context(), authenticatedUserIDKey{}, userID))
		sdkAuthMiddleware(streamableHandler).ServeHTTP(w, req)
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
