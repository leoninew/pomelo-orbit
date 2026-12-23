package gatewaysvc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewayport "github.com/leoninew/pomelo-orbit/internal/application/gateway/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	// Product identity for the managed gateway — not process configuration.
	managedGatewayCode = "traefik"
	managedGatewayName = "Traefik"
)

type Service struct {
	project                gatewayport.ProjectReader
	environment            gatewayport.EnvironmentStore
	application            gatewayport.ApplicationStore
	config                 gatewayport.ConfigStore
	dnsConfig              gatewayport.DNSConfigReader
	service                gatewayport.ServiceStore
	deployment             gatewayport.DeploymentReader
	serviceDomain          gatewayport.ServiceDomain
	applicationDefinitions gatewayport.ApplicationDefinitions
	transaction            gatewayport.TransactionRunner
	staticConfigPath       string
}

func New(
	project gatewayport.ProjectReader,
	environment gatewayport.EnvironmentStore,
	application gatewayport.ApplicationStore,
	configStore gatewayport.ConfigStore,
	service gatewayport.ServiceStore,
	deployment gatewayport.DeploymentReader,
	serviceDomain gatewayport.ServiceDomain,
	transaction gatewayport.TransactionRunner,
) Service {
	return Service{
		project:          project,
		environment:      environment,
		application:      application,
		config:           configStore,
		service:          service,
		deployment:       deployment,
		serviceDomain:    serviceDomain,
		transaction:      transaction,
		staticConfigPath: config.DefaultTraefikConfigFile,
	}
}

func (s Service) WithStaticConfigPath(path string) Service {
	s.staticConfigPath = path
	return s
}

// WithApplicationDefinitions connects Gateway's complete business definition
// lifecycle to the Application domain that owns its versions and components.
func (s Service) WithApplicationDefinitions(application gatewayport.ApplicationDefinitions) Service {
	s.applicationDefinitions = application
	return s
}

// WithDNSConfigReader connects Gateway read-only DNS-01 credential checks to project DNS config.
func (s Service) WithDNSConfigReader(reader gatewayport.DNSConfigReader) Service {
	s.dnsConfig = reader
	return s
}

func (s Service) hasProjectDNSToken(ctx context.Context, projectId string) (bool, error) {
	if s.dnsConfig == nil {
		return false, apperror.New(apperror.KindInternal, "gateway DNS config reader is not configured")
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

func (s Service) ensureDNS01TokenConfigured(ctx context.Context, projectId, acmeProfile string) error {
	if acmeProfile != "dns" && acmeProfile != "http-dns" {
		return nil
	}
	hasToken, err := s.hasProjectDNSToken(ctx, projectId)
	if err != nil {
		return err
	}
	if !hasToken {
		return apperror.NewWithCode(apperror.KindValidation, "dns_not_configured", "Configure a Cloudflare DNS API token in Domain Management before enabling DNS-01 ACME")
	}
	return nil
}

func ManagedGatewayCode() string {
	return managedGatewayCode
}

func ManagedGatewayName() string {
	return managedGatewayName
}

func (s Service) ListGateways(ctx context.Context, userId string, projectId string, page int, perPage int, search string) (repository.Page[gatewaydto.GatewayView], error) {
	return s.listGateways(ctx, userId, projectId, page, perPage, search, true)
}

func (s Service) listGateways(ctx context.Context, userId string, projectId string, page int, perPage int, search string, includeExposures bool) (repository.Page[gatewaydto.GatewayView], error) {
	if projectId == "" {
		return repository.Page[gatewaydto.GatewayView]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[gatewaydto.GatewayView]{}, err
	}
	if s.environment == nil {
		return repository.Page[gatewaydto.GatewayView]{}, apperror.New(apperror.KindInternal, "gateway environment store is not configured")
	}
	page = max(page, 1)
	perPage = max(perPage, 1)
	environment, err := s.environment.EnvironmentByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{}, Page: page, PerPage: perPage}, nil
		}
		return repository.Page[gatewaydto.GatewayView]{}, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
	}
	if environment.GatewayApplicationId == nil {
		return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{}, Page: page, PerPage: perPage}, nil
	}
	app, err := s.application.Application(ctx, projectId, *environment.GatewayApplicationId)
	if err != nil {
		return repository.Page[gatewaydto.GatewayView]{}, apperror.Wrap(apperror.KindInternal, "Failed to load bound gateway application", err)
	}
	search = strings.ToLower(strings.TrimSpace(search))
	if search != "" && !strings.Contains(strings.ToLower(app.Name), search) && !strings.Contains(strings.ToLower(app.Code), search) {
		return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{}, Page: page, PerPage: perPage}, nil
	}
	cfg, err := s.config.GatewayConfig(ctx, app.Id)
	if err != nil {
		return repository.Page[gatewaydto.GatewayView]{}, apperror.Wrap(apperror.KindInternal, "Failed to load gateway config", err)
	}
	if page > 1 {
		return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{}, Total: 1, Page: page, PerPage: perPage}, nil
	}
	view, err := s.gatewayView(ctx, projectId, app, cfg, includeExposures)
	if err != nil {
		return repository.Page[gatewaydto.GatewayView]{}, err
	}
	return repository.Page[gatewaydto.GatewayView]{Items: []gatewaydto.GatewayView{view}, Total: 1, Page: page, PerPage: perPage}, nil
}

