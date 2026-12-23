package projectinitializationsvc

import (
	"context"
	"strings"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewaysvc "github.com/leoninew/pomelo-orbit/internal/application/gateway/usecase"
	initdto "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/dto"
	initport "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type Service struct {
	projects     initport.ProjectService
	environments initport.EnvironmentService
	gateways     initport.GatewayService
	dnsConfigs   initport.DNSConfigStore
	transactions initport.TransactionRunner
	defaults     config.ProjectInitializationConfig
	localDisplay environmentdto.LocalDisplaySnapshot
}

func New(projects initport.ProjectService, environments initport.EnvironmentService, gateways initport.GatewayService, defaults config.ProjectInitializationConfig, localDisplay environmentdto.LocalDisplaySnapshot) Service {
	return Service{projects: projects, environments: environments, gateways: gateways, defaults: defaults, localDisplay: localDisplay}
}

// WithDNSConfig wires project-scoped DNS token writes performed atomically during Gateway initialization.
func (s Service) WithDNSConfig(dnsConfigs initport.DNSConfigStore, transactions initport.TransactionRunner) Service {
	s.dnsConfigs = dnsConfigs
	s.transactions = transactions
	return s
}

func (s Service) Status(ctx context.Context, userId string, projectId string) (initdto.StatusView, error) {
	if _, err := s.projects.LoadForUser(ctx, projectId, userId); err != nil {
		return initdto.StatusView{}, err
	}
	var view initdto.StatusView
	environment, err := s.environments.EnvironmentForUser(ctx, userId, projectId)
	if err != nil {
		if apperror.IsKind(err, apperror.KindNotFound) {
			view.Status = initdto.StatusNeedsEnvironment
			view.Defaults = s.defaultValues()
			return view, nil
		}
		return initdto.StatusView{}, err
	}
	view.Environment = &environment
	gateways, err := s.gateways.ListGateways(ctx, userId, projectId, 1, 1, "")
	if err != nil {
		return initdto.StatusView{}, err
	}
	if gateways.Total == 0 || len(gateways.Items) == 0 || gateways.Items[0].Service == nil {
		view.Status = initdto.StatusNeedsGateway
		view.Defaults = s.defaultValues()
		return view, nil
	}
	gateway := gateways.Items[0]
	view.Gateway = &gateway
	view.Status = initdto.StatusReady
	return view, nil
}

func (s Service) SaveEnvironment(ctx context.Context, userId string, projectId string, input initdto.SaveEnvironmentInput) (initdto.StatusView, error) {
	status, err := s.Status(ctx, userId, projectId)
	if err != nil {
		return initdto.StatusView{}, err
	}
	if status.Status == initdto.StatusReady {
		return initdto.StatusView{}, apperror.New(apperror.KindConflict, "Project environment is already ready")
	}
	if _, err := s.environments.SaveInitialization(ctx, userId, projectId, environmentdto.InitializationInput{
		TargetType:    strings.TrimSpace(input.TargetType),
		Platform:      strings.TrimSpace(input.Platform),
		WorkspaceRoot: strings.TrimSpace(input.WorkspaceRoot),
		AccessName:    strings.TrimSpace(input.AccessName),
		SSH:           input.SSH,
	}); err != nil {
		return initdto.StatusView{}, err
	}
	return s.Status(ctx, userId, projectId)
}

func (s Service) PrepareSSHEnvironment(ctx context.Context, userId string, projectId string, input initdto.SaveEnvironmentInput) (initdto.SSHCommandView, error) {
	status, err := s.Status(ctx, userId, projectId)
	if err != nil {
		return initdto.SSHCommandView{}, err
	}
	if status.Status == initdto.StatusReady {
		return initdto.SSHCommandView{}, apperror.New(apperror.KindConflict, "Project environment is already ready")
	}
	if strings.TrimSpace(input.TargetType) != model.EnvironmentTargetTypeSSH || input.SSH == nil {
		return initdto.SSHCommandView{}, apperror.New(apperror.KindValidation, "SSH initialization command requires an SSH target")
	}
	command, err := s.environments.PrepareSSHInitialization(ctx, userId, projectId, environmentdto.InitializationInput{
		TargetType:    model.EnvironmentTargetTypeSSH,
		Platform:      strings.TrimSpace(input.Platform),
		WorkspaceRoot: strings.TrimSpace(input.WorkspaceRoot),
		AccessName:    strings.TrimSpace(input.AccessName),
		SSH:           input.SSH,
	})
	if err != nil {
		return initdto.SSHCommandView{}, err
	}
	status, err = s.Status(ctx, userId, projectId)
	if err != nil {
		return initdto.SSHCommandView{}, err
	}
	return initdto.SSHCommandView{
		Status: status, PublicKey: command.PublicKey,
		KeyCreatedAt: command.KeyCreatedAt, SourceHost: command.SourceHost,
	}, nil
}

