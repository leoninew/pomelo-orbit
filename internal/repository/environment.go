package repository

import (
	"context"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// ActiveSSHEnvironmentAccess describes a project's active SSH environment access
// bound to a specific Orbit node.
type ActiveSSHEnvironmentAccess struct {
	ProjectId     string
	EnvironmentId string
	Platform      string
	AccessId      string
	AccessName    string
	TargetType    string
	Host          string
	Port          int
	Username      string
}

// EnvironmentSSHTargetKey identifies an SSH access endpoint by host and port.
type EnvironmentSSHTargetKey struct {
	Host string
	Port int
}

// SharedEnvironmentTargets holds local nodes and SSH endpoints that are also
// configured on at least one other active Project.
type SharedEnvironmentTargets struct {
	LocalNodeIds map[string]struct{}
	SSHTargets   map[EnvironmentSSHTargetKey]struct{}
}

// EnvironmentStore persists the physical Environment of each Project, its
// access paths, and per-node active access bindings.
type EnvironmentStore interface {
	EnvironmentByProject(ctx context.Context, projectId string) (model.Environment, error)
	CreateEnvironment(ctx context.Context, environment model.Environment) error
	UpdateEnvironment(ctx context.Context, environment model.Environment) error
	BindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)
	UnbindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)

	EnvironmentAccess(ctx context.Context, accessId string) (model.EnvironmentAccess, error)
	ListEnvironmentAccesses(ctx context.Context, environmentId string) ([]model.EnvironmentAccess, error)
	ListActiveSSHEnvironmentAccessesByNodeAndProjects(ctx context.Context, nodeId string, projectIds []string) ([]ActiveSSHEnvironmentAccess, error)
	EnvironmentAccessByTarget(ctx context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error)
	SharedEnvironmentAccessTargets(ctx context.Context, projectId string, localNodeIds []string, sshTargets []EnvironmentSSHTargetKey) (SharedEnvironmentTargets, error)
	CreateEnvironmentAccess(ctx context.Context, access model.EnvironmentAccess) error
	UpdateEnvironmentAccess(ctx context.Context, access model.EnvironmentAccess) error
	DeleteEnvironmentAccess(ctx context.Context, environmentId string, accessId string) error
	RecordAccessHostKey(ctx context.Context, access model.EnvironmentAccess, fingerprint string) (bool, error)
	RecordAccessProbe(ctx context.Context, accessId string, revision int64, status string, probedAt time.Time, diagnostic string) (bool, error)
	HasActiveWorkForAccess(ctx context.Context, accessId string) (bool, error)

	EnvironmentNodeAccess(ctx context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error)
	SetEnvironmentNodeAccess(ctx context.Context, binding model.EnvironmentNodeAccess) error
	DeleteEnvironmentNodeAccessByAccess(ctx context.Context, accessId string) error
}
