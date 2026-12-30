package traefik

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"sort"
	"strings"
	"sync"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// API and worker use separate managers in the same process.
var gatewayPublicationLocks sync.Map

func (m *RouteManager) LockGateway(ctx context.Context, projectId string) (func(), error) {
	value, _ := gatewayPublicationLocks.LoadOrStore(projectId, make(chan struct{}, 1))
	lock := value.(chan struct{})
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func certificateRevision(route model.Route) string {
	if !routeHasStoredCertificate(route) {
		return ""
	}
	return digest([]byte(*route.CertPEM + "\x00" + *route.CertKey))
}

func publicationFingerprint(publication routeport.Publication) string {
	data, _ := json.Marshal(publication)
	return digest(data)
}

func validPublicationId(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	for _, char := range id {
		allowed := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-'
		if !allowed {
			return false
		}
	}
	return true
}

func (m *RouteManager) publicationWorkspace(ctx context.Context, projectId string, gateway model.GatewayConfig) (environmentport.Target, deploymentport.WorkspaceFiles, string, error) {
	target, err := m.resolveTarget(ctx, projectId)
	if err != nil {
		return target, nil, "", err
	}
	files, ok := m.runtime.(deploymentport.WorkspaceFiles)
	if !ok {
		return target, nil, "", errors.New("target workspace file operations are not configured")
	}
	if gateway.RuntimeDirectory == "" {
		return target, nil, "", apperror.New(apperror.KindConflict, "Gateway runtime directory is unavailable for this Environment. Deploy Gateway again.")
	}
	base, err := m.runtime.ResolveDirectory(ctx, target, gatewayLocation(gateway))
	target.FileScope = base
	base = strings.ReplaceAll(base, "\\", "/")
	if err == nil {
		if session := m.session(ctx); session != nil {
			if session.base != "" && (session.base != base || session.gatewayId != gateway.ApplicationId) {
				return target, nil, "", apperror.NewWithCode(apperror.KindConflict, "route_sync_preview_expired", "Gateway publication workspace changed. Preview again.")
			}
			session.base, session.gatewayId = base, gateway.ApplicationId
		}
	}
	return target, files, base, err
}

func (m *RouteManager) listPublicationRouteIds(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]string, error) {
	ctx, closeSession, err := m.ensureSession(ctx, projectId)
	if err != nil {
		return nil, err
	}
	defer closeSession()
	target, files, base, err := m.publicationWorkspace(ctx, projectId, gateway)
	if err != nil {
		return nil, err
	}
	names, err := files.ListFiles(ctx, target, path.Join(base, ".orbit", "route-publication"))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(names))
	for _, id := range names {
		if validPublicationId(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (m *RouteManager) InspectPublication(ctx context.Context, projectId string, gateway model.GatewayConfig, route model.Route) (item *routeport.Publication, resultErr error) {
	ctx, closeSession, err := m.ensureSession(ctx, projectId)
	if err != nil {
		return nil, err
	}
	defer closeSession()
	if route.Name != "" {
		ctx = operation.WithLogAttrs(ctx, slog.String("route_code", route.Name))
	}
	ctx, finish := operation.StartStage(ctx, "Route sync", "inspect_publication", m.timeouts.StateLoad)
	defer func() { resultErr = finish(resultErr) }()
	target, files, base, err := m.publicationWorkspace(ctx, projectId, gateway)
	if err != nil {
		return nil, err
	}
	item, err = readPublicationRecord(ctx, projectId, gateway, target, files, base, route, nil)
	if err != nil || item == nil {
		return item, err
	}
	if err := inspectPublication(ctx, target, files, base, item); err != nil {
		return nil, err
	}
	return item, nil
}

func readPublicationRecord(ctx context.Context, projectId string, gateway model.GatewayConfig, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, route model.Route, names map[string]bool) (item *routeport.Publication, resultErr error) {
	if !validPublicationId(route.Id) {
		return nil, errors.New("invalid Route publication identity")
	}
	attrs := []any{}
	if route.Name == "" {
		attrs = append(attrs, "record_path", path.Join(base, ".orbit", "route-publication", route.Id, "state.json"))
	} else {
		ctx = operation.WithLogAttrs(ctx, slog.String("route_code", route.Name))
	}
	ctx, finish := operation.StartStage(ctx, "Route sync", "read_publication_record", 0, attrs...)
	defer func() {
		if route.Name == "" && item != nil {
			resultErr = finish(resultErr, "route_code", item.Route.Name)
		} else {
			resultErr = finish(resultErr)
		}
	}()
	data, err := files.ReadFile(ctx, target, path.Join(base, ".orbit", "route-publication", route.Id, "state.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Route %s publication record: %w", route.Name, err)
	}
	var record routeport.Publication
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, apperror.WrapWithCode(apperror.KindConflict, "route_sync_publication_record_invalid", "Route publication record is invalid.", fmt.Errorf("decode Route %s publication record: %w", route.Id, err))
	}
	if names != nil {
		matched := false
		for _, name := range publicationOwnerNames(record) {
			matched = matched || names[name]
		}
		if !matched {
			return nil, nil
		}
	}
	// An ID without a business Route also comes from Project-wide discovery.
	// A valid record owned by another Project is outside that scope; do not
	// inspect its runtime files or include it as a deleted Route to withdraw.
	if route.Name == "" && record.Route.Id == route.Id && record.Route.ProjectId != nil && *record.Route.ProjectId != projectId && validPublicationId(record.Route.Name) {
		operation.Logger(ctx).InfoContext(ctx, "Route publication outside Project scope", "route_code", record.Route.Name, "publication_project_id", *record.Route.ProjectId)
		return nil, nil
	}
	if record.Route.Id != route.Id || record.Route.ProjectId == nil || *record.Route.ProjectId != projectId || record.GatewayApplicationId != gateway.ApplicationId || !validPublicationId(record.Route.Name) {
		recordProjectId := ""
		if record.Route.ProjectId != nil {
			recordProjectId = *record.Route.ProjectId
		}
		cause := fmt.Errorf("publication ownership: Route=%q Project=%q Gateway=%q; expected Route=%q Project=%q Gateway=%q", record.Route.Id, recordProjectId, record.GatewayApplicationId, route.Id, projectId, gateway.ApplicationId)
		return nil, apperror.WrapWithCode(apperror.KindConflict, "route_sync_publication_ownership_conflict", "Route publication record does not belong to the current Project or Gateway.", cause)
	}
	if record.Previous != nil && record.Previous.Route.Id != route.Id {
		return nil, apperror.WrapWithCode(apperror.KindConflict, "route_sync_publication_ownership_conflict", "Previous Route publication ownership does not match.", fmt.Errorf("previous publication Route=%q; expected Route=%q", record.Previous.Route.Id, route.Id))
	}
	return &record, nil
}

func inspectPublication(ctx context.Context, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, item *routeport.Publication) error {
	if err := inspectPublicationFile(ctx, target, files, base, item); err != nil {
		return err
	}
	if item.Phase == "pending" && item.Previous != nil {
		previous := *item.Previous
		item.Previous = &previous
		return inspectPublicationFile(ctx, target, files, base, item.Previous)
	}
	return nil
}

func (m *RouteManager) savePublication(ctx context.Context, target environmentport.Target, base string, item routeport.Publication) error {
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	name := path.Join(base, ".orbit", "route-publication", item.Route.Id, "state.json")
	return m.runtime.SyncFiles(ctx, target, path.Dir(name), []deploymentport.WorkspaceFile{{Path: name, Content: data, Mode: 0o600}}, "")
}

func (m *RouteManager) restoreRecord(ctx context.Context, target environmentport.Target, base string, previous *routeport.Publication, candidate routeport.Publication, cause error) error {
	if previous != nil {
		return errors.Join(cause, m.savePublication(ctx, target, base, *previous))
	}
	candidate.Route.Enabled = false
	candidate.Fingerprint = ""
	candidate.ActualFingerprint = ""
	candidate.Phase = "confirmed"
	candidate.Previous = nil
	return errors.Join(cause, m.savePublication(ctx, target, base, candidate))
}

func (m *RouteManager) recoveryContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), m.timeouts.Recovery)
}

func gatewayLocation(gateway model.GatewayConfig) deploymentport.ServiceLocation {
	return deploymentport.ServiceLocation{Code: gateway.RuntimeServiceCode, Directory: gateway.RuntimeDirectory}
}