func (s Service) CreateGateway(ctx context.Context, userId string, projectId string, input gatewaydto.GatewayCreateInput) (gatewaydto.GatewayView, error) {
	if projectId == "" {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if s.environment == nil {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindInternal, "gateway environment store is not configured")
	}

	name := strings.TrimSpace(input.Name)
	code := strings.TrimSpace(input.Code)
	if name == "" || len(name) > 100 || code == "" || len(code) > 100 || !gatewayCreateCodePattern.MatchString(code) {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindValidation, "Invalid gateway fields")
	}
	image, err := requireGatewayImage(input.InitialComponentImage)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}

	app := model.Application{
		Id: idutil.NewId(), ProjectId: &projectId, Name: name, Code: code, Kind: status.ApplicationKindGateway,
	}
	restReadyTimeoutSeconds := 0
	if input.RestReadyTimeoutSeconds != nil {
		restReadyTimeoutSeconds = *input.RestReadyTimeoutSeconds
	}
	cfg, err := normalizeGatewayConfig(model.GatewayConfig{
		RestApiUrl:              input.RestApiUrl,
		RestApiHostUrl:          input.RestApiHostUrl,
		RestReadyTimeoutSeconds: restReadyTimeoutSeconds,
		InternalDomain:          input.InternalDomain,
		ExternalDomain:          input.ExternalDomain,
		DefaultEntrypoint:       derefString(input.DefaultEntrypoint),
		TLSMode:                 derefString(input.TLSMode),
		AcmeProfile:             derefString(input.AcmeProfile),
		AcmeEmail:               derefString(input.AcmeEmail),
	}, app.Id)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.ensureDNS01TokenConfigured(ctx, projectId, cfg.AcmeProfile); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.ensureApplicationNameAvailable(ctx, projectId, name); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.ensureApplicationCodeAvailable(ctx, projectId, code); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	environment, err := s.loadUnboundProjectEnvironment(ctx, projectId, "Project environment is required before provisioning a gateway")
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	template, err := os.ReadFile(s.staticConfigPath)
	if err != nil {
		return gatewaydto.GatewayView{}, apperror.Wrap(apperror.KindInternal, "Failed to read Traefik static config template", err)
	}
	versions, err := buildInitialGatewayVersions(app.Id, image, model.GatewayInitialPullPolicy(), model.GatewayComponentName(), model.GatewayNetworkName(), template)
	if err != nil {
		return gatewaydto.GatewayView{}, apperror.Wrap(apperror.KindInternal, fmt.Sprintf("Failed to render Traefik static config template %q", s.staticConfigPath), err)
	}
	cfg.VersionBindings = make([]model.GatewayVersionBinding, 0, len(versions))
	for _, item := range versions {
		cfg.VersionBindings = append(cfg.VersionBindings, model.GatewayVersionBinding{Profile: item.Role, VersionId: item.Version.Id})
	}
	if s.serviceDomain == nil {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindInternal, "gateway service domain is not configured")
	}
	if s.transaction == nil {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindInternal, "gateway transaction runner is not configured")
	}
	if err := s.transaction.RunInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.application.CreateApplication(txCtx, app); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to create gateway application", err)
		}
		if err := s.config.UpsertGatewayConfig(txCtx, cfg); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to create gateway config", err)
		}
		for _, item := range versions {
			if err := s.application.CreateVersion(txCtx, projectId, item.Version); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to create gateway version", err)
			}
			if err := s.application.ReplaceVersionComponents(txCtx, projectId, item.Version.Id, []model.VersionComponent{item.Component}); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to create gateway component", err)
			}
		}
		if err := s.config.ReplaceGatewayVersionBindings(txCtx, app.Id, cfg.VersionBindings); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to bind gateway versions", err)
		}
		if _, err := s.serviceDomain.CreateService(txCtx, userId, projectId, servicedto.ServiceCreateInput{
			ApplicationId: app.Id,
			VersionId:     cfg.VersionIdForProfile(gatewayVersionRoleBase),
			Code:          app.Code + "-default",
		}); err != nil {
			return err
		}
		bound, err := s.environment.BindGatewayApplication(txCtx, environment.Id, app.Id)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to bind gateway to project environment", err)
		}
		if !bound {
			return apperror.New(apperror.KindConflict, "Project environment already has a gateway")
		}
		return nil
	}); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	return s.GatewayForUser(ctx, userId, projectId, app.Id)
}

