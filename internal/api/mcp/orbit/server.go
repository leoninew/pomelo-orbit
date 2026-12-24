package orbit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const implementationVersion = "0.2.0"

const orbitInstructions = `For stateful services, declare Service-owned Component environment values with exact ${KEY} placeholders in the Version and set their concrete values through orbit_update_service_env. Generate credentials securely once, keep them stable, and do not expose them. Bootstrap credentials apply only to empty data volumes: redeploying does not rotate an initialized database credential; obtain explicit authorization for in-place rotation or volume reset. A succeeded CI pipeline run does not implicitly authorize CD deployment: inspect produced artifacts and enter CD preview/deploy only when deployment is explicitly requested. Each Orbit node independently activates an Environment access path (local or SSH) via orbit_activate_environment_access; inspect orbit_get_project_environment when environment_ready is false.`

// NewServer creates the shared Orbit MCP Core. In-process callers supply a
// fixed actor; stdio validates its configured credential before every tool call.
func NewServer(deps Dependencies, options SessionOptions) (*mcp.Server, error) {
	return newServer(deps, options, defaultKeepaliveInterval)
}

func newServer(deps Dependencies, options SessionOptions, progressInterval time.Duration) (*mcp.Server, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	deps.ActorUserId = strings.TrimSpace(deps.ActorUserId)
	if deps.ActorUserId == "" && deps.ActorAuthenticator == nil {
		return nil, errors.New("mcp actor_user_id or actor authenticator is required")
	}
	deps.Transport = normalizeTransport(deps.Transport)
	if progressInterval <= 0 {
		progressInterval = defaultKeepaliveInterval
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "pomelo-orbit-mcp", Version: implementationVersion}, &mcp.ServerOptions{Instructions: orbitInstructions})
	core := &core{
		deps:             deps,
		logger:           logger,
		scope:            projectScope{id: strings.TrimSpace(deps.SelectedProjectId), fixed: deps.ScopeFixed},
		progressInterval: progressInterval,
	}
	if deps.ActorAuthenticator != nil {
		server.AddReceivingMiddleware(core.authorizeToolCalls)
	}
	core.registerTools(server, options)
	return server, nil
}

func normalizeTransport(transport string) string {
	transport = strings.TrimSpace(transport)
	if transport == "" {
		return TransportUnknown
	}
	return transport
}

type core struct {
	deps             Dependencies
	logger           *slog.Logger
	scope            projectScope
	progressInterval time.Duration
	authorizationMu  sync.Mutex
}

func (c *core) authorizeToolCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			if err := c.ensureActor(ctx); err != nil {
				code, message := classifyAuthenticationError(err)
				level := slog.LevelError
				if code == "unauthorized" {
					level = slog.LevelWarn
				}
				attrs := []any{
					"transport", c.deps.Transport,
					"user_id", c.actorUserId(),
					"project_id", c.selectedProjectId(),
					"code", code,
					"error", err,
				}
				if toolName := calledToolName(request); toolName != "" {
					attrs = append([]any{"tool", toolName}, attrs...)
				}
				c.logger.Log(ctx, level, "MCP tool authentication failed", attrs...)
				return authenticationToolErrorResult(code, message), nil
			}
		}
		return next(ctx, method, request)
	}
}

func (c *core) ensureActor(ctx context.Context) error {
	actorUserId, err := c.deps.ActorAuthenticator(ctx)
	if err != nil {
		return err
	}
	actorUserId = strings.TrimSpace(actorUserId)
	if actorUserId == "" {
		return errors.New("MCP actor authenticator returned an empty user Id")
	}

	c.authorizationMu.Lock()
	defer c.authorizationMu.Unlock()
	if sessionActorUserId := strings.TrimSpace(c.deps.ActorUserId); sessionActorUserId == "" {
		c.deps.ActorUserId = actorUserId
		return nil
	} else if sessionActorUserId != actorUserId {
		return errors.New("MCP credential actor does not match this session")
	}
	return nil
}

func (c *core) actorUserId() string {
	c.authorizationMu.Lock()
	defer c.authorizationMu.Unlock()
	return c.deps.ActorUserId
}

func classifyAuthenticationError(err error) (code string, message string) {
	switch {
	case apperror.IsKind(err, apperror.KindUnauthorized):
		return "unauthorized", "MCP authentication is required before tools can be used"
	case apperror.IsKind(err, apperror.KindUnavailable):
		return "service_unavailable", apperror.Classify(err).Message
	default:
		return "internal_error", "MCP authentication is unavailable"
	}
}

func authenticationToolErrorResult(code, message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("%s: %s", code, message)}}, IsError: true}
}

func calledToolName(request mcp.Request) string {
	if request == nil {
		return ""
	}
	if params, ok := request.GetParams().(*mcp.CallToolParamsRaw); ok && params != nil {
		return params.Name
	}
	return ""
}

func toolError(err error) error {
	classification := apperror.Classify(err)
	return fmt.Errorf("%s: %s", classification.Code, classification.Message)
}
