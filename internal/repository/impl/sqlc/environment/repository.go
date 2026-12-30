package environmentrepo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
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

func (r Repository) EnvironmentAccess(ctx context.Context, accessId string) (model.EnvironmentAccess, error) {
	row, err := r.q(ctx).EnvironmentAccessById(ctx, accessId)
	if err != nil {
		return model.EnvironmentAccess{}, fmt.Errorf("load environment access %s: %w", accessId, sqlcommon.TranslateError(err))
	}
	return accessFrom(row), nil
}

func (r Repository) ListEnvironmentAccesses(ctx context.Context, environmentId string) ([]model.EnvironmentAccess, error) {
	rows, err := r.q(ctx).ListEnvironmentAccessesByEnvironment(ctx, environmentId)
	if err != nil {
		return nil, fmt.Errorf("list environment accesses for %s: %w", environmentId, sqlcommon.TranslateError(err))
	}
	items := make([]model.EnvironmentAccess, 0, len(rows))
	for _, row := range rows {
		items = append(items, accessFrom(environmentsqlc.EnvironmentAccessByIdRow(row)))
	}
	return items, nil
}

// ListActiveSSHEnvironmentAccessesByNodeAndProjects loads all active SSH
// environment accesses bound to nodeId across the specified projects in one query.
func (r Repository) ListActiveSSHEnvironmentAccessesByNodeAndProjects(ctx context.Context, nodeId string, projectIds []string) ([]repository.ActiveSSHEnvironmentAccess, error) {
	uniqueProjectIds := dbmodel.UniqueIds(projectIds)
	if nodeId == "" || len(uniqueProjectIds) == 0 {
		return []repository.ActiveSSHEnvironmentAccess{}, nil
	}
	rows, err := r.q(ctx).ListActiveSSHEnvironmentAccessesByNodeAndProjects(ctx, environmentsqlc.ListActiveSSHEnvironmentAccessesByNodeAndProjectsParams{
		NodeId:     nodeId,
		ProjectIds: uniqueProjectIds,
	})
	if err != nil {
		return nil, fmt.Errorf("list active ssh environment accesses for node %s: %w", nodeId, sqlcommon.TranslateError(err))
	}
	items := make([]repository.ActiveSSHEnvironmentAccess, 0, len(rows))
	for _, row := range rows {
		items = append(items, repository.ActiveSSHEnvironmentAccess{
			ProjectId:     row.ProjectId,
			EnvironmentId: row.EnvironmentId,
			Platform:      row.Platform,
			AccessId:      row.AccessId,
			AccessName:    row.AccessName,
			TargetType:    row.TargetType,
			Host:          row.Host.String,
			Port:          int(row.Port.Int64),
			Username:      row.Username.String,
		})
	}
	return items, nil
}

// EnvironmentAccessByTarget finds another active Project with matching access
// configuration. This does not establish Docker daemon identity.
func (r Repository) EnvironmentAccessByTarget(ctx context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error) {
	row, err := r.q(ctx).EnvironmentAccessByTarget(ctx, environmentsqlc.EnvironmentAccessByTargetParams{
		ProjectId:   projectId,
		TargetType:  targetType,
		LocalNodeId: sql.NullString{String: localNodeId, Valid: localNodeId != ""},
		Host:        sql.NullString{String: host, Valid: host != ""},
		Port:        sql.NullInt64{Int64: int64(port), Valid: port > 0},
	})
	if err != nil {
		return model.EnvironmentAccess{}, fmt.Errorf("load environment access by target: %w", sqlcommon.TranslateError(err))
	}
	return accessFrom(environmentsqlc.EnvironmentAccessByIdRow(row)), nil
}

