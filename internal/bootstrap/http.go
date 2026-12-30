package bootstrap

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"

	transporthttp "github.com/leoninew/pomelo-orbit/internal/api/http"
	"github.com/leoninew/pomelo-orbit/internal/api/http/routes"
	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	orbitmcp "github.com/leoninew/pomelo-orbit/internal/api/mcp/orbit"
	applicationsvc "github.com/leoninew/pomelo-orbit/internal/application/application/usecase"
	artifactregistrysvc "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/usecase"
	authport "github.com/leoninew/pomelo-orbit/internal/application/auth/port"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	credentialsvc "github.com/leoninew/pomelo-orbit/internal/application/credential/usecase"
	deploymentsvc "github.com/leoninew/pomelo-orbit/internal/application/deployment/usecase"
	dialogueport "github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	dialoguesvc "github.com/leoninew/pomelo-orbit/internal/application/dialogue/usecase"
	dnssvc "github.com/leoninew/pomelo-orbit/internal/application/dns/usecase"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	gatewaysvc "github.com/leoninew/pomelo-orbit/internal/application/gateway/usecase"
	pipelinesvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline/usecase"
	pipelinerunsvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/usecase"
	projectsvc "github.com/leoninew/pomelo-orbit/internal/application/project/usecase"
	handoversvc "github.com/leoninew/pomelo-orbit/internal/application/project_handover/usecase"
	projectinitializationsvc "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/usecase"
	repositorysvc "github.com/leoninew/pomelo-orbit/internal/application/repository/usecase"
	rolesvc "github.com/leoninew/pomelo-orbit/internal/application/role/usecase"
	routesvc "github.com/leoninew/pomelo-orbit/internal/application/route/usecase"
	servicesvc "github.com/leoninew/pomelo-orbit/internal/application/service/usecase"
	settingssvc "github.com/leoninew/pomelo-orbit/internal/application/settings/usecase"
	usersvc "github.com/leoninew/pomelo-orbit/internal/application/user/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	"github.com/leoninew/pomelo-orbit/internal/config"
	databasetx "github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/external/cloudflare"
	googleclient "github.com/leoninew/pomelo-orbit/internal/infrastructure/external/google"
	llmclient "github.com/leoninew/pomelo-orbit/internal/infrastructure/external/openai"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/external/traefik"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/external/turnstile"
	orbitmcpclient "github.com/leoninew/pomelo-orbit/internal/infrastructure/mcp/orbit"
	dockerrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/docker"

	environmentrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/environment"
	sshrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/ssh"

	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/envfile"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/executionlog"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/repositorysource"
	queuedispatch "github.com/leoninew/pomelo-orbit/internal/queue/dispatch"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
	taskrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/task"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func NewHTTPServer(cfg config.Config, logger *slog.Logger, database *sql.DB, taskRepo taskrepo.Repository, nodeId string) (transporthttp.Server, error) {
	deps, err := newHTTPServerDependencies(cfg, logger, database, taskRepo, nodeId)
	if err != nil {
		return transporthttp.Server{}, err
	}
	return transporthttp.New(cfg, logger, deps), nil
}

type applicationServices struct {
	AuthService                  authsvc.Service
	GoogleAuthService            authsvc.GoogleService
	RoleService                  rolesvc.Service
	UserService                  usersvc.Service
	ProjectService               projectsvc.Service
	ProjectHandoverService       handoversvc.Service
	ProjectInitializationService projectinitializationsvc.Service
	SettingsService              settingssvc.Service
	CredentialService            credentialsvc.Service
	ArtifactRegistryService      artifactregistrysvc.Service
	EnvironmentService           environmentsvc.Service
	EnvironmentTerminalService   *environmentsvc.TerminalService
	EnvironmentTerminalRunner    environmentport.TerminalRunner
	RepositoryService            repositorysvc.Service
	PipelineService              pipelinesvc.Service
	PipelineRunService           pipelinerunsvc.Service
	RouteService                 routesvc.Service
	ApplicationService           applicationsvc.Service
	ServiceService               servicesvc.Service
	ServiceCopyService           servicesvc.CopyService
	DeploymentService            deploymentsvc.Service
	ServiceStatusCheck           *deploymentsvc.StatusCheckService
	DialogueService              dialoguesvc.Service
	GatewayService               gatewaysvc.Service
	DNSService                   dnssvc.Service
}

