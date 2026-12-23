package routesvc

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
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

const (
	certTypeManual           = "manual"
	certTypeLetsEncrypt      = "letsencrypt"
	certTypeMkcert           = "mkcert"
	acmeChallengeHTTP        = "http"
	acmeChallengeDNS         = "dns"
	httpsModeHTTP            = "http"
	httpsModeLetsEncryptHTTP = "letsencrypt_http"
	httpsModeLetsEncryptDNS  = "letsencrypt_dns"
	httpsModeMkcert          = "mkcert"
	httpsModeManual          = "manual"
)

func routeHTTPSMode(route model.Route) string {
	if !route.HTTPSEnabled {
		return httpsModeHTTP
	}
	switch route.CertType {
	case certTypeLetsEncrypt:
		if route.AcmeChallenge == acmeChallengeDNS {
			return httpsModeLetsEncryptDNS
		}
		return httpsModeLetsEncryptHTTP
	case certTypeMkcert:
		return httpsModeMkcert
	case certTypeManual:
		return httpsModeManual
	default:
		return httpsModeHTTP
	}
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

func (s Service) configureRouteHTTPS(
	ctx context.Context,
	route *model.Route,
	isUpdate bool,
	originalMode string,
	originalDomain string,
	httpsMode *string,
	pemContent *string,
	regenerateCert *bool,
) (bool, *model.GatewayConfig, error) {
	pemText := ""
	if pemContent != nil {
		pemText = strings.TrimSpace(*pemContent)
	}
	regen := regenerateCert != nil && *regenerateCert

	if route.Protocol == routeProtocolTCP {
		if httpsMode != nil {
			mode := strings.TrimSpace(*httpsMode)
			if mode != "" && mode != httpsModeHTTP {
				return false, nil, apperror.New(apperror.KindValidation, "HTTPS is only available for HTTP routes")
			}
		}
		if regen {
			return false, nil, apperror.New(apperror.KindValidation, "HTTPS is only available for HTTP routes")
		}
		if pemText != "" {
			return false, nil, apperror.New(apperror.KindValidation, "TCP route cannot declare HTTP or certificate fields")
		}
		route.HTTPSEnabled = false
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	}

	targetMode := httpsModeHTTP
	if isUpdate {
		targetMode = originalMode
	}
	if httpsMode != nil {
		mode := strings.TrimSpace(*httpsMode)
		if mode == "" {
			mode = httpsModeHTTP
		}
		targetMode = mode
	}

	if pemText != "" && targetMode != httpsModeManual {
		return false, nil, apperror.New(apperror.KindValidation, "PEM content requires manual HTTPS mode")
	}
	if regen && targetMode != httpsModeMkcert {
		return false, nil, apperror.New(apperror.KindValidation, "regenerate_cert is only valid for mkcert HTTPS mode")
	}

	switch targetMode {
	case httpsModeHTTP:
		route.HTTPSEnabled = false
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	case httpsModeLetsEncryptHTTP, httpsModeLetsEncryptDNS:
		challenge := acmeChallengeHTTP
		if targetMode == httpsModeLetsEncryptDNS {
			challenge = acmeChallengeDNS
		}
		if err := validatePublicACMEDomain(route.Domain); err != nil {
			return false, nil, err
		}
		gateway, err := s.validateGatewayACMECapability(ctx, *route, challenge)
		if err != nil {
			return false, nil, err
		}
		route.HTTPSEnabled = true
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeLetsEncrypt
		route.AcmeChallenge = challenge
		return false, gateway, nil
	case httpsModeManual:
		if pemText != "" {
			certPEM, certKey, ok := splitPEM([]byte(pemText))
			if !ok {
				return false, nil, apperror.New(apperror.KindValidation, "Invalid PEM certificate")
			}
			if _, err := tls.X509KeyPair([]byte(certPEM), []byte(certKey)); err != nil {
				return false, nil, apperror.New(apperror.KindValidation, "A matching PEM certificate and private key are required")
			}
			route.HTTPSEnabled = true
			route.CertPEM = &certPEM
			route.CertKey = &certKey
			route.CertType = certTypeManual
			route.AcmeChallenge = acmeChallengeHTTP
			return false, nil, nil
		}
		if !isUpdate || originalMode != httpsModeManual || route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == "" {
			return false, nil, apperror.New(apperror.KindValidation, "A matching PEM certificate and private key are required")
		}
		route.HTTPSEnabled = true
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	case httpsModeMkcert:
		needsGenerate := !isUpdate || originalMode != httpsModeMkcert || route.Domain != originalDomain || regen || route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == ""
		if needsGenerate {
			if s.certificateGenerator == nil {
				return false, nil, apperror.New(apperror.KindInternal, "Route certificate generator is not configured")
			}
			certPEM, keyPEM, err := s.certificateGenerator.Generate(ctx, route.Domain)
			if err != nil {
				return false, nil, err
			}
			if strings.TrimSpace(certPEM) == "" || strings.TrimSpace(keyPEM) == "" {
				return false, nil, apperror.New(apperror.KindValidation, "Manual route certificate and key are required")
			}
			route.HTTPSEnabled = true
			route.CertPEM = &certPEM
			route.CertKey = &keyPEM
			route.CertType = certTypeMkcert
			route.AcmeChallenge = acmeChallengeHTTP
			return true, nil, nil
		}
		route.HTTPSEnabled = true
		route.CertType = certTypeMkcert
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	default:
		return false, nil, apperror.New(apperror.KindValidation, "Invalid https_mode")
	}
}

func splitPEM(content []byte) (string, string, bool) {
	var cert bytes.Buffer
	var key bytes.Buffer
	remaining := content
	for {
		block, rest := pem.Decode(remaining)
		if block == nil {
			break
		}
		encoded := pem.EncodeToMemory(block)
		if block.Type == "CERTIFICATE" {
			cert.Write(encoded)
		} else if strings.Contains(block.Type, "PRIVATE KEY") {
			key.Write(encoded)
		}
		if len(rest) == len(remaining) {
			break
		}
		remaining = rest
	}
	if cert.Len() == 0 || key.Len() == 0 {
		return "", "", false
	}
	return cert.String(), key.String(), true
}

func validatePublicACMEDomain(domain string) error {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if domain == "localhost" || strings.HasSuffix(domain, ".local") || net.ParseIP(domain) != nil {
		return apperror.New(apperror.KindValidation, "Let's Encrypt requires a publicly registered DNS name; use a manual certificate or mkcert for local names")
	}
	if _, err := publicsuffix.EffectiveTLDPlusOne(domain); err != nil {
		return apperror.New(apperror.KindValidation, "Let's Encrypt requires a publicly registered DNS name")
	}
	return nil
}

func (s Service) validateGatewayACMECapability(ctx context.Context, route model.Route, challenge string) (*model.GatewayConfig, error) {
	if route.ProjectId == nil {
		return nil, apperror.New(apperror.KindValidation, "Route project is required")
	}
	gatewayConfig, err := s.resolveGatewayForRender(ctx, *route.ProjectId)
	if err != nil {
		return nil, err
	}
	switch challenge {
	case acmeChallengeHTTP:
		if !gatewaySupportsHTTP01(gatewayConfig.AcmeProfile) {
			return nil, apperror.New(apperror.KindValidation, "HTTP-01 requires the Gateway http or http-dns ACME profile")
		}
	case acmeChallengeDNS:
		if !gatewaySupportsDNS01(gatewayConfig.AcmeProfile) {
			return nil, apperror.New(apperror.KindValidation, "DNS-01 requires the Gateway dns or http-dns ACME profile")
		}
		hasDNSToken, err := s.hasProjectDNSToken(ctx, *route.ProjectId)
		if err != nil {
			return nil, err
		}
		if !hasDNSToken {
			return nil, apperror.New(apperror.KindValidation, "Configure a Cloudflare DNS API token in Domain Management for DNS-01")
		}
	}
	return gatewayConfig, nil
}

func (s Service) validateRouteCertificateConfiguration(ctx context.Context, route model.Route) error {
	if route.Protocol == routeProtocolTCP {
		return nil
	}
	if !route.HTTPSEnabled {
		if route.CertPEM != nil || route.CertKey != nil || route.CertType != certTypeManual || route.AcmeChallenge != acmeChallengeHTTP {
			return apperror.New(apperror.KindValidation, "Disabled HTTPS route has invalid certificate configuration")
		}
		return nil
	}
	switch route.CertType {
	case certTypeManual, certTypeMkcert:
		if route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == "" {
			return apperror.New(apperror.KindValidation, "Manual route certificate and key are required")
		}
		if route.AcmeChallenge != acmeChallengeHTTP {
			return apperror.New(apperror.KindValidation, "Manual route certificate cannot declare an ACME challenge")
		}
	case certTypeLetsEncrypt:
		if route.CertPEM != nil || route.CertKey != nil {
			return apperror.New(apperror.KindValidation, "Let's Encrypt route cannot include a manual certificate")
		}
		if route.AcmeChallenge != acmeChallengeHTTP && route.AcmeChallenge != acmeChallengeDNS {
			return apperror.New(apperror.KindValidation, "Let's Encrypt route has invalid challenge")
		}
		if err := validatePublicACMEDomain(route.Domain); err != nil {
			return err
		}
		_, err := s.validateGatewayACMECapability(ctx, route, route.AcmeChallenge)
		return err
	default:
		return apperror.New(apperror.KindValidation, "Route certificate type is invalid")
	}
	return nil
}

func gatewaySupportsHTTP01(profile string) bool {
	return profile == "http" || profile == "http-dns"
}

func gatewaySupportsDNS01(profile string) bool {
	return profile == "dns" || profile == "http-dns"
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

func (s Service) LockGateway(ctx context.Context, projectId string) (func(), error) {
	if s.routePublisher == nil {
		return nil, apperror.New(apperror.KindInternal, "Route publisher is not configured")
	}
	return s.routePublisher.LockGateway(ctx, projectId)
}

func validRouteIdentity(name string, domain string, pathPrefix string) bool {
	return validRouteCode(name) && domain != "" && strings.HasPrefix(pathPrefix, "/")
}
