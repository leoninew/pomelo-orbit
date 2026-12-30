package servicerepo

import (
	"context"
	"fmt"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	servicesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/service"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

func serviceFrom(row servicesqlc.Service) model.Service {
	return model.Service{
		CurrentDeploymentId:     dbmodel.StringPtr(row.CurrentDeploymentId),
		Id:                      row.Id,
		ProjectId:               row.ProjectId,
		ApplicationId:           row.ApplicationId,
		Code:                    row.Code,
		VersionId:               row.VersionId,
		Status:                  row.Status,
		CreatedAt:               row.CreatedAt,
		UpdatedAt:               row.UpdatedAt,
		DeploymentDirectory:     row.DeploymentDirectory,
		DirectoryTargetRevision: row.DirectoryTargetRevision,
		RuntimeDirectory:        row.RuntimeDirectory,
		RuntimeTargetRevision:   row.RuntimeTargetRevision,
	}
}

func serviceListFrom(row servicesqlc.Service, applicationName, applicationCode, applicationKind, versionLabel string) model.ServiceListItem {
	svc := serviceFrom(row)
	return model.ServiceListItem{
		CurrentDeploymentId:     svc.CurrentDeploymentId,
		Id:                      svc.Id,
		ProjectId:               svc.ProjectId,
		ApplicationId:           svc.ApplicationId,
		Code:                    svc.Code,
		VersionId:               svc.VersionId,
		Status:                  svc.Status,
		CreatedAt:               svc.CreatedAt,
		UpdatedAt:               svc.UpdatedAt,
		DeploymentDirectory:     svc.DeploymentDirectory,
		DirectoryTargetRevision: svc.DirectoryTargetRevision,
		RuntimeDirectory:        svc.RuntimeDirectory,
		RuntimeTargetRevision:   svc.RuntimeTargetRevision,
		ApplicationName:         applicationName,
		ApplicationCode:         applicationCode,
		ApplicationKind:         applicationKind,
		VersionLabel:            versionLabel,
	}
}

func (r Repository) UpdateServiceDeploymentDirectory(ctx context.Context, projectId, id, directory string, revision int64) error {
	if err := r.q(ctx).UpdateServiceDeploymentDirectory(ctx, servicesqlc.UpdateServiceDeploymentDirectoryParams{ProjectId: projectId, Id: id, Directory: directory, TargetRevision: revision, UpdatedAt: time.Now().UTC()}); err != nil {
		return fmt.Errorf("update service deployment directory %s: %w", id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) BindServiceRuntimeDirectory(ctx context.Context, projectId, id, deploymentId, directory string, revision int64) (bool, error) {
	rows, err := r.q(ctx).BindServiceRuntimeDirectory(ctx, servicesqlc.BindServiceRuntimeDirectoryParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, Directory: directory, TargetRevision: revision, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return false, fmt.Errorf("bind service runtime directory %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) SetServiceCurrentDeployment(ctx context.Context, projectId, id, deploymentId string) error {
	rows, err := r.q(ctx).SetServiceCurrentDeployment(ctx, servicesqlc.SetServiceCurrentDeploymentParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("set current deployment for service %s: %w", id, sqlcommon.TranslateError(err))
	}
	if rows != 1 {
		return fmt.Errorf("service %s or waiting deployment %s: %w", id, deploymentId, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) UpdateServiceDeploymentResult(ctx context.Context, projectId, id, deploymentId, state string, versionId *string) (bool, error) {
	fallbackStatus := status.WorkStatusRunning
	if state == status.ServiceStatusFaulted {
		fallbackStatus = status.WorkStatusWaitingToRun
	}
	rows, err := r.q(ctx).UpdateServiceDeploymentResult(ctx, servicesqlc.UpdateServiceDeploymentResultParams{
		ProjectId:      projectId,
		Id:             id,
		DeploymentId:   deploymentId,
		Status:         state,
		VersionId:      dbmodel.NullString(versionId),
		UpdatedAt:      time.Now().UTC(),
		RunningStatus:  status.WorkStatusRunning,
		FallbackStatus: fallbackStatus,
	})
	if err != nil {
		return false, fmt.Errorf("update service deployment result %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) ReconcileServiceAfterCancellation(ctx context.Context, projectId, id, deploymentId, state string) (bool, error) {
	rows, err := r.q(ctx).ReconcileServiceAfterCancellation(ctx, servicesqlc.ReconcileServiceAfterCancellationParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, Status: state, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return false, fmt.Errorf("reconcile service after cancellation %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) DirectoryServices(ctx context.Context, projectId string) ([]model.Service, error) {
	rows, err := r.q(ctx).DirectoryServices(ctx, projectId)
	if err != nil {
		return nil, fmt.Errorf("list directory services for project %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	result := make([]model.Service, 0, len(rows))
	for _, row := range rows {
		result = append(result, serviceFrom(row))
	}
	return result, nil
}

func (r Repository) UpdateServiceObservedStatus(ctx context.Context, baseline model.Service, environmentId string, targetRevision int64, state string) (bool, error) {
	rows, err := r.q(ctx).UpdateServiceObservedStatus(ctx, servicesqlc.UpdateServiceObservedStatusParams{
		Id: baseline.Id, ProjectId: baseline.ProjectId, Code: baseline.Code, VersionId: baseline.VersionId,
		DeploymentDirectory: baseline.DeploymentDirectory, DirectoryTargetRevision: baseline.DirectoryTargetRevision,
		RuntimeDirectory: baseline.RuntimeDirectory, RuntimeTargetRevision: baseline.RuntimeTargetRevision,
		PreviousStatus: baseline.Status, CurrentDeploymentId: dbmodel.NullString(baseline.CurrentDeploymentId),
		EnvironmentId: environmentId, TargetRevision: targetRevision, Status: state, UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("update service observed status %s: %w", baseline.Id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}
