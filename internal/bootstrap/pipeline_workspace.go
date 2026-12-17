package bootstrap

import (
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/pipelineworkspace"
)

// newPipelineWorkspace creates the control-plane workspace factory whose
// per-run paths are derived via WorkspaceForTarget from the resolved project Environment.
func newPipelineWorkspace(cfg config.Config, _ domainStores, resolver pipelineworkspace.PhysicalWorkspaceResolver, _ string) *pipelineworkspace.Workspace {
	return pipelineworkspace.NewWithResolver(workspacepath.PipelineRoot(cfg.Workspace.Root), resolver)
}
