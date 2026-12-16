package bootstrap

import (
	"context"
	"errors"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/pipelineworkspace"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// newPipelineWorkspace keeps CI under the same Environment root as CD. CI is
// executed by the control-plane Docker runner, so only a local access active
// and bound to the current Orbit node can provide a usable bind source.
func newPipelineWorkspace(cfg config.Config, stores domainStores, resolver pipelineworkspace.PhysicalWorkspaceResolver, nodeId string) *pipelineworkspace.Workspace {
	normalizedNodeId := strings.ToLower(strings.TrimSpace(nodeId))
	return pipelineworkspace.NewWithProjectResolver(
		cfg.Workspace.Root,
		resolver,
		func(ctx context.Context, projectId string) (string, error) {
			environment, err := stores.environment.EnvironmentByProject(ctx, strings.TrimSpace(projectId))
			if err != nil {
				return "", err
			}
			if normalizedNodeId == "" {
				return "", errors.New("current Orbit node_id is required to resolve pipeline workspace")
			}
			binding, err := stores.environment.EnvironmentNodeAccess(ctx, environment.Id, normalizedNodeId)
			if errors.Is(err, repository.ErrNotFound) {
				return "", errors.New("no environment access is active on the current Orbit node")
			}
			if err != nil {
				return "", err
			}
			access, err := stores.environment.EnvironmentAccess(ctx, binding.AccessId)
			if err != nil {
				return "", err
			}
			if !access.IsLocal() || access.LocalNodeId == nil || *access.LocalNodeId != normalizedNodeId {
				return "", errors.New("pipeline workspace requires a local Environment access bound to the current Orbit node")
			}
			if strings.TrimSpace(environment.WorkspaceRoot) == "" {
				return "", errors.New("project environment workspace root must be configured before running a pipeline")
			}
			return environment.WorkspaceRoot, nil
		},
	)
}
