package repository

import (
	"context"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// EnvironmentStore persists the physical Environment of each Project, its
// access paths, and per-node active access bindings.
type EnvironmentStore interface {
	Environment(ctx context.Context, id string) (model.Environment, error)
	EnvironmentByProject(ctx context.Context, projectId string) (model.Environment, error)
	CreateEnvironment(ctx context.Context, environment model.Environment) error
	UpdateEnvironment(ctx context.Context, environment model.Environment) error
	BindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)
	UnbindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)

	EnvironmentAccess(ctx context.Context, accessId string) (model.EnvironmentAccess, error)
	ListEnvironmentAccesses(ctx context.Context, environmentId string) ([]model.EnvironmentAccess, error)
	EnvironmentAccessByTarget(ctx context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error)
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
