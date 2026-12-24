package orbit

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const defaultKeepaliveInterval = 25 * time.Second

type callToolRequestKey struct{}

func withCallToolRequest(ctx context.Context, req *mcp.CallToolRequest) context.Context {
	if req == nil {
		return ctx
	}
	return context.WithValue(ctx, callToolRequestKey{}, req)
}

func callToolRequestFromContext(ctx context.Context) *mcp.CallToolRequest {
	req, _ := ctx.Value(callToolRequestKey{}).(*mcp.CallToolRequest)
	return req
}

func armRequestSSEKeepalive(req *mcp.CallToolRequest) {
	if req == nil || req.Extra == nil || req.Extra.TokenInfo == nil {
		return
	}
	if arm, ok := req.Extra.TokenInfo.Extra[tokenInfoArmKeepaliveKey].(func()); ok && arm != nil {
		arm()
	}
}

func startWaitProgress(ctx context.Context, interval time.Duration) func() {
	req := callToolRequestFromContext(ctx)
	if req == nil || req.Session == nil || req.Params == nil {
		return func() {}
	}
	token := req.Params.GetProgressToken()
	if token == nil {
		return func() {}
	}
	if interval <= 0 {
		interval = defaultKeepaliveInterval
	}
	startedAt := time.Now()
	progressCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-progressCtx.Done():
				return
			case <-ticker.C:
				elapsed := time.Since(startedAt).Seconds()
				if err := req.Session.NotifyProgress(progressCtx, &mcp.ProgressNotificationParams{
					ProgressToken: token,
					Progress:      elapsed,
					Message:       "waiting",
				}); err != nil {
					return
				}
			}
		}
	}()
	return func() {
		cancel()
		wg.Wait()
	}
}

type Toolset string

const (
	ToolsetCore      Toolset = "core"
	ToolsetCIConfig  Toolset = "ci_config"
	ToolsetCIRun     Toolset = "ci_run"
	ToolsetCDConfig  Toolset = "cd_config"
	ToolsetCDDeploy  Toolset = "cd_deploy"
	ToolsetCDIngress Toolset = "cd_ingress"
)

type SessionOptions struct {
	Toolsets []Toolset
	ReadOnly bool
}

func (options SessionOptions) validate() error {
	for _, set := range options.Toolsets {
		switch set {
		case ToolsetCore, ToolsetCIConfig, ToolsetCIRun, ToolsetCDConfig, ToolsetCDDeploy, ToolsetCDIngress:
		default:
			return fmt.Errorf("unknown MCP toolset %q", set)
		}
	}
	return nil
}

type toolRegistry struct {
	server    *mcp.Server
	logger    *slog.Logger
	readOnly  bool
	transport string
	audit     func() (userID string, projectID string)
}

func (r toolRegistry) transportName() string {
	return normalizeTransport(r.transport)
}

func (r toolRegistry) auditContext() (userID string, projectID string) {
	if r.audit == nil {
		return "", ""
	}
	return r.audit()
}

func (c *core) registerTools(server *mcp.Server, options SessionOptions) {
	reg := toolRegistry{
		server:    server,
		logger:    c.logger,
		readOnly:  options.ReadOnly,
		transport: c.deps.Transport,
		audit: func() (string, string) {
			return c.actorUserId(), c.selectedProjectId()
		},
	}
	enabled := func(set Toolset) bool { return options.Toolsets == nil || slices.Contains(options.Toolsets, set) }
	if enabled(ToolsetCore) {
		c.registerCoreTools(reg)
		c.registerEnvironmentTools(reg)
	}
	if enabled(ToolsetCIConfig) {
		c.registerRepositoryTools(reg)
		c.registerCredentialTools(reg)
		c.registerArtifactRegistryTools(reg)
		c.registerPipelineStageTools(reg)
		c.registerPipelineTools(reg)
	}
	if enabled(ToolsetCIRun) {
		c.registerPipelineRunTools(reg)
	}
	if enabled(ToolsetCDConfig) {
		c.registerApplicationTools(reg)
		c.registerVersionComponentTools(reg)
		c.registerServiceTools(reg)
	}
	if enabled(ToolsetCDDeploy) {
		c.registerDeploymentTools(reg)
		c.registerRuntimeTools(reg)
		c.registerVerificationTools(reg)
	}
	if enabled(ToolsetCDIngress) {
		c.registerGatewayTools(reg)
		c.registerRouteTools(reg)
		c.registerDNSTools(reg)
	}
}

type toolHandler[Input any] func(context.Context, Input) (map[string]any, error)

func addReadTool[Input any](reg toolRegistry, name, description string, handle toolHandler[Input]) {
	registerTool(reg, name, description, handle)
}

func addWriteTool[Input any](reg toolRegistry, name, description string, handle toolHandler[Input]) {
	if !reg.readOnly {
		registerTool(reg, name, description, handle)
	}
}

func registerTool[Input any](reg toolRegistry, name, description string, handle toolHandler[Input]) {
	mcp.AddTool(reg.server, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, req *mcp.CallToolRequest, input Input) (result *mcp.CallToolResult, output map[string]any, err error) {
		startedAt := time.Now()
		ctx = withCallToolRequest(ctx, req)
		armRequestSSEKeepalive(req)
		var callErr error
		var callCode string
		defer func() {
			durationMS := time.Since(startedAt).Milliseconds()
			userID, projectID := reg.auditContext()
			transport := reg.transportName()
			if recovered := recover(); recovered != nil {
				reg.logger.ErrorContext(ctx, "MCP tool handler panicked",
					"transport", transport,
					"user_id", userID,
					"project_id", projectID,
					"tool", name,
					"duration_ms", durationMS,
					"outcome", "error",
					"code", "internal_error",
					"panic", recovered,
					"stack", string(debug.Stack()),
				)
				result = nil
				output = nil
				err = toolError(apperror.New(apperror.KindInternal, "Internal server error."))
				return
			}
			if callErr != nil {
				level := slog.LevelWarn
				if apperror.IsServerError(callErr) {
					level = slog.LevelError
				}
				reg.logger.Log(ctx, level, "MCP tool call failed",
					"transport", transport,
					"user_id", userID,
					"project_id", projectID,
					"tool", name,
					"duration_ms", durationMS,
					"outcome", "error",
					"code", callCode,
					"error", callErr,
				)
				return
			}
			reg.logger.InfoContext(ctx, "MCP tool call completed",
				"transport", transport,
				"user_id", userID,
				"project_id", projectID,
				"tool", name,
				"duration_ms", durationMS,
				"outcome", "ok",
			)
		}()
		output, callErr = handle(ctx, input)
		if callErr != nil {
			classification := apperror.Classify(callErr)
			callCode = classification.Code
			return nil, nil, fmt.Errorf("%s: %s", classification.Code, classification.Message)
		}
		return nil, output, nil
	})
}

func writeResult(operation string, resourceIds map[string]string, data map[string]any) map[string]any {
	result := map[string]any{"operation": operation, "resource_ids": resourceIds}
	maps.Copy(result, data)
	return result
}
