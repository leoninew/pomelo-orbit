package routesvc

import (
	"context"
	"errors"

	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// A recreated Route owns its sync action, including withdrawal of a same-name
// publication whose business Route has been deleted.
func (s Service) planOrphanWithdrawal(ctx context.Context, projectId string, plan *syncPlan) error {
	if plan.publication != nil && plan.publication.Route.Enabled && plan.publication.Route.Name == plan.route.Name {
		return nil
	}
	owners, err := s.routePublisher.FindPublicationOwners(ctx, projectId, plan.gateway, []string{plan.route.Name})
	if err != nil {
		return err
	}
	for _, publication := range owners[plan.route.Name] {
		if publication.Route.Id == plan.route.Id {
			continue
		}
		_, err := s.route.Route(ctx, projectId, publication.Route.Id)
		if err == nil {
			continue // A live Route retains its files, including unsynced edits.
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
		if plan.withdrawal != nil {
			return apperror.NewWithCode(apperror.KindConflict, "route_sync_publication_ownership_conflict", "Multiple deleted Routes claim the same Route file.")
		}
		pub := publication
		plan.withdrawal = &pub
	}
	return nil
}

func (s Service) publishSyncRoute(ctx context.Context, projectId string, plan syncPlan, forceOverwrite bool) (routeport.PublicationResult, error) {
	route := plan.route
	result := routeport.PublicationResult{FileCommit: "not_applicable", ConfigurationMatch: "not_applicable", CertificateVerification: "not_applicable", Recovery: "not_needed", Cleanup: "not_applicable"}
	if plan.withdrawal != nil {
		withdrawal := plan.withdrawal.Route
		withdrawal.Enabled = false
		var err error
		result, err = s.routePublisher.PublishRoute(ctx, projectId, plan.gateway, withdrawal, hashSyncValue(*plan.withdrawal), forceOverwrite)
		if err != nil {
			return result, err
		}
	}
	fingerprint := ""
	if plan.publication != nil {
		fingerprint = hashSyncValue(*plan.publication)
	}
	if !route.Enabled && fingerprint == "" {
		return result, nil
	}
	return s.routePublisher.PublishRoute(ctx, projectId, plan.gateway, route, fingerprint, forceOverwrite)
}
