package orbit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const implementationVersion = "0.2.0"

const orbitInstructions = `For stateful services, declare Service-owned Component environment values with exact ${KEY} placeholders in the Version and set their concrete values through orbit_update_service_env. Generate credentials securely once, keep them stable, and do not expose them. Bootstrap credentials apply only to empty data volumes: redeploying does not rotate an initialized database credential; obtain explicit authorization for in-place rotation or volume reset. A succeeded CI pipeline run does not implicitly authorize CD deployment: inspect produced artifacts and enter CD preview/deploy only when deployment is explicitly requested. Each Orbit node independently activates an Environment access path (local or SSH) via orbit_activate_environment_access; inspect orbit_get_project_environment when environment_ready is false.`

// NewServer creates the shared Orbit MCP Core. In-process callers supply a
// fixed actor; stdio validates its configured credential before every tool call.
func NewServer(deps Dependencies, options SessionOptions) (*mcp.Server, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	deps.ActorUserId = strings.TrimSpace(deps.ActorUserId)
	if deps.ActorUserId == "" && deps.ActorAuthenticator == nil {
		return nil, errors.New("mcp actor_user_id or actor authenticator is required")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "pomelo-orbit-mcp", Version: implementationVersion}, &mcp.ServerOptions{Instructions: orbitInstructions})
	core := &core{deps: deps, scope: projectScope{id: strings.TrimSpace(deps.SelectedProjectId), fixed: deps.ScopeFixed}}
	if deps.ActorAuthenticator != nil {
		server.AddReceivingMiddleware(core.authorizeToolCalls)
	}
	core.registerTools(server, options)
	return server, nil
}

type core struct {
	deps            Dependencies
	scope           projectScope
	authorizationMu sync.Mutex
}

func (c *core) authorizeToolCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			if err := c.ensureActor(ctx); err != nil {
				return authenticationToolError(err), nil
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

func authenticationToolError(err error) *mcp.CallToolResult {
	message := "internal_error: MCP authentication is unavailable"
	switch {
	case apperror.IsKind(err, apperror.KindUnauthorized):
		message = "unauthorized: MCP authentication is required before tools can be used"
	case apperror.IsKind(err, apperror.KindUnavailable):
		classification := apperror.Classify(err)
		message = "service_unavailable: " + classification.Message
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}, IsError: true}
}

func toolError(err error) error {
	classification := apperror.Classify(err)
	return fmt.Errorf("%s: %s", classification.Code, classification.Message)
}