func (s Service) ProbeEnvironment(ctx context.Context, userId string, projectId string) (initdto.StatusView, error) {
	if _, err := s.projects.LoadForUser(ctx, projectId, userId); err != nil {
		return initdto.StatusView{}, err
	}
	if _, err := s.environments.ProbeForUser(ctx, userId, projectId, ""); err != nil {
		return initdto.StatusView{}, err
	}
	return s.Status(ctx, userId, projectId)
}

func (s Service) CreateGateway(ctx context.Context, userId string, projectId string, input initdto.CreateGatewayInput) (initdto.StatusView, error) {
	status, err := s.Status(ctx, userId, projectId)
	if err != nil {
		return initdto.StatusView{}, err
	}
	if status.Status == initdto.StatusReady {
		return initdto.StatusView{}, apperror.New(apperror.KindConflict, "Project gateway is already configured")
	}
	if status.Status != initdto.StatusNeedsGateway {
		return initdto.StatusView{}, apperror.New(apperror.KindValidation, "Project environment must be configured before creating a gateway")
	}
	timeout := input.RestReadyTimeoutSeconds
	image := strings.TrimSpace(input.Image)
	entrypoint := strings.TrimSpace(input.DefaultEntrypoint)
	tlsMode := strings.TrimSpace(input.TLSMode)
	acmeProfile := strings.TrimSpace(input.AcmeProfile)
	acmeEmail := strings.TrimSpace(input.AcmeEmail)
	dnsToken := strings.TrimSpace(input.DNSApiToken)
	if input.UseDefaultDNSApiToken && dnsToken == "" {
		dnsToken = strings.TrimSpace(s.defaults.Gateway.DNSApiToken)
	}
	createFn := func(txCtx context.Context) error {
		if acmeProfile == "dns" || acmeProfile == "http-dns" {
			if dnsToken == "" {
				return apperror.New(apperror.KindValidation, "dns_api_token is required for the selected ACME profile")
			}
			if len(dnsToken) > 4096 || strings.ContainsAny(dnsToken, "\r\n") {
				return apperror.New(apperror.KindValidation, "dns_api_token is invalid")
			}
			if s.dnsConfigs == nil {
				return apperror.New(apperror.KindInternal, "project initialization DNS config store is not configured")
			}
			if err := s.dnsConfigs.UpsertDNSConfig(txCtx, model.ProjectDNSConfig{
				ProjectId: projectId,
				Provider:  "cloudflare",
				ApiToken:  dnsToken,
			}); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to save project DNS configuration", err)
			}
		}
		_, err := s.gateways.CreateGateway(txCtx, userId, projectId, gatewaydto.GatewayCreateInput{
			Code:                    gatewaysvc.ManagedGatewayCode(),
			Name:                    gatewaysvc.ManagedGatewayName(),
			RestApiUrl:              input.RestApiUrl,
			RestApiHostUrl:          input.RestApiHostUrl,
			RestReadyTimeoutSeconds: &timeout,
			InternalDomain:          input.InternalDomain,
			ExternalDomain:          input.ExternalDomain,
			InitialComponentImage:   &image,
			DefaultEntrypoint:       &entrypoint,
			TLSMode:                 &tlsMode,
			AcmeProfile:             &acmeProfile,
			AcmeEmail:               &acmeEmail,
		})
		return err
	}
	if s.transactions != nil {
		err = s.transactions.RunInTransaction(ctx, createFn)
	} else {
		err = createFn(ctx)
	}
	if err != nil {
		return initdto.StatusView{}, err
	}
	return s.Status(ctx, userId, projectId)
}

func (s Service) defaultValues() initdto.Defaults {
	return initdto.Defaults{
		LocalWorkspaceRoot:      s.defaults.Environment.LocalWorkspaceRoot,
		Image:                   s.defaults.Gateway.Image,
		RestApiUrl:              s.defaults.Gateway.RestApiUrl,
		RestApiHostUrl:          s.defaults.Gateway.RestApiHostUrl,
		RestReadyTimeoutSeconds: s.defaults.Gateway.RestReadyTimeoutSeconds(),
		InternalDomain:          s.defaults.Gateway.InternalDomain,
		ExternalDomain:          s.defaults.Gateway.ExternalDomain,
		DefaultEntrypoint:       s.defaults.Gateway.DefaultEntrypoint,
		TLSMode:                 s.defaults.Gateway.TLSMode,
		AcmeProfile:             s.defaults.Gateway.AcmeProfile,
		AcmeEmail:               s.defaults.Gateway.AcmeEmail,
		HasDefaultDNSApiToken:   strings.TrimSpace(s.defaults.Gateway.DNSApiToken) != "",
		LocalNodeId:             s.localDisplay.NodeId,
		LocalPlatform:           s.localDisplay.Platform,
		LocalHost:               s.localDisplay.Host,
		LocalUsername:           s.localDisplay.Username,
	}
}