// SharedEnvironmentAccessTargets checks which of the requested local node IDs
// and SSH (host, port) targets are also configured on another active Project.
func (r Repository) SharedEnvironmentAccessTargets(ctx context.Context, projectId string, localNodeIds []string, sshTargets []repository.EnvironmentSSHTargetKey) (repository.SharedEnvironmentTargets, error) {
	result := repository.SharedEnvironmentTargets{
		LocalNodeIds: map[string]struct{}{},
		SSHTargets:   map[repository.EnvironmentSSHTargetKey]struct{}{},
	}
	uniqueLocalIds := dbmodel.UniqueIds(localNodeIds)
	wantedSSH := make(map[repository.EnvironmentSSHTargetKey]struct{}, len(sshTargets))
	seenHosts := make(map[string]struct{}, len(sshTargets))
	seenPorts := make(map[int]struct{}, len(sshTargets))
	hostParams := make([]sql.NullString, 0, len(sshTargets))
	portParams := make([]sql.NullInt64, 0, len(sshTargets))
	for _, target := range sshTargets {
		if target.Host == "" || target.Port <= 0 {
			continue
		}
		if _, exists := wantedSSH[target]; exists {
			continue
		}
		wantedSSH[target] = struct{}{}
		if _, ok := seenHosts[target.Host]; !ok {
			seenHosts[target.Host] = struct{}{}
			hostParams = append(hostParams, sql.NullString{String: target.Host, Valid: true})
		}
		if _, ok := seenPorts[target.Port]; !ok {
			seenPorts[target.Port] = struct{}{}
			portParams = append(portParams, sql.NullInt64{Int64: int64(target.Port), Valid: true})
		}
	}
	if len(uniqueLocalIds) == 0 && len(wantedSSH) == 0 {
		return result, nil
	}
	q := r.q(ctx)
	if len(uniqueLocalIds) > 0 {
		localParams := make([]sql.NullString, 0, len(uniqueLocalIds))
		for _, id := range uniqueLocalIds {
			localParams = append(localParams, sql.NullString{String: id, Valid: true})
		}
		rows, err := q.SharedLocalEnvironmentAccessNodeIds(ctx, environmentsqlc.SharedLocalEnvironmentAccessNodeIdsParams{
			ProjectId:    projectId,
			LocalNodeIds: localParams,
		})
		if err != nil {
			return repository.SharedEnvironmentTargets{}, fmt.Errorf("load shared local environment access targets: %w", sqlcommon.TranslateError(err))
		}
		for _, row := range rows {
			if row.Valid && row.String != "" {
				result.LocalNodeIds[row.String] = struct{}{}
			}
		}
	}
	if len(wantedSSH) > 0 {
		rows, err := q.SharedSSHEnvironmentAccessTargets(ctx, environmentsqlc.SharedSSHEnvironmentAccessTargetsParams{
			ProjectId: projectId,
			Hosts:     hostParams,
			Ports:     portParams,
		})
		if err != nil {
			return repository.SharedEnvironmentTargets{}, fmt.Errorf("load shared ssh environment access targets: %w", sqlcommon.TranslateError(err))
		}
		for _, row := range rows {
			if !row.Host.Valid || !row.Port.Valid {
				continue
			}
			key := repository.EnvironmentSSHTargetKey{
				Host: row.Host.String,
				Port: int(row.Port.Int64),
			}
			if _, ok := wantedSSH[key]; ok {
				result.SSHTargets[key] = struct{}{}
			}
		}
	}
	return result, nil
}

