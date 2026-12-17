package orbit

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
	server   *mcp.Server
	runner   TransactionRunner
	readOnly bool
}

func (c *core) registerTools(server *mcp.Server, options SessionOptions) {
	reg := toolRegistry{server: server, runner: c.deps.TransactionRunner, readOnly: options.ReadOnly}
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
	registerTool(reg.server, name, description, handle)
}

func addExternalWriteTool[Input any](reg toolRegistry, name, description string, handle toolHandler[Input]) {
	if !reg.readOnly {
		registerTool(reg.server, name, description, handle)
	}
}

func addWriteTool[Input any](reg toolRegistry, name, description string, handle toolHandler[Input]) {
	if reg.readOnly {
		return
	}
	registerTool(reg.server, name, description, func(ctx context.Context, input Input) (map[string]any, error) {
		if reg.runner == nil {
			return nil, apperror.New(apperror.KindInternal, "MCP write transaction runner is not configured")
		}
		var output map[string]any
		err := reg.runner.RunInTransaction(ctx, func(txCtx context.Context) error {
			var err error
			output, err = handle(txCtx, input)
			return err
		})
		return output, err
	})
}

func registerTool[Input any](server *mcp.Server, name, description string, handle toolHandler[Input]) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, input Input) (result *mcp.CallToolResult, output map[string]any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Default().Error("MCP tool handler panicked", "tool", name, "panic", recovered, "stack", string(debug.Stack()))
				result = nil
				output = nil
				err = toolError(apperror.New(apperror.KindInternal, "Internal server error."))
			}
		}()
		output, err = handle(ctx, input)
		if err != nil {
			return nil, nil, toolError(err)
		}
		return nil, output, nil
	})
}

func writeResult(operation string, resourceIds map[string]string, data map[string]any) map[string]any {
	result := map[string]any{"operation": operation, "resource_ids": resourceIds}
	maps.Copy(result, data)
	return result
}