func newOrbitMCPServer(actorUserId string, projectId string, services applicationServices, logger *slog.Logger, options dialogueport.SessionOptions) (*mcp.Server, error) {
	deps := newOrbitMCPDependencies(services, logger)
	deps.Transport = orbitmcp.TransportInMemory
	deps.ActorUserId = actorUserId
	deps.SelectedProjectId = projectId
	deps.ScopeFixed = true
	var sets []orbitmcp.Toolset
	if options.Toolsets != nil {
		sets = make([]orbitmcp.Toolset, len(options.Toolsets))
		for i, set := range options.Toolsets {
			sets[i] = orbitmcp.Toolset(set)
		}
	}
	return orbitmcp.NewServer(deps, orbitmcp.SessionOptions{Toolsets: sets, ReadOnly: options.ReadOnly})
}

func newOrbitMCPDependencies(services applicationServices, logger *slog.Logger) orbitmcp.Dependencies {
	return orbitmcp.Dependencies{
		Logger:             logger,
		Project:            services.ProjectService,
		Repository:         services.RepositoryService,
		Credential:         services.CredentialService,
		ArtifactRegistry:   services.ArtifactRegistryService,
		Pipeline:           services.PipelineService,
		PipelineRun:        services.PipelineRunService,
		Application:        services.ApplicationService,
		Service:            services.ServiceService,
		ServiceCopy:        services.ServiceCopyService,
		ServiceStatusCheck: services.ServiceStatusCheck,
		Deployment:         services.DeploymentService,
		Environment:        services.EnvironmentService,
		Gateway:            services.GatewayService,
		DNS:                services.DNSService,
		Route:              services.RouteService,
	}
}

