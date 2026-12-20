package deploymentrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	deploymentsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/deployment"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.DeploymentStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *deploymentsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *deploymentsqlc.Queries {
		return deploymentsqlc.New(dbtx)
	})
}

func projectScopeId(value string) sql.NullString {
	return sql.NullString{String: strings.TrimSpace(value), Valid: true}
}

func (r Repository) CreateDeployment(ctx context.Context, projectId string, deployment model.Deployment) error {
	projectId = strings.TrimSpace(projectId)
	if deployment.ProjectId == nil || strings.TrimSpace(*deployment.ProjectId) != projectId {
		return fmt.Errorf("deployment project scope does not match create request")
	}
	startedAt := deployment.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	err := r.q(ctx).CreateDeployment(ctx, deploymentsqlc.CreateDeploymentParams{
		WorkingDirectory:          dbmodel.NullString(deployment.WorkingDirectory),
		Id:                        deployment.Id,
		ProjectId:                 projectScopeId(projectId),
		ApplicationId:             dbmodel.NullString(deployment.ApplicationId),
		ApplicationName:           deployment.ApplicationName,
		VersionId:                 dbmodel.NullString(deployment.VersionId),
		ServiceId:                 dbmodel.NullString(deployment.ServiceId),
		EnvironmentId:             dbmodel.NullString(deployment.EnvironmentId),
		EnvironmentTargetType:     dbmodel.NullString(deployment.EnvironmentTargetType),
		EnvironmentTargetRevision: dbmodel.NullInt64(deployment.EnvironmentTargetRevision),
		EnvironmentAccessId:       dbmodel.NullString(deployment.EnvironmentAccessId),
		EnvironmentAccessRevision: dbmodel.NullInt64(deployment.EnvironmentAccessRevision),
		SSHCredentialId:           dbmodel.NullString(deployment.SSHCredentialId),
		SshCredentialRevision:     dbmodel.NullInt64(deployment.SSHCredentialRevision),
		GatewayApplicationId:      dbmodel.NullString(deployment.GatewayApplicationId),
		OptionsJson:               dbmodel.NullString(deployment.OptionsJSON),
		EffectivePlanHash:         dbmodel.NullString(deployment.EffectivePlanHash),
		OperationType:             deployment.OperationType,
		TriggerType:               deployment.TriggerType,
		CommandText:               deployment.CommandText,
		Status:                    deployment.Status,
		StartedAt:                 startedAt,
		IsRollback:                dbmodel.BoolInt(deployment.IsRollback),
		RollbackFromDeploymentId:  dbmodel.NullString(deployment.RollbackFromDeploymentId),
	})
	if err != nil {
		return fmt.Errorf("create deployment %s: %w", deployment.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) CompleteDeployment(ctx context.Context, projectId string, id string, deployStatus string, message string) (bool, error) {
	q := r.q(ctx)
	startedAt, err := q.DeploymentStartedAt(ctx, deploymentsqlc.DeploymentStartedAtParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return false, fmt.Errorf("load deployment started_at %s: %w", id, sqlcommon.TranslateError(err))
	}
	fallbackStatus := status.WorkStatusRunning
	if deployStatus == status.WorkStatusFaulted {
		fallbackStatus = status.WorkStatusWaitingToRun
	}
	now := time.Now().UTC()
	durationMs := now.Sub(startedAt).Milliseconds()
	rows, err := q.CompleteDeployment(ctx, deploymentsqlc.CompleteDeploymentParams{
		Status:         deployStatus,
		FinishedAt:     sql.NullTime{Time: now, Valid: true},
		DurationMs:     sql.NullInt64{Int64: durationMs, Valid: true},
		ErrorMessage:   message,
		Id:             id,
		ProjectId:      projectScopeId(projectId),
		CurrentStatus:  status.WorkStatusRunning,
		FallbackStatus: fallbackStatus,
	})
	if err != nil {
		return false, fmt.Errorf("complete deployment %s: %w", id, translateWriteError(err))
	}
	return rows == 1, nil
}

func (r Repository) ListDeployments(ctx context.Context, projectId string, applicationId string, statusFilter string, search string, dateFrom *time.Time, dateTo *time.Time, page int, perPage int) (repository.Page[model.Deployment], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.SearchPattern(search)
	appFilter := strings.TrimSpace(applicationId)
	stFilter := strings.TrimSpace(statusFilter)
	appNS := sql.NullString{String: appFilter, Valid: appFilter != ""}
	statusValue := sql.NullString{String: stFilter, Valid: stFilter != ""}
	applicationNamePattern := sql.NullString{String: pattern, Valid: raw != ""}
	projectId = strings.TrimSpace(projectId)
	q := r.q(ctx)
	total, err := q.CountDeployments(ctx, deploymentsqlc.CountDeploymentsParams{
		ProjectId:              sql.NullString{String: projectId, Valid: true},
		ApplicationId:          appNS,
		Status:                 statusValue,
		ApplicationNamePattern: applicationNamePattern,
		DateFrom:               dbmodel.NullTime(dateFrom),
		DateTo:                 dbmodel.NullTime(dateTo),
	})
	if err != nil {
		return repository.Page[model.Deployment]{}, fmt.Errorf("count deployments: %w", sqlcommon.TranslateError(err))
	}
	if int64(page-1) > int64(math.MaxInt32)/int64(perPage) {
		return repository.Page[model.Deployment]{Items: []model.Deployment{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	offset := int32((page - 1) * perPage)
	rows, err := q.ListDeployments(ctx, deploymentsqlc.ListDeploymentsParams{
		ProjectId:              sql.NullString{String: projectId, Valid: true},
		ApplicationId:          appNS,
		Status:                 statusValue,
		ApplicationNamePattern: applicationNamePattern,
		DateFrom:               dbmodel.NullTime(dateFrom),
		DateTo:                 dbmodel.NullTime(dateTo),
		Offset:                 offset,
		Limit:                  int32(perPage),
	})
	if err != nil {
		return repository.Page[model.Deployment]{}, fmt.Errorf("list deployments: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.Deployment, 0, len(rows))
	for _, row := range rows {
		items = append(items, deploymentModel(row))
	}
	return repository.Page[model.Deployment]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) Deployment(ctx context.Context, projectId string, id string) (model.Deployment, error) {
	row, err := r.q(ctx).DeploymentById(ctx, deploymentsqlc.DeploymentByIdParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return model.Deployment{}, fmt.Errorf("load deployment %s: %w", id, sqlcommon.TranslateError(err))
	}
	return deploymentModel(row), nil
}

func (r Repository) DeleteDeployment(ctx context.Context, projectId string, id string) error {
	if err := r.q(ctx).DeleteDeployment(ctx, deploymentsqlc.DeleteDeploymentParams{Id: id, ProjectId: projectScopeId(projectId)}); err != nil {
		return fmt.Errorf("delete deployment %s: %w", id, translateDeleteError(err))
	}
	return nil
}

func (r Repository) ClearProjectDeploymentHistory(ctx context.Context, projectId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		scope := projectScopeId(projectId)
		if err := q.ClearProjectDeploymentRollbackReferences(txCtx, scope); err != nil {
			return fmt.Errorf("clear project deployment rollback references: %w", translateWriteError(err))
		}
		if err := q.ClearProjectDeploymentHistory(txCtx, scope); err != nil {
			return fmt.Errorf("clear project deployment history: %w", translateDeleteError(err))
		}
		return nil
	})
}

func (r Repository) CancelDeployment(ctx context.Context, projectId string, id string) (bool, error) {
	q := r.q(ctx)
	startedAt, err := q.DeploymentStartedAt(ctx, deploymentsqlc.DeploymentStartedAtParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return false, fmt.Errorf("load deployment started_at %s: %w", id, sqlcommon.TranslateError(err))
	}
	now := time.Now().UTC()
	durationMs := now.Sub(startedAt).Milliseconds()
	rows, err := q.CancelDeployment(ctx, deploymentsqlc.CancelDeploymentParams{
		NewStatus:     status.WorkStatusCanceled,
		FinishedAt:    sql.NullTime{Time: now, Valid: true},
		DurationMs:    sql.NullInt64{Int64: durationMs, Valid: true},
		ErrorMessage:  sql.NullString{String: "Cancelled by user", Valid: true},
		Id:            id,
		ProjectId:     projectScopeId(projectId),
		WaitingStatus: status.WorkStatusWaitingToRun,
		RunningStatus: status.WorkStatusRunning,
	})
	if err != nil {
		return false, fmt.Errorf("cancel deployment %s: %w", id, translateWriteError(err))
	}
	return rows == 1, nil
}

func (r Repository) BeginDeployment(ctx context.Context, projectId string, id string) (bool, error) {
	rows, err := r.q(ctx).BeginDeployment(ctx, deploymentsqlc.BeginDeploymentParams{
		Status:        status.WorkStatusRunning,
		StartedAt:     time.Now().UTC(),
		Id:            id,
		ProjectId:     projectScopeId(projectId),
		WaitingStatus: status.WorkStatusWaitingToRun,
	})
	if err != nil {
		return false, fmt.Errorf("begin deployment %s: %w", id, translateWriteError(err))
	}
	return rows == 1, nil
}

func (r Repository) CancelObsoleteDeployment(ctx context.Context, projectId, id string) (bool, error) {
	q := r.q(ctx)
	startedAt, err := q.DeploymentStartedAt(ctx, deploymentsqlc.DeploymentStartedAtParams{ProjectId: projectScopeId(projectId), Id: id})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load obsolete deployment %s: %w", id, sqlcommon.TranslateError(err))
	}
	now := time.Now().UTC()
	rows, err := q.CancelObsoleteDeployment(ctx, deploymentsqlc.CancelObsoleteDeploymentParams{
		Id: id, ProjectId: projectScopeId(projectId), FinishedAt: sql.NullTime{Time: now, Valid: true},
		DurationMs:   sql.NullInt64{Int64: now.Sub(startedAt).Milliseconds(), Valid: true},
		ErrorMessage: sql.NullString{String: "Superseded by a newer Service operation", Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("cancel obsolete deployment %s: %w", id, translateWriteError(err))
	}
	return rows == 1, nil
}

func (r Repository) CancelSupersededDeployments(ctx context.Context, projectId, serviceId, currentDeploymentId string) ([]string, error) {
	q := r.q(ctx)
	scopeId := projectScopeId(projectId)
	rows, err := q.SupersededDeployments(ctx, deploymentsqlc.SupersededDeploymentsParams{
		ProjectId:           scopeId,
		ServiceId:           sql.NullString{String: serviceId, Valid: true},
		CurrentDeploymentId: sql.NullString{String: currentDeploymentId, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list superseded deployments for service %s: %w", serviceId, sqlcommon.TranslateError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	now := time.Now().UTC()
	var canceled []string
	var failures []error
	for _, row := range rows {
		affected, err := q.CancelObsoleteDeployment(ctx, deploymentsqlc.CancelObsoleteDeploymentParams{
			Id:           row.Id,
			ProjectId:    scopeId,
			FinishedAt:   sql.NullTime{Time: now, Valid: true},
			DurationMs:   sql.NullInt64{Int64: now.Sub(row.StartedAt).Milliseconds(), Valid: true},
			ErrorMessage: sql.NullString{String: "Superseded by a newer Service operation", Valid: true},
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("cancel superseded deployment %s: %w", row.Id, translateWriteError(err)))
		} else if affected == 1 {
			canceled = append(canceled, row.Id)
		}
	}
	return canceled, errors.Join(failures...)
}

func (r Repository) HasActiveDeployment(ctx context.Context, projectId string, serviceId string) (bool, error) {
	count, err := r.q(ctx).CountActiveDeploymentsByService(ctx, deploymentsqlc.CountActiveDeploymentsByServiceParams{
		ServiceId:     sql.NullString{String: serviceId, Valid: strings.TrimSpace(serviceId) != ""},
		ProjectId:     projectScopeId(projectId),
		WaitingStatus: status.WorkStatusWaitingToRun,
		RunningStatus: status.WorkStatusRunning,
	})
	if err != nil {
		return false, fmt.Errorf("count active deployments for service %s: %w", serviceId, sqlcommon.TranslateError(err))
	}
	return count > 0, nil
}

func (r Repository) ActiveDeploymentServiceIds(ctx context.Context, projectId string, serviceIds []string) (map[string]bool, error) {
	ids := uniqueIds(serviceIds)
	result := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).ActiveDeploymentServiceIds(ctx, deploymentsqlc.ActiveDeploymentServiceIdsParams{
		ProjectId:     projectId,
		ServiceIds:    ids,
		WaitingStatus: status.WorkStatusWaitingToRun,
		RunningStatus: status.WorkStatusRunning,
	})
	if err != nil {
		return nil, fmt.Errorf("list active deployment service ids: %w", sqlcommon.TranslateError(err))
	}
	for _, id := range rows {
		result[id] = true
	}
	return result, nil
}

func (r Repository) LatestSuccessfulDeploymentPlanHash(ctx context.Context, projectId string, serviceId string) (*string, error) {
	value, err := r.q(ctx).LatestSuccessfulDeploymentPlanHash(ctx, deploymentsqlc.LatestSuccessfulDeploymentPlanHashParams{
		ServiceId: sql.NullString{String: serviceId, Valid: serviceId != ""},
		ProjectId: projectScopeId(projectId),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load latest successful deployment plan hash for service %s: %w", serviceId, sqlcommon.TranslateError(err))
	}
	return dbmodel.StringPtr(value), nil
}

func (r Repository) LatestSuccessfulDeploymentPlanHashes(ctx context.Context, projectId string, serviceIds []string) (map[string]string, error) {
	ids := uniqueIds(serviceIds)
	result := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).LatestSuccessfulDeploymentPlanHashesByServices(ctx, deploymentsqlc.LatestSuccessfulDeploymentPlanHashesByServicesParams{
		ProjectId:  projectId,
		ServiceIds: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("load latest successful deployment plan hashes: %w", sqlcommon.TranslateError(err))
	}
	for _, row := range rows {
		if row.EffectivePlanHash.Valid {
			result[row.ServiceId] = row.EffectivePlanHash.String
		}
	}
	return result, nil
}

func uniqueIds(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func deploymentModel(row deploymentsqlc.Deployment) model.Deployment {
	return model.Deployment{
		WorkingDirectory:          dbmodel.StringPtr(row.WorkingDirectory),
		Id:                        row.Id,
		ProjectId:                 dbmodel.StringPtr(row.ProjectId),
		ApplicationId:             dbmodel.StringPtr(row.ApplicationId),
		ApplicationName:           row.ApplicationName,
		VersionId:                 dbmodel.StringPtr(row.VersionId),
		ServiceId:                 dbmodel.StringPtr(row.ServiceId),
		EnvironmentId:             dbmodel.StringPtr(row.EnvironmentId),
		EnvironmentTargetType:     dbmodel.StringPtr(row.EnvironmentTargetType),
		EnvironmentTargetRevision: dbmodel.Int64Ptr(row.EnvironmentTargetRevision),
		EnvironmentAccessId:       dbmodel.StringPtr(row.EnvironmentAccessId),
		EnvironmentAccessRevision: dbmodel.Int64Ptr(row.EnvironmentAccessRevision),
		SSHCredentialId:           dbmodel.StringPtr(row.SSHCredentialId),
		SSHCredentialRevision:     dbmodel.Int64Ptr(row.SshCredentialRevision),
		GatewayApplicationId:      dbmodel.StringPtr(row.GatewayApplicationId),
		OptionsJSON:               dbmodel.StringPtr(row.OptionsJson),
		EffectivePlanHash:         dbmodel.StringPtr(row.EffectivePlanHash),
		OperationType:             row.OperationType,
		TriggerType:               row.TriggerType,
		CommandText:               row.CommandText,
		Status:                    row.Status,
		StartedAt:                 row.StartedAt,
		FinishedAt:                dbmodel.TimePtr(row.FinishedAt),
		DurationMs:                dbmodel.IntPtrFromNullInt64(row.DurationMs),
		LogText:                   dbmodel.StringPtr(row.LogText),
		ErrorMessage:              dbmodel.StringPtr(row.ErrorMessage),
		IsRollback:                dbmodel.IntBool(row.IsRollback),
		RollbackFromDeploymentId:  dbmodel.StringPtr(row.RollbackFromDeploymentId),
	}
}

func translateWriteError(err error) error {
	if err == nil {
		return nil
	}
	if sqlcommon.IsUniqueViolation(err) {
		return errors.Join(repository.ErrDuplicate, err)
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrMissingReference, err)
	}
	return sqlcommon.TranslateError(err)
}

func translateDeleteError(err error) error {
	if err == nil {
		return nil
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrReferenced, err)
	}
	return sqlcommon.TranslateError(err)
}
