package routesvc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	project              repository.ProjectReader
	application          repository.ApplicationStore
	service              repository.ServiceStore
	route                repository.RouteStore
	gateway              repository.GatewayStore
	dnsConfig            routeport.DNSConfigReader
	routePublisher       routeport.RouteConfigPublisher
	certificateGenerator routeport.RouteCertificateGenerator
	traefikRouterClient  routeport.TraefikRouterClient
	syncTimeouts         routeport.SyncTimeouts
}

func New(
	project repository.ProjectReader,
	application repository.ApplicationStore,
	service repository.ServiceStore,
	route repository.RouteStore,
	gateway repository.GatewayStore,
	routePublisher routeport.RouteConfigPublisher,
	certificateGenerator routeport.RouteCertificateGenerator,
	traefikRouterClient routeport.TraefikRouterClient,
	syncTimeouts routeport.SyncTimeouts,
) Service {
	return Service{
		project: project, application: application, service: service, route: route, gateway: gateway,
		routePublisher: routePublisher, certificateGenerator: certificateGenerator,
		traefikRouterClient: traefikRouterClient, syncTimeouts: syncTimeouts,
	}
}

// WithDNSConfigReader wires project-scoped DNS credentials for DNS-01 capability checks.
func (s Service) WithDNSConfigReader(reader routeport.DNSConfigReader) Service {
	s.dnsConfig = reader
	return s
}

func (s Service) hasProjectDNSToken(ctx context.Context, projectId string) (bool, error) {
	if s.dnsConfig == nil {
		return false, apperror.New(apperror.KindInternal, "route DNS config reader is not configured")
	}
	cfg, err := s.dnsConfig.DNSConfigByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return false, nil
		}
		return false, apperror.Wrap(apperror.KindInternal, "Failed to load project DNS configuration", err)
	}
	return strings.TrimSpace(cfg.ApiToken) != "", nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	_, err := s.projectForMember(ctx, projectId, userId)
	return err
}

func (s Service) projectForMember(ctx context.Context, projectId string, userId string) (model.Project, error) {
	return projectaccess.LoadForMember(ctx, s.project, projectId, userId)
}

func (s Service) resolveGatewayForRender(ctx context.Context, projectId string) (*model.GatewayConfig, error) {
	cfg, err := s.gateway.GatewayConfigByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.New(apperror.KindValidation, "no gateway provisioned for this project environment")
		}
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to resolve project gateway config", err)
	}
	return &cfg, nil
}

func (s Service) optionalGatewayConfig(ctx context.Context, projectId string) (*model.GatewayConfig, error) {
	cfg, err := s.gateway.GatewayConfigByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil
		}
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to resolve project gateway config", err)
	}
	return &cfg, nil
}

func applyGatewayACMECapabilities(gateway *model.GatewayConfig, hasDNSToken bool, http01 *bool, dns01 *bool, hint *string) {
	if gateway == nil {
		*http01 = false
		*dns01 = false
		*hint = "Gateway configuration is required before enabling Let's Encrypt"
		return
	}
	*http01 = gatewaySupportsHTTP01(gateway.AcmeProfile)
	*dns01 = gatewaySupportsDNS01(gateway.AcmeProfile) && hasDNSToken
	*hint = ""
	switch {
	case !*http01 && !gatewaySupportsDNS01(gateway.AcmeProfile):
		*hint = "Select an ACME profile in Gateway settings"
	case gatewaySupportsDNS01(gateway.AcmeProfile) && !*dns01:
		*hint = "Configure a Cloudflare DNS API token in Domain Management for DNS-01"
	}
}

func enrichRouteView(view model.RouteView, gateway *model.GatewayConfig, hasDNSToken bool, now time.Time) model.RouteView {
	if view.ProjectId == nil {
		view.ACMEChallengeHint = "Route project is required"
	} else {
		if gateway != nil {
			view.GatewayApplicationId = gateway.ApplicationId
		}
		applyGatewayACMECapabilities(gateway, hasDNSToken, &view.HTTP01Available, &view.DNS01Available, &view.ACMEChallengeHint)
	}
	view.SyncStatus = model.RouteSyncStatus(view.Route)
	view.CertSummary = model.ParseCertificateSummary(view.CertPEM, view.Domain, now)
	return view
}

func (s Service) enrichRouteView(ctx context.Context, projectId string, view model.RouteView, gateway *model.GatewayConfig) (model.RouteView, error) {
	if gateway == nil {
		var err error
		gateway, err = s.optionalGatewayConfig(ctx, projectId)
		if err != nil {
			return model.RouteView{}, err
		}
	}
	hasDNSToken := false
	if gateway != nil && gatewaySupportsDNS01(gateway.AcmeProfile) {
		var err error
		hasDNSToken, err = s.hasProjectDNSToken(ctx, projectId)
		if err != nil {
			return model.RouteView{}, err
		}
	}
	return enrichRouteView(view, gateway, hasDNSToken, time.Now().UTC()), nil
}

func validRouteCode(name string) bool {
	return len(name) <= 32 && model.IsDNSLabel(name) && name[0] >= 'a' && name[0] <= 'z'
}

