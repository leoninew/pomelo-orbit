package routesvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	routeSyncPreviewExpiredCode   = "route_sync_preview_expired"
	routeSyncPublishFailedCode    = "route_sync_publish_failed"
	routeSyncPermissionDeniedCode = "route_sync_publish_permission_denied"
)

// PreviewRouteSync freezes a single-route publication or orphan withdrawal plan without comparing runtime resources.
func (s Service) PreviewRouteSync(ctx context.Context, userId string, projectId string, input routedto.RouteSyncPreviewInput) (routedto.RouteSyncPreview, error) {
	routeId := strings.TrimSpace(input.RouteId)
	orphanName := strings.TrimSpace(input.OrphanRouteName)
	if (routeId == "" && orphanName == "") || (routeId != "" && orphanName != "") {
		return routedto.RouteSyncPreview{}, apperror.New(apperror.KindValidation, "exactly one of route_id or orphan_route_name is required")
	}
	project, err := s.projectForMember(ctx, projectId, userId)
	if err != nil {
		return routedto.RouteSyncPreview{}, err
	}
	ctx = operation.WithLogAttrs(ctx, slog.String("project_code", project.Code))
	unlock, err := s.lockSyncGateway(ctx, projectId)
	if err != nil {
		return routedto.RouteSyncPreview{}, err
	}
	defer unlock()
	ctx, closeSession, err := s.routePublisher.OpenSession(ctx, projectId)
	if err != nil {
		return routedto.RouteSyncPreview{}, err
	}
	defer closeSession()
	plan, err := s.loadSyncState(ctx, userId, projectId, routedto.RouteSyncPreviewInput{RouteId: routeId, OrphanRouteName: orphanName})
	if err != nil {
		return routedto.RouteSyncPreview{}, err
	}
	return previewSyncPlan(plan), nil
}

// ConfirmRouteSync verifies and applies a reviewed single-route publication or orphan withdrawal.
func (s Service) ConfirmRouteSync(ctx context.Context, userId string, projectId string, input routedto.RouteSyncConfirmInput) (routedto.RouteSyncConfirmResult, error) {
	result := routedto.RouteSyncConfirmResult{Code: "route_sync_completed"}
	routeId := strings.TrimSpace(input.RouteId)
	if routeId == "" || strings.TrimSpace(input.BusinessHash) == "" || input.PublicationHash == "" {
		return result, apperror.New(apperror.KindValidation, "route_id, business_hash and publication_hash are required")
	}
	project, err := s.projectForMember(ctx, projectId, userId)
	if err != nil {
		return result, err
	}
	ctx = operation.WithLogAttrs(ctx, slog.String("project_code", project.Code))
	unlock, err := s.lockSyncGateway(ctx, projectId)
	if err != nil {
		return result, err
	}
	defer unlock()
	ctx, closeSession, err := s.routePublisher.OpenSession(ctx, projectId)
	if err != nil {
		return result, err
	}
	defer closeSession()
	plan, err := s.loadSyncState(ctx, userId, projectId, routedto.RouteSyncPreviewInput{RouteId: routeId})
	if err != nil {
		return result, err
	}
	preview := previewSyncPlan(plan)
	if preview.Item.BusinessHash != input.BusinessHash || preview.Item.PublicationHash != input.PublicationHash {
		return result, apperror.NewWithCode(
			apperror.KindConflict,
			routeSyncPreviewExpiredCode,
			"Route sync preview is out of date. Preview the current state again.",
		)
	}
	item := routedto.RouteSyncResult{
		RouteId: plan.route.Id, RouteName: plan.route.Name,
		FileCommit: "not_attempted", ConfigurationMatch: "unverified",
		CertificateVerification: "not_applicable", Recovery: "not_needed", Cleanup: "not_attempted",
	}
	if plan.route.Enabled && plan.route.HTTPSEnabled {
		item.CertificateVerification = "unverified"
	}
	if ctx.Err() != nil {
		item.Code = "route_sync_skipped"
		item.Error = "The request was canceled before this Route was processed"
		result.Code = "route_sync_incomplete"
		result.Result = item
		return result, nil
	}
	err = s.verifySyncRoute(ctx, projectId, plan)
	if err == nil {
		published, publishErr := s.publishSyncRoute(ctx, projectId, plan, input.ForceOverwrite)
		item.OperationId, item.FileCommit, item.ConfigurationMatch = published.OperationId, published.FileCommit, published.ConfigurationMatch
		item.CertificateVerification, item.Recovery, item.Cleanup = published.CertificateVerification, published.Recovery, published.Cleanup
		err = publishErr
	}
	if err == nil && !plan.deleted {
		if _, baseErr := s.route.UpdateRouteSyncBaseline(ctx, projectId, plan.route.Id, plan.route.UpdatedAt, model.RouteConfigHash(plan.route), time.Now().UTC()); baseErr != nil {
			err = apperror.Wrap(apperror.KindInternal, "Failed to update route sync baseline", baseErr)
		}
	}
	if err != nil {
		operation.Logger(ctx).ErrorContext(ctx, "Route sync item failed", "route_code", plan.route.Name, "operation_id", item.OperationId, "recovery", item.Recovery, "error", err)
		item.Code, item.Error = routeSyncPublishFailedCode, "Route file publication failed."
		if errors.Is(err, os.ErrPermission) {
			item.Code = routeSyncPermissionDeniedCode
			item.Error = "The target workspace rejected the file operation (permission denied)."
		} else if classified, ok := apperror.As(err); ok {
			if classified.Code != "" {
				item.Code = classified.Code
			}
			item.Error = classified.Message
		} else if errors.Is(err, context.DeadlineExceeded) {
			item.Code = "route_sync_publish_timeout"
			item.Error = "The Route file publication step timed out."
		}
		result.Code = "route_sync_incomplete"
	} else {
		item.Code = "route_sync_completed"
	}
	result.Result = item
	return result, nil
}

