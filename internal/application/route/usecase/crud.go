package routesvc

import (
	"context"
	"errors"
	"strings"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// CreateRoute creates a route and persists it.
func (s Service) CreateRoute(ctx context.Context, userId string, projectId string, input routedto.RouteCreateInput) (model.RouteView, error) {
	if projectId == "" {
		return model.RouteView{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.RouteView{}, err
	}
	route, generatedMkcert, gateway, err := s.routeFromCreateInput(ctx, projectId, input)
	if err != nil {
		return model.RouteView{}, err
	}
	if generatedMkcert {
		if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
			return model.RouteView{}, err
		}
	}
	route.Id = idutil.NewId()
	route.ProjectId = &projectId
	if err := s.route.CreateRoute(ctx, route); err != nil {
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to create route", err)
	}
	created, err := s.route.RouteView(ctx, projectId, route.Id)
	if err != nil {
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return s.enrichRouteView(ctx, projectId, created, gateway)
}

// CreateRouteFromDefinition persists a complete Route configuration without
// publishing it. The imported route's enabled state is retained.
func (s Service) CreateRouteFromDefinition(ctx context.Context, userId string, projectId string, input routedto.RouteDefinitionInput) (model.Route, error) {
	if projectId == "" {
		return model.Route{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Route{}, err
	}
	route := cloneRouteDefinition(input.Route)
	route.Id = idutil.NewId()
	route.ProjectId = &projectId
	if route.Protocol == routeProtocolHTTP && route.PathPrefix == "" {
		route.PathPrefix = "/"
	}
	if err := s.validateRoute(ctx, projectId, &route, "", false); err != nil {
		return model.Route{}, err
	}
	if err := s.validateRouteCertificateConfiguration(ctx, route); err != nil {
		return model.Route{}, err
	}
	if err := s.route.CreateRoute(ctx, route); err != nil {
		return model.Route{}, apperror.Wrap(apperror.KindInternal, "Failed to create route", err)
	}
	created, err := s.route.Route(ctx, projectId, route.Id)
	if err != nil {
		return model.Route{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return created, nil
}

// RouteForUser loads a route visible to the current user.
func (s Service) RouteForUser(ctx context.Context, userId, projectId, routeId string) (model.RouteView, error) {
	if projectId == "" {
		return model.RouteView{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.RouteView{}, err
	}
	route, err := s.route.RouteView(ctx, projectId, routeId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.RouteView{}, apperror.New(apperror.KindNotFound, "Route "+routeId+" not found")
		}
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return s.enrichRouteView(ctx, projectId, route, nil)
}

// UpdateRoute updates the business route record and unified HTTPS settings.
// Traefik is updated by the explicit sync flow.
func (s Service) UpdateRoute(ctx context.Context, userId, projectId, routeId string, input routedto.RouteUpdateInput) (model.RouteView, error) {
	original, err := s.loadRouteForUser(ctx, userId, projectId, routeId)
	if err != nil {
		return model.RouteView{}, err
	}
	route := original
	if input.Name != nil {
		route.Name = strings.TrimSpace(*input.Name)
	}
	if input.Protocol != nil {
		route.Protocol = strings.TrimSpace(*input.Protocol)
		switch route.Protocol {
		case routeProtocolHTTP:
			route.ListenPort, route.ServiceId, route.ComponentName, route.EndpointProtocol, route.EndpointContainerPort = nil, nil, nil, nil, nil
		case routeProtocolTCP:
			route.PathPrefix, route.TargetUrl = "", ""
			route.HTTPSEnabled, route.CertPEM, route.CertKey, route.CertType, route.AcmeChallenge = false, nil, nil, certTypeManual, acmeChallengeHTTP
		}
	}
	if input.Domain != nil {
		route.Domain = strings.TrimSpace(*input.Domain)
	}
	if input.PathPrefix != nil {
		route.PathPrefix = strings.TrimSpace(*input.PathPrefix)
	}
	if input.StripPrefix != nil {
		route.StripPrefix = *input.StripPrefix
	}
	if input.TargetUrl != nil {
		route.TargetUrl = strings.TrimSpace(*input.TargetUrl)
	}
	if input.Enabled != nil {
		route.Enabled = *input.Enabled
	}
	if input.ListenPort != nil {
		route.ListenPort = input.ListenPort
	}
	if input.ServiceId != nil {
		route.ServiceId = optionalString(*input.ServiceId)
	}
	if input.ComponentName != nil {
		route.ComponentName = optionalString(*input.ComponentName)
	}
	if input.EndpointProtocol != nil {
		route.EndpointProtocol = optionalString(*input.EndpointProtocol)
		if route.EndpointProtocol == nil {
			route.EndpointContainerPort = nil
		}
	}
	if input.EndpointContainerPort != nil {
		route.EndpointContainerPort = input.EndpointContainerPort
	}
	if route.Protocol == routeProtocolHTTP && route.PathPrefix == "" {
		route.PathPrefix = "/"
	}
	if err := s.validateRoute(ctx, projectId, &route, route.Id, true); err != nil {
		return model.RouteView{}, err
	}
	generatedMkcert, gateway, err := s.configureRouteHTTPS(ctx, &route, true, routeHTTPSMode(original), original.Domain, input.HTTPSMode, input.PEMContent, input.RegenerateCert)
	if err != nil {
		return model.RouteView{}, err
	}
	if generatedMkcert {
		if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
			return model.RouteView{}, err
		}
		saved, err := s.route.UpdateRouteIfUnchanged(ctx, projectId, route, original.Domain, original.Revision)
		if err != nil {
			return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to update route", err)
		}
		if !saved {
			return model.RouteView{}, apperror.New(apperror.KindConflict, "Route changed while generating the certificate; retry")
		}
	} else {
		if err := s.route.UpdateRoute(ctx, projectId, route); err != nil {
			return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to update route", err)
		}
	}
	updated, err := s.route.RouteView(ctx, projectId, route.Id)
	if err != nil {
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return s.enrichRouteView(ctx, projectId, updated, gateway)
}

// DeleteRoute removes a route after confirming it is disabled.
func (s Service) DeleteRoute(ctx context.Context, userId, projectId, routeId string) error {
	route, err := s.loadRouteForUser(ctx, userId, projectId, routeId)
	if err != nil {
		return err
	}
	if route.Enabled {
		return apperror.New(apperror.KindValidation, "Cannot delete enabled route. Please disable it first.")
	}
	return s.removeRoute(ctx, projectId, route.Id)
}

// RemoveRoute removes saved ingress configuration without publishing Traefik
// state. It is used by workflows that replace an entire configuration.
func (s Service) RemoveRoute(ctx context.Context, userId, projectId, routeId string) error {
	route, err := s.loadRouteForUser(ctx, userId, projectId, routeId)
	if err != nil {
		return err
	}
	return s.removeRoute(ctx, projectId, route.Id)
}

func (s Service) removeRoute(ctx context.Context, projectId, routeId string) error {
	if err := s.route.DeleteRoute(ctx, projectId, routeId); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.Wrap(apperror.KindConflict, "Cannot delete route because it is still referenced by other resources", err)
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete route", err)
	}
	return nil
}

// EnableRoute marks a route enabled in business data. Traefik is updated by
// the explicit sync flow.
func (s Service) EnableRoute(ctx context.Context, userId, projectId, routeId string) (model.RouteView, error) {
	return s.setRouteEnabled(ctx, userId, projectId, routeId, true)
}

// DisableRoute marks a route disabled in business data. Traefik is updated by
// the explicit sync flow.
func (s Service) DisableRoute(ctx context.Context, userId, projectId, routeId string) (model.RouteView, error) {
	return s.setRouteEnabled(ctx, userId, projectId, routeId, false)
}

func (s Service) setRouteEnabled(ctx context.Context, userId, projectId, routeId string, enabled bool) (model.RouteView, error) {
	route, err := s.loadRouteForUser(ctx, userId, projectId, routeId)
	if err != nil {
		return model.RouteView{}, err
	}
	route.Enabled = enabled
	if enabled {
		if err := s.validateRoute(ctx, projectId, &route, route.Id, true); err != nil {
			return model.RouteView{}, err
		}
	}
	if err := s.route.UpdateRoute(ctx, projectId, route); err != nil {
		action := "disable"
		if enabled {
			action = "enable"
		}
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to "+action+" route", err)
	}
	updated, err := s.route.RouteView(ctx, projectId, route.Id)
	if err != nil {
		return model.RouteView{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return s.enrichRouteView(ctx, projectId, updated, nil)
}

func (s Service) loadRouteForUser(ctx context.Context, userId, projectId, routeId string) (model.Route, error) {
	if projectId == "" {
		return model.Route{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Route{}, err
	}
	route, err := s.route.Route(ctx, projectId, routeId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Route{}, apperror.New(apperror.KindNotFound, "Route "+routeId+" not found")
		}
		return model.Route{}, apperror.Wrap(apperror.KindInternal, "Failed to load route", err)
	}
	return route, nil
}

func cloneRouteDefinition(input model.Route) model.Route {
	copy := input
	copy.ProjectId = nil
	copy.ListenPort = cloneInt(input.ListenPort)
	copy.ServiceId = cloneString(input.ServiceId)
	copy.ComponentName = cloneString(input.ComponentName)
	copy.EndpointProtocol = cloneString(input.EndpointProtocol)
	copy.EndpointContainerPort = cloneInt(input.EndpointContainerPort)
	copy.CertPEM = cloneString(input.CertPEM)
	copy.CertKey = cloneString(input.CertKey)
	copy.SyncedConfigHash = ""
	copy.Revision = 0
	copy.SyncedAt = nil
	return copy
}

func cloneString(input *string) *string {
	if input == nil {
		return nil
	}
	copy := *input
	return &copy
}

func cloneInt(input *int) *int {
	if input == nil {
		return nil
	}
	copy := *input
	return &copy
}
