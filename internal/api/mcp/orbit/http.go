package orbit

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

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