func (s Service) GatewayForUser(ctx context.Context, userId string, projectId string, applicationId string) (gatewaydto.GatewayView, error) {
	return s.gatewayViewForUser(ctx, userId, projectId, applicationId, true)
}

func (s Service) gatewayViewForUser(ctx context.Context, userId string, projectId string, applicationId string, includeExposures bool) (gatewaydto.GatewayView, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.ensureGatewayEnvironmentBinding(ctx, projectId, app); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	cfg, err := s.config.GatewayConfig(ctx, app.Id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return gatewaydto.GatewayView{}, apperror.New(apperror.KindNotFound, "Gateway config not found")
		}
		return gatewaydto.GatewayView{}, apperror.Wrap(apperror.KindInternal, "Failed to load gateway config", err)
	}
	return s.gatewayView(ctx, projectId, app, cfg, includeExposures)
}

func (s Service) gatewayView(ctx context.Context, projectId string, app model.Application, cfg model.GatewayConfig, includeExposures bool) (gatewaydto.GatewayView, error) {
	services, err := s.service.ListServicesByApplication(ctx, projectId, app.Id)
	if err != nil {
		return gatewaydto.GatewayView{}, apperror.Wrap(apperror.KindInternal, "Failed to load gateway services", err)
	}
	if len(services) != 1 {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindInternal, "Gateway must have exactly one managed service")
	}
	if s.deployment == nil {
		return gatewaydto.GatewayView{}, apperror.New(apperror.KindInternal, "gateway deployment store is not configured")
	}
	activeDeployment, err := s.deployment.HasActiveDeployment(ctx, projectId, services[0].Id)
	if err != nil {
		return gatewaydto.GatewayView{}, apperror.Wrap(apperror.KindInternal, "Failed to load gateway deployment state", err)
	}
	hasDNSToken, err := s.hasProjectDNSToken(ctx, projectId)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	view := gatewaydto.GatewayView{
		Application:      app,
		Config:           cfg,
		Service:          &services[0],
		ActiveDeployment: activeDeployment,
		HasDNSApiToken:   hasDNSToken,
	}
	if !includeExposures {
		return view, nil
	}
	exposures, err := s.listActiveGatewayExposures(ctx, projectId, &cfg)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	view.Exposures = exposures
	return view, nil
}