func (s Service) lockSyncGateway(ctx context.Context, projectId string) (unlock func(), resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "gateway_lock", s.syncTimeouts.GatewayLock)
	defer func() {
		resultErr = finish(resultErr)
		if errors.Is(resultErr, context.DeadlineExceeded) {
			resultErr = apperror.Wrap(apperror.KindUnavailable, "Timed out waiting for the Gateway synchronization lock", resultErr)
		}
	}()
	return s.LockGateway(ctx, projectId)
}

func (s Service) loadSyncState(ctx context.Context, userId string, projectId string, input routedto.RouteSyncPreviewInput) (plan syncPlan, resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "state_load", s.syncTimeouts.StateLoad)
	defer func() {
		resultErr = finish(resultErr)
		if errors.Is(resultErr, context.DeadlineExceeded) {
			resultErr = apperror.Wrap(apperror.KindUnavailable, "Timed out preparing the Route synchronization state", resultErr)
		}
	}()
	if projectId == "" {
		return syncPlan{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return syncPlan{}, err
	}
	gateway, err := s.resolveGatewayForRender(ctx, projectId)
	if err != nil {
		return syncPlan{}, err
	}
	plan, err = s.buildSyncPlan(ctx, projectId, input, *gateway)
	if err != nil {
		return syncPlan{}, err
	}
	if err := s.prepareSyncRoute(ctx, projectId, &plan); err != nil {
		return syncPlan{}, err
	}
	plan.dependencies, err = s.routePublisher.ValidateGateway(ctx, projectId, *gateway, []model.Route{plan.route})
	if err != nil {
		return syncPlan{}, err
	}
	return plan, nil
}

func (s Service) prepareSyncRoute(ctx context.Context, projectId string, plan *syncPlan) error {
	route := &plan.route
	if !route.Enabled {
		return nil
	}
	if route.Protocol != routeProtocolTCP {
		if err := s.validateRoute(ctx, projectId, route, route.Id, true); err != nil {
			return err
		}
		return s.validateRouteCertificateConfiguration(ctx, *route)
	}
	if route.ListenPort == nil || *route.ListenPort < 1 || *route.ListenPort > 65535 || route.ServiceId == nil || route.ComponentName == nil || route.EndpointProtocol == nil || route.EndpointContainerPort == nil {
		return apperror.New(apperror.KindValidation, "Invalid TCP route fields")
	}
	if reservedTCPRoutePort(*route.ListenPort) {
		return apperror.New(apperror.KindValidation, fmt.Sprintf("TCP listen port %d is reserved by Gateway", *route.ListenPort))
	}
	if err := s.resolveManagedRouteTarget(ctx, projectId, route); err != nil {
		return err
	}
	return s.ensureTCPListenerAvailable(ctx, *route, route.Id)
}
