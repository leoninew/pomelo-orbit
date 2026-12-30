package traefik

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"os"
	"path"
	"strconv"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"gopkg.in/yaml.v3"
)

func (m *RouteManager) PublishRoute(ctx context.Context, projectId string, gateway model.GatewayConfig, route model.Route, expectedFingerprint string, forceOverwrite bool) (result routeport.PublicationResult, resultErr error) {
	result = routeport.PublicationResult{OperationId: idutil.NewId(), FileCommit: "not_attempted", ConfigurationMatch: "unverified", CertificateVerification: "not_applicable", Recovery: "not_needed", Cleanup: "not_attempted"}
	if route.HTTPSEnabled && route.Enabled {
		result.CertificateVerification = "unverified"
	}
	if !validPublicationId(route.Id) || !validPublicationId(route.Name) {
		return result, errors.New("invalid Route publication identity")
	}
	ctx, closeSession, err := m.ensureSession(ctx, projectId)
	if err != nil {
		return result, err
	}
	defer closeSession()
	ctx = operation.WithLogAttrs(ctx, slog.String("route_code", route.Name))
	target, files, base, err := m.publicationWorkspace(ctx, projectId, gateway)
	if err != nil {
		return result, err
	}
	checkCtx, finishCheck := operation.StartStage(ctx, "Route sync", "verify_publication", m.timeouts.StateLoad, "operation_id", result.OperationId)
	previous, err := readPublicationRecord(checkCtx, projectId, gateway, target, files, base, route, nil)
	if err == nil && previous != nil {
		err = inspectPublication(checkCtx, target, files, base, previous)
	}
	err = finishCheck(err)
	if err != nil {
		return result, err
	}
	actual := ""
	if previous != nil {
		actual = publicationFingerprint(*previous)
	}
	if actual != expectedFingerprint {
		return result, apperror.NewWithCode(apperror.KindConflict, "route_sync_preview_expired", "Route publication changed. Preview again.")
	}
	if !forceOverwrite && previous != nil && previous.ActualFingerprint != "" && previous.ActualFingerprint != previous.Fingerprint && previous.Phase != "pending" {
		return result, apperror.NewWithCode(apperror.KindConflict, "route_sync_file_changed", "The managed Route file was modified.")
	}
	pendingVerified := false
	if previous != nil && previous.Phase == "pending" {
		recoveryCtx, stopRecovery := m.recoveryContext(ctx)
		recoveryCtx, finishRecovery := operation.StartStage(recoveryCtx, "Route sync", "pending_recovery", 0, "operation_id", result.OperationId, "timeout_ms", m.timeouts.Recovery.Milliseconds())
		previous, err = m.reconcilePending(recoveryCtx, projectId, gateway, target, files, base, *previous)
		err = finishRecovery(err)
		stopRecovery()
		if err != nil {
			result.Recovery = "failed"
			if _, classified := apperror.As(err); !classified {
				err = apperror.WrapWithCode(apperror.KindInternal, "route_sync_pending_recovery_failed", "The previous interrupted Route publication could not be confirmed or recovered", err)
			}
			return result, err
		}
		result.Recovery = "restored"
		pendingVerified = true
	}
	requestCtx := ctx
	ctx, finishFile := operation.StartStage(ctx, "Route sync", "file_publication", m.timeouts.FilePublication, "operation_id", result.OperationId)
	fileFinished := false
	completeFile := func(err error) error {
		fileFinished = true
		return finishFile(err)
	}
	defer func() {
		if !fileFinished {
			resultErr = completeFile(resultErr)
		}
	}()
	active := routeConfigurationPath(base, route)
	if route.Enabled && (previous == nil || !previous.Route.Enabled || previous.Route.Name != route.Name) {
		_, readErr := files.ReadFile(ctx, target, active)
		if readErr == nil {
			return result, apperror.New(apperror.KindConflict, "The Route file is not registered as managed")
		}
		if !os.IsNotExist(readErr) {
			return result, readErr
		}
	}
	var oldBody []byte
	var oldErr error
	if previous != nil && previous.Route.Enabled {
		oldBody, oldErr = files.ReadFile(ctx, target, routeConfigurationPath(base, previous.Route))
		if oldErr != nil && !os.IsNotExist(oldErr) {
			return result, oldErr
		}
		if oldErr == nil && !forceOverwrite && digest(oldBody) != previous.Fingerprint {
			return result, apperror.NewWithCode(apperror.KindConflict, "route_sync_file_changed", "The managed Route file was modified.")
		}
	}
	certificateFingerprint := ""
	if route.Enabled && routeHasStoredCertificate(route) {
		pair, err := tls.X509KeyPair([]byte(*route.CertPEM), []byte(*route.CertKey))
		if err != nil {
			return result, apperror.New(apperror.KindValidation, "Route certificate and private key do not form a valid pair")
		}
		certificateFingerprint = digest(pair.Certificate[0])
	}
	var body []byte
	if route.Enabled {
		body, err = yaml.Marshal(buildRouteSnapshot([]model.Route{route}))
		if err != nil {
			return result, err
		}
	}
	cleanRoute := route
	cleanRoute.CertPEM, cleanRoute.CertKey = nil, nil
	if !route.Enabled && previous != nil {
		cleanRoute.Name = previous.Route.Name
	}
	item := routeport.Publication{Route: cleanRoute, CertificateRevision: certificateRevision(route), OperationId: result.OperationId, Phase: "pending", Previous: previous, TargetRevision: target.Environment.Id + ":" + strconv.FormatInt(target.Environment.TargetRevision, 10), GatewayApplicationId: gateway.ApplicationId}
	if previous != nil {
		copy := *previous
		copy.Previous = nil
		if previous.Route.Enabled && oldErr == nil {
			item.PreviousFingerprint = digest(oldBody)
			copy.Fingerprint = item.PreviousFingerprint
		} else {
			item.PreviousFingerprint = ""
		}
		item.Previous = &copy
	}
	if route.Enabled {
		item.Fingerprint = digest(body)
	}
	item.CertificateFingerprint = certificateFingerprint
	if !forceOverwrite && previous != nil && publicationUnchanged(*previous, item) {
		if err := completeFile(nil); err != nil {
			return result, err
		}
		result.FileCommit = "unchanged"
		if !pendingVerified {
			matched, err := m.checkConfiguration(requestCtx, projectId, gateway, body, previous.Route.Protocol)
			if err == nil && !matched {
				err = m.loadFileConfiguration(requestCtx, projectId, gateway, target, body)
			}
			if err != nil {
				return result, err
			}
		}
		result.ConfigurationMatch = "matched"
		result.Cleanup = "not_applicable"
		return result, nil
	}
	backup := path.Join(base, ".orbit", "route-publication", route.Id, "previous.yaml")
	if previousFileAvailable(item) {
		if err := m.runtime.SyncFiles(ctx, target, path.Dir(backup), []deploymentport.WorkspaceFile{{Path: backup, Content: oldBody, Mode: 0o600}}, ""); err != nil {
			return result, err
		}
	}
	if err := m.savePublication(ctx, target, base, item); err != nil {
		return result, err
	}
	if route.Enabled && routeHasStoredCertificate(route) {
		if err := m.ensureCertificateVersion(ctx, target, files, base, route); err != nil {
			err = completeFile(err)
			result.Recovery = "restored"
			recoveryCtx, stopRecovery := m.recoveryContext(requestCtx)
			defer stopRecovery()
			recoveryCtx, finishRecovery := operation.StartStage(recoveryCtx, "Route sync", "recovery", 0, "operation_id", result.OperationId, "timeout_ms", m.timeouts.Recovery.Milliseconds())
			restoreErr := m.restoreRecord(recoveryCtx, target, base, previous, item, nil)
			restoreErr = finishRecovery(restoreErr)
			if restoreErr != nil {
				result.Recovery = "failed"
			}
			return result, errors.Join(err, restoreErr)
		}
	}
	err = m.commitPublicationFiles(ctx, target, files, base, item, body)
	err = completeFile(err)
	ctx = requestCtx
	if err == nil {
		result.FileCommit = "committed"
		err = m.loadFileConfiguration(ctx, projectId, gateway, target, body, retiredRouteResources(item)...)
	}
	if err != nil {
		result.ConfigurationMatch = "unverified"
		if classified, ok := apperror.As(err); ok && classified.Code == "route_sync_configuration_mismatch" {
			result.ConfigurationMatch = "mismatched"
		}
		result.Recovery = "failed"
		recoveryCtx, stopRecovery := m.recoveryContext(ctx)
		defer stopRecovery()
		recoveryCtx, finishRecovery := operation.StartStage(recoveryCtx, "Route sync", "recovery", 0, "operation_id", result.OperationId, "timeout_ms", m.timeouts.Recovery.Milliseconds())
		restoreErr := m.rollbackPublication(recoveryCtx, projectId, gateway, target, files, base, item, oldBody)
		restoreErr = finishRecovery(restoreErr)
		if restoreErr == nil {
			result.Recovery = "restored"
			result.FileCommit = "restored"
		}
		return result, errors.Join(err, restoreErr)
	}
	result.ConfigurationMatch = "matched"
	item.Phase = "confirmed"
	item.ActualFingerprint = item.Fingerprint
	if route.Enabled {
		item.ActualCertificateRevision = item.CertificateRevision
	}
	ctx, finish := operation.StartStage(ctx, "Route sync", "finalize_publication", m.timeouts.FilePublication, "operation_id", result.OperationId)
	defer func() { resultErr = finish(resultErr) }()
	if err := m.savePublication(ctx, target, base, item); err != nil {
		return result, err
	}
	result.Cleanup = "completed"
	if err := m.cleanupCertificateVersions(ctx, target, files, base, item); err != nil {
		result.Cleanup = "failed"
		return result, err
	}
	return result, nil
}

