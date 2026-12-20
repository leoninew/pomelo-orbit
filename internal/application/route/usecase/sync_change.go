package routesvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type syncPlan struct {
	route        model.Route
	original     model.Route
	deleted      bool
	publication  *routeport.Publication
	withdrawal   *routeport.Publication
	gateway      model.GatewayConfig
	dependencies string
}

func (s Service) buildSyncPlan(ctx context.Context, projectId string, input routedto.RouteSyncPreviewInput, gateway model.GatewayConfig) (syncPlan, error) {
	plan := syncPlan{gateway: gateway}
	if input.OrphanRouteName != "" {
		return s.buildOrphanSyncPlan(ctx, projectId, input.OrphanRouteName, gateway)
	}
	original, err := s.route.Route(ctx, projectId, input.RouteId)
	deleted := errors.Is(err, repository.ErrNotFound)
	if deleted {
		original = model.Route{Id: input.RouteId}
	} else if err != nil {
		return plan, err
	}
	published, err := s.routePublisher.InspectPublication(ctx, projectId, gateway, original)
	if err != nil {
		return plan, err
	}
	plan.publication = published
	if deleted {
		if published == nil {
			return plan, apperror.New(apperror.KindNotFound, "Route not found")
		}
		original = published.Route
		original.Enabled = false
		plan.deleted = true
	}
	plan.original = original
	plan.route = original
	if !plan.deleted {
		if err := s.planOrphanWithdrawal(ctx, projectId, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func (s Service) buildOrphanSyncPlan(ctx context.Context, projectId string, orphanName string, gateway model.GatewayConfig) (syncPlan, error) {
	plan := syncPlan{gateway: gateway}
	if !validRouteCode(orphanName) {
		return plan, apperror.New(apperror.KindValidation, "Invalid route code")
	}
	routes, err := s.route.ListAllRoutes(ctx, projectId)
	if err != nil {
		return plan, apperror.Wrap(apperror.KindInternal, "Failed to list routes", err)
	}
	liveRouteIds := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		if route.Name == orphanName {
			return plan, apperror.New(apperror.KindConflict, "A live Route with this name already exists. Sync that Route instead.")
		}
		liveRouteIds[route.Id] = struct{}{}
	}
	owners, err := s.routePublisher.FindPublicationOwners(ctx, projectId, gateway, []string{orphanName})
	if err != nil {
		return plan, err
	}
	var hasLiveOwner bool
	var deletedOwners []routeport.Publication
	for _, pub := range owners[orphanName] {
		if _, exists := liveRouteIds[pub.Route.Id]; exists {
			hasLiveOwner = true
			continue
		}
		deletedOwners = append(deletedOwners, pub)
	}
	if len(deletedOwners) > 1 {
		return plan, apperror.NewWithCode(apperror.KindConflict, "route_sync_publication_ownership_conflict", "Multiple deleted Routes claim the same Route file.")
	}
	if hasLiveOwner {
		return plan, apperror.NewWithCode(apperror.KindConflict, "route_sync_orphan_owned_by_live_route", "This gateway file is still owned by an existing Route in Orbit. Sync that Route instead.")
	}
	if len(deletedOwners) == 0 {
		return plan, apperror.NewWithCode(apperror.KindConflict, "route_sync_orphan_unmanaged", "This orphan route file is not registered in Orbit publication records and cannot be withdrawn automatically.")
	}
	pub := deletedOwners[0]
	original := pub.Route
	original.Enabled = false
	plan.original = original
	plan.route = original
	plan.deleted = true
	plan.publication = &pub
	return plan, nil
}

func isPublicationExternallyChanged(pub *routeport.Publication) bool {
	return pub != nil && pub.Phase != "pending" && pub.ActualFingerprint != "" && pub.ActualFingerprint != pub.Fingerprint
}

func previewSyncPlan(plan syncPlan) routedto.RouteSyncPreview {
	route := plan.route
	action := "publish"
	if !route.Enabled {
		action = "withdraw"
		if plan.publication == nil && plan.withdrawal == nil {
			action = "skip"
		}
	}
	businessHash, publicationHash := syncPlanHashes(plan)
	item := routedto.RouteSyncPlanItem{
		RouteId:             route.Id,
		RouteName:           route.Name,
		Action:              action,
		Rule:                plannedRouteRule(route),
		BusinessHash:        businessHash,
		PublicationHash:     publicationHash,
		ExternalFileChanged: isPublicationExternallyChanged(plan.publication) || isPublicationExternallyChanged(plan.withdrawal),
	}
	if route.Enabled && route.HTTPSEnabled {
		item.CertType = route.CertType
		item.AcmeChallenge = route.AcmeChallenge
	}
	return routedto.RouteSyncPreview{Item: item}
}

func syncPlanHashes(plan syncPlan) (string, string) {
	businessHash := hashSyncValue(struct {
		Route    model.Route
		Original model.Route
		Gateway  model.GatewayConfig
		Id       string
	}{plan.route, plan.original, plan.gateway, plan.route.Id})
	files := make([]routeport.Publication, 0, 2)
	if plan.publication != nil {
		files = append(files, *plan.publication)
	}
	if plan.withdrawal != nil {
		files = append(files, *plan.withdrawal)
	}
	publicationHash := hashSyncValue(struct {
		Files                 []routeport.Publication
		Dependencies          string
		RuntimeDirectory      string
		RuntimeTargetRevision int64
	}{files, plan.dependencies, plan.gateway.RuntimeDirectory, plan.gateway.RuntimeTargetRevision})
	return businessHash, publicationHash
}

func plannedRouteRule(route model.Route) *routedto.RouteSyncRule {
	if route.Protocol == routeProtocolTCP {
		match := ""
		if route.ListenPort != nil {
			match = fmt.Sprintf(":%d", *route.ListenPort)
		}
		return &routedto.RouteSyncRule{Protocol: routeProtocolTCP, Match: match, Target: net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))}
	}
	protocol := routeProtocolHTTP
	if route.HTTPSEnabled {
		protocol = "https"
	}
	match := model.HTTPRouteMatchRule(route.Domain, route.PathPrefix)
	if route.StripPrefix {
		match += " [stripPrefix]"
	}
	target := route.TargetUrl
	if route.TargetAddress != "" && route.TargetPort > 0 {
		target = "http://" + net.JoinHostPort(route.TargetAddress, strconv.Itoa(route.TargetPort))
	}
	return &routedto.RouteSyncRule{Protocol: protocol, Match: match, Target: target}
}

func hashSyncValue(value any) string {
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func (s Service) verifySyncRoute(ctx context.Context, projectId string, plan syncPlan) error {
	if plan.withdrawal != nil {
		_, err := s.route.Route(ctx, projectId, plan.withdrawal.Route.Id)
		if err == nil {
			return apperror.NewWithCode(apperror.KindConflict, routeSyncPreviewExpiredCode, "Route publication owner changed after preview. Preview again.")
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
	}
	current, err := s.route.Route(ctx, projectId, plan.original.Id)
	if errors.Is(err, repository.ErrNotFound) && plan.deleted && !plan.original.Enabled {
		return nil
	}
	if err != nil {
		return err
	}
	if hashSyncValue(current) != hashSyncValue(plan.original) {
		return apperror.NewWithCode(apperror.KindConflict, routeSyncPreviewExpiredCode, "Route changed after preview. Preview again.")
	}
	return nil
}