func (r Repository) CreateEnvironmentAccess(ctx context.Context, access model.EnvironmentAccess) error {
	now := time.Now().UTC()
	createdAt, updatedAt := access.CreatedAt, access.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	if err := r.q(ctx).CreateEnvironmentAccess(ctx, environmentsqlc.CreateEnvironmentAccessParams{
		Id:                  access.Id,
		EnvironmentId:       access.EnvironmentId,
		Name:                access.Name,
		TargetType:          access.TargetType,
		LocalSlot:           accessLocalSlot(access),
		LocalNodeId:         dbmodel.NullString(access.LocalNodeId),
		Host:                accessSSHHost(access),
		Port:                accessSSHPort(access),
		Username:            accessSSHUsername(access),
		HostKeyFingerprint:  accessSSHHostKeyFingerprint(access),
		HostIdentityPolicy:  accessSSHHostIdentityPolicy(access),
		Revision:            access.Revision,
		LastProbeRevision:   nullableInt64(access.LastProbeRevision),
		LastProbeStatus:     dbmodel.NullString(access.LastProbeStatus),
		LastProbeAt:         dbmodel.NullTime(access.LastProbeAt),
		LastProbeDiagnostic: dbmodel.NullString(access.LastProbeDiagnostic),
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	}); err != nil {
		return fmt.Errorf("create environment access %s: %w", access.Id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) UpdateEnvironmentAccess(ctx context.Context, access model.EnvironmentAccess) error {
	if err := r.q(ctx).UpdateEnvironmentAccess(ctx, environmentsqlc.UpdateEnvironmentAccessParams{
		Name:                access.Name,
		LocalNodeId:         dbmodel.NullString(access.LocalNodeId),
		Host:                accessSSHHost(access),
		Port:                accessSSHPort(access),
		Username:            accessSSHUsername(access),
		HostKeyFingerprint:  accessSSHHostKeyFingerprint(access),
		HostIdentityPolicy:  accessSSHHostIdentityPolicy(access),
		Revision:            access.Revision,
		LastProbeRevision:   nullableInt64(access.LastProbeRevision),
		LastProbeStatus:     dbmodel.NullString(access.LastProbeStatus),
		LastProbeAt:         dbmodel.NullTime(access.LastProbeAt),
		LastProbeDiagnostic: dbmodel.NullString(access.LastProbeDiagnostic),
		UpdatedAt:           time.Now().UTC(),
		Id:                  access.Id,
		EnvironmentId:       access.EnvironmentId,
	}); err != nil {
		return fmt.Errorf("update environment access %s: %w", access.Id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) DeleteEnvironmentAccess(ctx context.Context, environmentId string, accessId string) error {
	if err := r.q(ctx).DeleteEnvironmentAccess(ctx, environmentsqlc.DeleteEnvironmentAccessParams{
		Id:            accessId,
		EnvironmentId: environmentId,
	}); err != nil {
		return fmt.Errorf("delete environment access %s: %w", accessId, sqlcommon.TranslateDeleteError(err))
	}
	return nil
}

func (r Repository) RecordAccessProbe(ctx context.Context, accessId string, revision int64, statusValue string, probedAt time.Time, diagnostic string) (bool, error) {
	rows, err := r.q(ctx).RecordEnvironmentAccessProbe(ctx, environmentsqlc.RecordEnvironmentAccessProbeParams{
		LastProbeRevision:   sql.NullInt64{Int64: revision, Valid: true},
		LastProbeStatus:     sql.NullString{String: statusValue, Valid: true},
		LastProbeAt:         sql.NullTime{Time: probedAt, Valid: true},
		LastProbeDiagnostic: sql.NullString{String: diagnostic, Valid: diagnostic != ""},
		UpdatedAt:           time.Now().UTC(),
		Id:                  accessId,
		Revision:            revision,
	})
	if err != nil {
		return false, fmt.Errorf("record environment access probe %s: %w", accessId, err)
	}
	return rows == 1, nil
}

func (r Repository) RecordAccessHostKey(ctx context.Context, access model.EnvironmentAccess, fingerprint string) (bool, error) {
	if !access.IsSSH() {
		return false, nil
	}
	rows, err := r.q(ctx).RecordEnvironmentAccessHostKey(ctx, environmentsqlc.RecordEnvironmentAccessHostKeyParams{
		Id:                    access.Id,
		Revision:              access.Revision,
		SSHCredentialId:       access.SSH.CredentialId,
		SshCredentialRevision: access.SSH.CredentialRevision,
		Fingerprint:           sql.NullString{String: fingerprint, Valid: true},
		UpdatedAt:             time.Now().UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("record environment access host key %s: %w", access.Id, err)
	}
	if rows == 1 {
		return true, nil
	}
	// MySQL can report zero affected rows for an identical pin and timestamp.
	current, err := r.EnvironmentAccess(ctx, access.Id)
	if err != nil {
		return false, err
	}
	return current.IsSSH() && current.Revision == access.Revision &&
		current.SSH.CredentialId == access.SSH.CredentialId && current.SSH.CredentialRevision == access.SSH.CredentialRevision &&
		current.SSH.HostKeyFingerprint == fingerprint, nil
}

func (r Repository) HasActiveWorkForAccess(ctx context.Context, accessId string) (bool, error) {
	q := r.q(ctx)
	accessParam := sql.NullString{String: accessId, Valid: accessId != ""}
	deployments, err := q.CountActiveDeploymentsByEnvironmentAccess(ctx, environmentsqlc.CountActiveDeploymentsByEnvironmentAccessParams{
		AccessId:      accessParam,
		WaitingStatus: status.WorkStatusWaitingToRun,
		RunningStatus: status.WorkStatusRunning,
	})
	if err != nil {
		return false, fmt.Errorf("count active deployments for access %s: %w", accessId, err)
	}
	if deployments > 0 {
		return true, nil
	}
	runs, err := q.CountActivePipelineRunsByEnvironmentAccess(ctx, environmentsqlc.CountActivePipelineRunsByEnvironmentAccessParams{
		AccessId:      accessParam,
		WaitingStatus: status.WorkStatusWaitingToRun,
		RunningStatus: status.WorkStatusRunning,
	})
	if err != nil {
		return false, fmt.Errorf("count active pipeline runs for access %s: %w", accessId, err)
	}
	return runs > 0, nil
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