// Pending records are resolved from persisted files, never from editable Route data.
func (m *RouteManager) reconcilePending(ctx context.Context, projectId string, gateway model.GatewayConfig, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, item routeport.Publication) (*routeport.Publication, error) {
	if err := validatePublicationFiles(ctx, target, files, base, item); err != nil {
		return nil, err
	}
	matched, err := publicationFilesMatch(ctx, target, files, base, item)
	if err != nil {
		return nil, err
	}
	if matched && (!item.Route.Enabled || item.ActualCertificateRevision == item.CertificateRevision) {
		var body []byte
		var err error
		if item.Route.Enabled {
			body, err = files.ReadFile(ctx, target, routeConfigurationPath(base, item.Route))
		}
		if err == nil && m.loadFileConfiguration(ctx, projectId, gateway, target, body, retiredRouteResources(item)...) == nil {
			item.Phase = "confirmed"
			item.ActualFingerprint = item.Fingerprint
			if err := m.savePublication(ctx, target, base, item); err != nil {
				return nil, err
			}
			return &item, nil
		}
	}
	var body []byte
	if previousFileAvailable(item) {
		if item.Previous.CertificateRevision != "" {
			revision, err := readCertificateRevision(ctx, target, files, base, *item.Previous)
			if err != nil {
				return nil, err
			}
			if revision != item.Previous.CertificateRevision {
				return nil, apperror.NewWithCode(apperror.KindConflict, "route_sync_certificate_changed", "Previous Route certificate files are missing or modified. Recovery material was preserved.")
			}
		}
		var err error
		body, err = files.ReadFile(ctx, target, path.Join(base, ".orbit", "route-publication", item.Route.Id, "previous.yaml"))
		if err != nil {
			return nil, err
		}
		if digest(body) != item.PreviousFingerprint {
			return nil, errors.New("previous Route recovery file does not match its publication record")
		}
	}
	if err := m.rollbackPublication(ctx, projectId, gateway, target, files, base, item, body); err != nil {
		return nil, err
	}
	if item.Previous != nil {
		item.Previous.ActualFingerprint = item.PreviousFingerprint
		return item.Previous, nil
	}
	item.Route.Enabled = false
	item.Fingerprint = ""
	item.ActualFingerprint = ""
	item.Phase = "confirmed"
	item.Previous = nil
	return &item, nil
}