var routeTargetUrlPattern = regexp.MustCompile(`^https?://[a-zA-Z0-9.-]+(?::\d+)?$`)

// ListRoutes returns routes visible to the user.
func (s Service) ListRoutes(ctx context.Context, userId string, projectId string, page int, perPage int, search string, status string) (repository.Page[model.RouteView], error) {
	if projectId == "" {
		return repository.Page[model.RouteView]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	var enabledFilter *bool
	switch strings.TrimSpace(status) {
	case "":
	case "enabled":
		enabled := true
		enabledFilter = &enabled
	case "disabled":
		enabled := false
		enabledFilter = &enabled
	default:
		return repository.Page[model.RouteView]{}, apperror.New(apperror.KindValidation, "status must be enabled or disabled")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[model.RouteView]{}, err
	}
	items, err := s.route.ListRoutes(ctx, projectId, page, perPage, search, enabledFilter)
	if err != nil {
		return repository.Page[model.RouteView]{}, apperror.Wrap(apperror.KindInternal, "Failed to list routes", err)
	}
	gateway, err := s.optionalGatewayConfig(ctx, projectId)
	if err != nil {
		return repository.Page[model.RouteView]{}, err
	}
	hasDNSToken := false
	if gateway != nil && gatewaySupportsDNS01(gateway.AcmeProfile) {
		hasDNSToken, err = s.hasProjectDNSToken(ctx, projectId)
		if err != nil {
			return repository.Page[model.RouteView]{}, err
		}
	}
	now := time.Now().UTC()
	for index := range items.Items {
		items.Items[index] = enrichRouteView(items.Items[index], gateway, hasDNSToken, now)
	}
	return items, nil
}

// ListAllRoutes returns every route in the Project, including disabled
// HTTP/TCP routes and both managed and custom targets.
func (s Service) ListAllRoutes(ctx context.Context, userId string, projectId string) ([]model.Route, error) {
	if projectId == "" {
		return nil, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return nil, err
	}
	items, err := s.route.ListAllRoutes(ctx, projectId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list routes", err)
	}
	return items, nil
}

// TraefikRouteConfig reports the dashboard route state and project ACME capabilities.
func (s Service) TraefikRouteConfig(ctx context.Context, userId string, projectId string) (routedto.TraefikConfigView, error) {
	if projectId == "" {
		return routedto.TraefikConfigView{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return routedto.TraefikConfigView{}, err
	}
	gw, err := s.resolveGatewayForRender(ctx, projectId)
	if err != nil {
		return routedto.TraefikConfigView{}, err
	}
	dashboardDomain := fmt.Sprintf("traefik.%s", gw.InternalDomain)
	configView := routedto.TraefikConfigView{
		DashboardDomain: dashboardDomain,
		HTTPSEnabled:    false,
		InternalDomain:  gw.InternalDomain,
		ExternalDomain:  gw.ExternalDomain,
	}
	hasDNSToken := false
	if gatewaySupportsDNS01(gw.AcmeProfile) {
		hasDNSToken, err = s.hasProjectDNSToken(ctx, projectId)
		if err != nil {
			return routedto.TraefikConfigView{}, err
		}
	}
	applyGatewayACMECapabilities(gw, hasDNSToken, &configView.HTTP01Available, &configView.DNS01Available, &configView.ACMEChallengeHint)
	route, err := s.route.RouteByProjectAndDomain(ctx, projectId, dashboardDomain)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return configView, nil
		}
		return routedto.TraefikConfigView{}, apperror.Wrap(apperror.KindInternal, "Failed to load Traefik route config", err)
	}
	configView.HTTPSEnabled = route.Enabled && route.HTTPSEnabled
	return configView, nil
}

// ListTraefikRoutes fetches routers from the Traefik API.
func (s Service) ListTraefikRoutes(ctx context.Context, userId string, projectId string) ([]routeport.TraefikRouter, error) {
	if projectId == "" {
		return nil, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return nil, err
	}
	gw, err := s.resolveGatewayForRender(ctx, projectId)
	if err != nil {
		return nil, err
	}
	items, err := s.traefikRouterClient.ListRouters(ctx, projectId, *gw)
	if err != nil {
		return nil, s.traefikClientError(err, "Failed to list Traefik routes")
	}
	out := make([]routeport.TraefikRouter, 0, len(items))
	for _, item := range items {
		copied := item
		copied.Entrypoints = append([]string(nil), item.Entrypoints...)
		out = append(out, copied)
	}
	return out, nil
}

func (s Service) traefikClientError(err error, internalMessage string) error {
	if message, ok := s.traefikRouterClient.TraefikUnavailableMessage(err); ok {
		return apperror.Wrap(apperror.KindUnavailable, message, err)
	}
	return apperror.Wrap(apperror.KindInternal, internalMessage, err)
}

func (s Service) LockGateway(ctx context.Context, projectId string) (func(), error) {
	if s.routePublisher == nil {
		return nil, apperror.New(apperror.KindInternal, "Route publisher is not configured")
	}
	return s.routePublisher.LockGateway(ctx, projectId)
}

func validRouteIdentity(name string, domain string, pathPrefix string) bool {
	return validRouteCode(name) && domain != "" && strings.HasPrefix(pathPrefix, "/")
}