func (s Service) UpdateGateway(ctx context.Context, userId string, projectId string, applicationId string, input gatewaydto.GatewayUpdateInput) (gatewaydto.GatewayView, error) {
	view, err := s.gatewayViewForUser(ctx, userId, projectId, applicationId, false)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	app := view.Application
	cfg := view.Config
	appDirty := false
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 100 {
			return gatewaydto.GatewayView{}, apperror.New(apperror.KindValidation, "Invalid gateway name")
		}
		if name != app.Name {
			if err := s.ensureApplicationNameAvailable(ctx, projectId, name); err != nil {
				return gatewaydto.GatewayView{}, err
			}
			app.Name = name
			appDirty = true
		}
	}
	if input.RestApiUrl != nil {
		cfg.RestApiUrl = *input.RestApiUrl
	}
	if input.RestApiHostUrl != nil {
		cfg.RestApiHostUrl = *input.RestApiHostUrl
	}
	if input.RestReadyTimeoutSeconds != nil {
		cfg.RestReadyTimeoutSeconds = *input.RestReadyTimeoutSeconds
	}
	if input.InternalDomain != nil {
		cfg.InternalDomain = *input.InternalDomain
	}
	if input.ExternalDomain != nil {
		cfg.ExternalDomain = *input.ExternalDomain
	}
	if input.DefaultEntrypoint != nil {
		cfg.DefaultEntrypoint = *input.DefaultEntrypoint
	}
	if input.TLSMode != nil {
		cfg.TLSMode = *input.TLSMode
	}
	if input.AcmeProfile != nil {
		cfg.AcmeProfile = *input.AcmeProfile
	}
	if input.AcmeEmail != nil {
		cfg.AcmeEmail = *input.AcmeEmail
	}
	cfg, err = normalizeGatewayConfig(cfg, app.Id)
	if err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.ensureDNS01TokenConfigured(ctx, projectId, cfg.AcmeProfile); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if appDirty {
			if err := s.application.UpdateApplication(txCtx, projectId, app); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to update gateway application", err)
			}
		}
		if err := s.config.UpsertGatewayConfig(txCtx, cfg); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to update gateway config", err)
		}
		return nil
	}); err != nil {
		return gatewaydto.GatewayView{}, err
	}
	return s.GatewayForUser(ctx, userId, projectId, applicationId)
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "gateway transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
}

func (s Service) loadProjectEnvironment(ctx context.Context, projectId string, notFoundErr error) (model.Environment, error) {
	if s.environment == nil {
		return model.Environment{}, apperror.New(apperror.KindInternal, "gateway environment store is not configured")
	}
	environment, err := s.environment.EnvironmentByProject(ctx, projectId)
	if err != nil {
		if notFoundErr != nil && errors.Is(err, repository.ErrNotFound) {
			return model.Environment{}, notFoundErr
		}
		return model.Environment{}, apperror.Wrap(apperror.KindInternal, "Failed to load project environment", err)
	}
	return environment, nil
}

func (s Service) loadUnboundProjectEnvironment(ctx context.Context, projectId string, missingMessage string) (model.Environment, error) {
	environment, err := s.loadProjectEnvironment(ctx, projectId, apperror.New(apperror.KindValidation, missingMessage))
	if err != nil {
		return model.Environment{}, err
	}
	if environment.GatewayApplicationId != nil {
		return model.Environment{}, apperror.New(apperror.KindConflict, "Project environment already has a gateway")
	}
	return environment, nil
}

func (s Service) ensureGatewayEnvironmentBinding(ctx context.Context, projectId string, app model.Application) error {
	environment, err := s.loadProjectEnvironment(ctx, projectId, apperror.New(apperror.KindNotFound, "Gateway environment binding not found"))
	if err != nil {
		return err
	}
	if environment.GatewayApplicationId == nil || *environment.GatewayApplicationId != app.Id {
		return apperror.New(apperror.KindNotFound, "Gateway environment binding not found")
	}
	return nil
}

func (s Service) loadApplicationForUser(ctx context.Context, userId string, projectId string, applicationId string) (model.Application, error) {
	if projectId == "" {
		return model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Application{}, err
	}
	app, err := s.application.Application(ctx, projectId, applicationId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Application{}, apperror.New(apperror.KindNotFound, "Application "+applicationId+" not found")
		}
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load application", err)
	}
	return app, nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	return projectaccess.EnsureMember(ctx, s.project, projectId, userId)
}

func (s Service) ensureApplicationNameAvailable(ctx context.Context, projectId string, name string) error {
	existing, err := s.application.ApplicationByProjectAndName(ctx, projectId, name)
	if err == nil {
		return apperror.New(apperror.KindValidation, "Application '"+existing.Name+"' already exists")
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check application name", err)
	}
	return nil
}

func (s Service) ensureApplicationCodeAvailable(ctx context.Context, projectId string, code string) error {
	existing, err := s.application.ApplicationByProjectAndCode(ctx, projectId, code)
	if err == nil {
		return apperror.New(apperror.KindValidation, "Application code '"+existing.Code+"' already exists")
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check application code", err)
	}
	return nil
}