func newApplicationServices(cfg config.Config, logger *slog.Logger, database *sql.DB, taskRepo taskrepo.Repository, nodeId string) applicationServices {
	stores := newDomainStores(database, cfg.Jwt.SecretKey)
	tokenService := jwt.NewTokenService(cfg.Jwt.SecretKey)
	taskService := tasksvc.New(taskRepo, cfg.Worker.MaxAttempts, nodeId)
	pipelineRunDispatcher := queuedispatch.NewPipelineRunDispatcher(taskService)
	deploymentDispatcher := queuedispatch.NewDeploymentDispatcher(taskService)
	authService := authsvc.New(stores.user, stores.auth, tokenService, logger, cfg.Jwt.SecretKey)
	transactionRunner := databasetx.NewTransactionRunner(database)
	var googleProvider authport.GoogleProvider
	if cfg.Google.ClientId != "" {
		googleProvider = googleclient.New(cfg.Google)
	}
	googleAuthService := authsvc.NewGoogle(authService, googleProvider, transactionRunner)
	credentialService := credentialsvc.New(stores.project, stores.credential, cfg.Jwt.SecretKey)
	pipelineLogStore := executionlog.Store{}
	deploymentLogStore := executionlog.NewDeploymentStore(cfg.Logging.DeploymentRoot)
	dockerPathResolver := dockerDaemonPathResolver()
	localRuntime, runtime := newDeploymentRuntime(dockerPathResolver)
	localDisplay := localEnvironmentDisplay(nodeId)
	environmentService := environmentsvc.New(stores.environment, stores.project, stores.environmentCredential, cfg.Jwt.SecretKey, environmentrunner.NewProber(localRuntime, sshrunner.NewEnvironmentProber()), logger).
		WithLocalDisplay(localDisplay).
		WithTransactionRunner(transactionRunner)
	projectService := projectsvc.New(stores.project, stores.user)
	pipelineWorkspace := newPipelineWorkspace(cfg, stores, dockerPathResolver, nodeId)
	localSource := repositorysource.New(dockerPathResolver)
	targetResolver := environmentsvc.NewTargetResolver(stores.environment, stores.environmentCredential, cfg.Jwt.SecretKey, nodeId)
	routeManager := traefik.NewRouteManager(targetResolver, runtime, routeSyncTimeouts(cfg.Route))
	applicationService := applicationsvc.New(stores.project, stores.application, stores.service).
		WithArtifactReaders(stores.artifactRegistry, stores.artifactRegistry).
		WithTransactionRunner(transactionRunner)
	serviceService := servicesvc.New(stores.project, stores.application, stores.service, stores.deployment).
		WithTransactionRunner(transactionRunner)
	routeService := routesvc.New(
		stores.project,
		stores.application,
		stores.service,
		stores.route,
		stores.gateway,
		routeManager,
		traefik.MkcertGenerator{},
		routeManager,
		routeSyncTimeouts(cfg.Route),
	).WithDNSConfigReader(stores.dns)
	gatewayCore := gatewaysvc.New(
		stores.project,
		stores.environment,
		stores.application,
		stores.gateway,
		stores.service,
		stores.deployment,
		serviceService,
		transactionRunner,
	).
		WithStaticConfigPath(cfg.TraefikConfigPath()).
		WithApplicationDefinitions(applicationService).
		WithDNSConfigReader(stores.dns)
	projectInitializationService := projectinitializationsvc.New(projectService, environmentService, gatewayCore, cfg.ProjectInitialization, localDisplay).
		WithDNSConfig(stores.dns, transactionRunner)
	deploymentService := deploymentsvc.NewCommandService(
		stores.project,
		stores.application,
		stores.service,
		stores.deployment,
		deploymentDispatcher,
		logger,
		targetResolver,
		runtime,
		deploymentLogStore,
		dockerrunner.NewContainerLogs(runtime),
		gatewayCore,
		serviceService,
		transactionRunner,
		dockerrunner.NewRuntimeInspector(runtime),
		dockerrunner.Commands{},
	).
		WithDNSConfigReader(stores.dns).
		WithRegistryAuth(stores.artifactRegistry, stores.credential, cfg.Jwt.SecretKey)
	gatewayService := gatewayCore
	pipelineService := pipelinesvc.New(stores.project, stores.pipeline, stores.pipelineRun, stores.application, stores.repository, stores.artifactRegistry, logger).
		WithTransactionRunner(transactionRunner)
	pipelineRunService := pipelinerunsvc.New(
		stores.artifactRegistry,
		stores.artifactRegistry,
		stores.project,
		stores.repository,
		stores.pipeline,
		stores.pipelineRun,
		stores.application,
		stores.environment,
		targetResolver,
		transactionRunner,
		pipelineRunDispatcher,
		pipelineWorkspace,
		logger,
		pipelineLogStore,
	).WithRemoteRuntime(sshrunner.NewPipelineRuntime())
	projectHandoverService := handoversvc.New(
		projectService,
		environmentService,
		applicationService,
		serviceService,
		routeService,
		gatewayService,
		pipelineService,
		pipelineRunService,
		deploymentService,
		cfg.Jwt.SecretKey,
	).WithTransactionRunner(transactionRunner).WithDNSStore(stores.dns)

	terminalService := environmentsvc.NewTerminalService(environmentService)
	services := applicationServices{
		AuthService:                  authService,
		GoogleAuthService:            googleAuthService,
		RoleService:                  rolesvc.New(stores.role, stores.user),
		UserService:                  usersvc.New(stores.user, stores.role, projectService).WithTransactionRunner(transactionRunner),
		ProjectService:               projectService,
		ProjectHandoverService:       projectHandoverService,
		ProjectInitializationService: projectInitializationService,
		SettingsService:              settingssvc.New(cfg.Runtime, envfile.NewStore(cfg.Runtime.OverridePath())),
		CredentialService:            credentialService,
		ArtifactRegistryService:      artifactregistrysvc.New(stores.project, stores.artifactRegistry).WithArtifacts(stores.artifactRegistry),
		EnvironmentService:           environmentService,
		EnvironmentTerminalService:   terminalService,
		EnvironmentTerminalRunner:    runtime,
		RepositoryService: repositorysvc.New(
			stores.project,
			stores.credential,
			stores.repository,
			localSource,
			logger,
		),
		PipelineService:    pipelineService,
		PipelineRunService: pipelineRunService,
		RouteService:       routeService,
		ApplicationService: applicationService,
		ServiceService:     serviceService,
		ServiceCopyService: servicesvc.NewCopyService(serviceService, applicationService, environmentService).WithTransactionRunner(transactionRunner),
		DeploymentService:  deploymentService,
		ServiceStatusCheck: deploymentsvc.NewStatusCheckService(stores.project, stores.service, targetResolver, dockerrunner.NewInventory(runtime)),
		GatewayService:     gatewayService,
		DNSService:         dnssvc.New(stores.project, stores.gateway, stores.dns, stores.dns, cloudflare.New()),
	}
	services.DialogueService = dialoguesvc.New(
		stores.project,
		stores.dialogue,
		transactionRunner,
		cfg.LLM.MaxToolCallRounds,
		llmclient.New(cfg.LLM),
		orbitmcpclient.NewFactory(func(actorUserId string, projectId string, options dialogueport.SessionOptions) (*mcp.Server, error) {
			return newOrbitMCPServer(actorUserId, projectId, services, logger, options)
		}),
	)
	return services
}

