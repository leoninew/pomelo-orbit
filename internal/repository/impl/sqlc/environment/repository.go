package environmentrepo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	environmentsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/environment"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.EnvironmentStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *environmentsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *environmentsqlc.Queries {
		return environmentsqlc.New(dbtx)
	})
}

func (r Repository) EnvironmentByProject(ctx context.Context, projectId string) (model.Environment, error) {
	row, err := r.q(ctx).EnvironmentByProjectId(ctx, projectId)
	if err != nil {
		return model.Environment{}, fmt.Errorf("load environment for project %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	return environmentFrom(row), nil
}

func (r Repository) CreateEnvironment(ctx context.Context, environment model.Environment) error {
	now := time.Now().UTC()
	createdAt, updatedAt := environment.CreatedAt, environment.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	if err := r.q(ctx).CreateEnvironment(ctx, environmentsqlc.CreateEnvironmentParams{
		Id:                   environment.Id,
		ProjectId:            environment.ProjectId,
		Code:                 environment.Code,
		Platform:             environment.Platform,
		WorkspaceRoot:        environmentWorkspaceRoot(environment),
		TargetRevision:       environment.TargetRevision,
		GatewayApplicationId: dbmodel.NullString(environment.GatewayApplicationId),
		CreatedAt:            createdAt,
		UpdatedAt:            updatedAt,
	}); err != nil {
		return fmt.Errorf("create environment for project %s: %w", environment.ProjectId, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) UpdateEnvironment(ctx context.Context, environment model.Environment) error {
	updatedAt := environment.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	if err := r.q(ctx).UpdateEnvironment(ctx, environmentsqlc.UpdateEnvironmentParams{
		Code:                 environment.Code,
		Platform:             environment.Platform,
		WorkspaceRoot:        environmentWorkspaceRoot(environment),
		TargetRevision:       environment.TargetRevision,
		GatewayApplicationId: dbmodel.NullString(environment.GatewayApplicationId),
		UpdatedAt:            updatedAt,
		Id:                   environment.Id,
	}); err != nil {
		return fmt.Errorf("update environment %s: %w", environment.Id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) BindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error) {
	rows, err := r.q(ctx).BindGatewayApplication(ctx, environmentsqlc.BindGatewayApplicationParams{
		GatewayApplicationId: sql.NullString{String: gatewayApplicationId, Valid: true},
		UpdatedAt:            time.Now().UTC(),
		Id:                   environmentId,
	})
	if err != nil {
		return false, fmt.Errorf("bind gateway application %s to environment %s: %w", gatewayApplicationId, environmentId, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) UnbindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error) {
	rows, err := r.q(ctx).UnbindGatewayApplication(ctx, environmentsqlc.UnbindGatewayApplicationParams{
		UpdatedAt:            time.Now().UTC(),
		Id:                   environmentId,
		GatewayApplicationId: sql.NullString{String: gatewayApplicationId, Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("unbind gateway application %s from environment %s: %w", gatewayApplicationId, environmentId, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) EnvironmentNodeAccess(ctx context.Context, environmentId string, nodeId string) (model.EnvironmentNodeAccess, error) {
	row, err := r.q(ctx).EnvironmentNodeAccessByKey(ctx, environmentsqlc.EnvironmentNodeAccessByKeyParams{
		EnvironmentId: environmentId,
		NodeId:        nodeId,
	})
	if err != nil {
		return model.EnvironmentNodeAccess{}, fmt.Errorf("load environment node access %s/%s: %w", environmentId, nodeId, sqlcommon.TranslateError(err))
	}
	return model.EnvironmentNodeAccess{
		EnvironmentId: row.EnvironmentId,
		NodeId:        row.NodeId,
		AccessId:      row.AccessId,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func (r Repository) SetEnvironmentNodeAccess(ctx context.Context, binding model.EnvironmentNodeAccess) error {
	now := binding.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		rows, err := q.UpdateEnvironmentNodeAccess(txCtx, environmentsqlc.UpdateEnvironmentNodeAccessParams{
			AccessId:      binding.AccessId,
			UpdatedAt:     now,
			EnvironmentId: binding.EnvironmentId,
			NodeId:        binding.NodeId,
		})
		if err != nil {
			return fmt.Errorf("update environment node access %s/%s: %w", binding.EnvironmentId, binding.NodeId, sqlcommon.TranslateError(err))
		}
		if rows > 0 {
			return nil
		}
		if err := q.InsertEnvironmentNodeAccess(txCtx, environmentsqlc.InsertEnvironmentNodeAccessParams{
			EnvironmentId: binding.EnvironmentId,
			NodeId:        binding.NodeId,
			AccessId:      binding.AccessId,
			UpdatedAt:     now,
		}); err != nil {
			return fmt.Errorf("insert environment node access %s/%s: %w", binding.EnvironmentId, binding.NodeId, sqlcommon.TranslateError(err))
		}
		return nil
	})
}

func (r Repository) DeleteEnvironmentNodeAccessByAccess(ctx context.Context, accessId string) error {
	if err := r.q(ctx).DeleteEnvironmentNodeAccessByAccess(ctx, accessId); err != nil {
		return fmt.Errorf("delete environment node access for %s: %w", accessId, sqlcommon.TranslateError(err))
	}
	return nil
}

func environmentFrom(row environmentsqlc.Environment) model.Environment {
	return model.Environment{
		Id:                   row.Id,
		ProjectId:            row.ProjectId,
		Code:                 row.Code,
		Platform:             row.Platform,
		WorkspaceRoot:        row.WorkspaceRoot.String,
		TargetRevision:       row.TargetRevision,
		GatewayApplicationId: dbmodel.StringPtr(row.GatewayApplicationId),
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}
}

func accessFrom(row environmentsqlc.EnvironmentAccessByIdRow) model.EnvironmentAccess {
	item := model.EnvironmentAccess{
		Id:                  row.Id,
		EnvironmentId:       row.EnvironmentId,
		Name:                row.Name,
		TargetType:          row.TargetType,
		LocalNodeId:         dbmodel.StringPtr(row.LocalNodeId),
		Revision:            row.Revision,
		LastProbeRevision:   int64Ptr(row.LastProbeRevision),
		LastProbeStatus:     dbmodel.StringPtr(row.LastProbeStatus),
		LastProbeAt:         dbmodel.TimePtr(row.LastProbeAt),
		LastProbeDiagnostic: dbmodel.StringPtr(row.LastProbeDiagnostic),
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
	}
	if item.TargetType == model.EnvironmentTargetTypeSSH {
		item.SSH = &model.EnvironmentSSHTarget{
			Host:               row.Host.String,
			Port:               int(row.Port.Int64),
			Username:           row.Username.String,
			CredentialId:       row.SSHCredentialId.String,
			CredentialRevision: row.SshCredentialRevision.Int64,
			HostKeyFingerprint: row.HostKeyFingerprint.String,
			HostIdentityPolicy: row.HostIdentityPolicy,
		}
	}
	return item
}

func accessLocalSlot(value model.EnvironmentAccess) sql.NullInt32 {
	if value.TargetType == model.EnvironmentTargetTypeLocal {
		return sql.NullInt32{Int32: 1, Valid: true}
	}
	return sql.NullInt32{}
}

func accessSSHHost(value model.EnvironmentAccess) sql.NullString {
	if value.SSH == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: value.SSH.Host, Valid: true}
}

func accessSSHPort(value model.EnvironmentAccess) sql.NullInt64 {
	if value.SSH == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value.SSH.Port), Valid: true}
}

func accessSSHUsername(value model.EnvironmentAccess) sql.NullString {
	if value.SSH == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: value.SSH.Username, Valid: true}
}

func environmentWorkspaceRoot(value model.Environment) sql.NullString {
	if value.WorkspaceRoot == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value.WorkspaceRoot, Valid: true}
}

func accessSSHHostKeyFingerprint(value model.EnvironmentAccess) sql.NullString {
	if value.SSH == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: value.SSH.HostKeyFingerprint, Valid: value.SSH.HostKeyFingerprint != ""}
}

func accessSSHHostIdentityPolicy(value model.EnvironmentAccess) string {
	if value.SSH == nil || value.SSH.HostIdentityPolicy == "" {
		return model.EnvironmentHostIdentityPolicyNegotiated
	}
	return value.SSH.HostIdentityPolicy
}

func nullableInt64(value *int64) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *value, Valid: true}
}

func int64Ptr(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}