func newHTTPServerDependencies(cfg config.Config, logger *slog.Logger, database *sql.DB, taskRepo taskrepo.Repository, nodeId string) (routes.Dependencies, error) {
	services := newApplicationServices(cfg, logger, database, taskRepo, nodeId)
	var mcpHandler http.Handler
	if cfg.MCP.HTTP.Enabled {
		var err error
		httpMCPDeps := newOrbitMCPDependencies(services, logger)
		httpMCPDeps.Transport = orbitmcp.TransportHTTP
		mcpHandler, err = orbitmcp.NewHTTPHandler(
			httpMCPDeps,
			func(ctx context.Context, rawToken string) (string, error) {
				authenticated, err := services.AuthService.AuthenticateMCPAccessToken(ctx, rawToken)
				if err != nil {
					return "", err
				}
				return authenticated.User.Id, nil
			},
			orbitmcp.HTTPHandlerOptions{
				SessionTimeout:   cfg.MCP.HTTP.SessionTimeout,
				AllowedPublicURL: cfg.Server.PublicUrl,
				AllowedOrigins:   cfg.Server.CorsAllowedOrigins,
				Logger:           logger,
			},
		)
		if err != nil {
			return routes.Dependencies{}, err
		}
	}
	return routes.Dependencies{
		Authenticator:                security.New(logger, services.AuthService),
		AuthService:                  services.AuthService,
		GoogleAuthService:            services.GoogleAuthService,
		RoleService:                  services.RoleService,
		UserService:                  services.UserService,
		ProjectService:               services.ProjectService,
		ProjectHandoverService:       services.ProjectHandoverService,
		ProjectInitializationService: services.ProjectInitializationService,
		SettingsService:              services.SettingsService,
		CredentialService:            services.CredentialService,
		ArtifactRegistryService:      services.ArtifactRegistryService,
		EnvironmentService:           services.EnvironmentService,
		EnvironmentTerminalService:   services.EnvironmentTerminalService,
		EnvironmentTerminalRunner:    services.EnvironmentTerminalRunner,
		RepositoryService:            services.RepositoryService,
		PipelineService:              services.PipelineService,
		PipelineRunService:           services.PipelineRunService,
		RouteService:                 services.RouteService,
		ApplicationService:           services.ApplicationService,
		ServiceService:               services.ServiceService,
		ServiceCopyService:           services.ServiceCopyService,
		DeploymentService:            services.DeploymentService,
		ServiceStatusCheck:           services.ServiceStatusCheck,
		DialogueService:              services.DialogueService,
		GatewayService:               services.GatewayService,
		DNSService:                   services.DNSService,
		TurnstileVerifier:            turnstile.NewVerifier(cfg.Turnstile),
		MCPHandler:                   mcpHandler,
	}, nil
}
