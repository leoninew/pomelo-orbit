package bootstrap

import (
	"database/sql"
	"log/slog"

	dockerrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/docker"

	applicationsvc "github.com/leoninew/pomelo-orbit/internal/application/application/usecase"
	deploymentsvc "github.com/leoninew/pomelo-orbit/internal/application/deployment/usecase"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	pipelinerunsvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/usecase"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/config"
	databasetx "github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/external/traefik"
	pipelinerunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/pipeline"
	sshrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/ssh"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/executionlog"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local/repositorysource"
	"github.com/leoninew/pomelo-orbit/internal/queue/worker"
	deploymentworker "github.com/leoninew/pomelo-orbit/internal/queue/worker/handler/deployment"
	pipelinerunworker "github.com/leoninew/pomelo-orbit/internal/queue/worker/handler/pipeline_run"
)

func NewTaskRouter(database *sql.DB, cfg config.Config, logger *slog.Logger, nodeId string) *worker.Router {
	stores := newDomainStores(database, cfg.Jwt.SecretKey)
	pipelineLogStore := executionlog.Store{}
	deploymentLogStore := executionlog.NewDeploymentStore(cfg.Logging.DeploymentRoot)
	dockerPathResolver := dockerDaemonPathResolver()
	pipelineWorkspace := newPipelineWorkspace(cfg, stores, dockerPathResolver, nodeId)
	localSource := repositorysource.New(dockerPathResolver)
	transactionRunner := databasetx.NewTransactionRunner(database)
	targetResolver := environmentsvc.NewTargetResolver(stores.environment, stores.environmentCredential, cfg.Jwt.SecretKey, nodeId)
	_, runtime := newDeploymentRuntime(dockerPathResolver)
	routeManager := traefik.NewRouteManager(targetResolver, runtime, routeSyncTimeouts(cfg.Route))
	applicationService := applicationsvc.New(stores.project, stores.application).
		WithArtifactReaders(stores.artifactRegistry, stores.artifactRegistry).
		WithTransactionRunner(transactionRunner)
	pipelineRunService := pipelinerunsvc.NewExecutionService(
		stores.credential,
		stores.repository,
		stores.pipeline,
		stores.pipelineRun,
		stores.artifactRegistry,
		stores.environment,
		targetResolver,
		applicationService,
		transactionRunner,
		pipelineWorkspace,
		cfg.Jwt.SecretKey,
		logger,
		cfg.PipelineRun.ExecutionTimeout,
		cfg.Worker.PollInterval,
		pipelinerunner.DockerRunner{},
		pipelineLogStore,
		localSource,
	).WithRemoteRuntime(sshrunner.NewPipelineRuntime())
	deploymentService := deploymentsvc.NewExecutionService(
		deploymentExecutionStore{stores.application, stores.service, stores.deployment, stores.gateway, stores.dns},
		logger,
		targetResolver,
		runtime,
		deploymentLogStore,
		cfg.Worker.PollInterval,
		cfg.Deployment.ExecutionTimeout,
		cfg.Deployment.CancelTimeout,
		transactionRunner,
		routeManager,
		dockerrunner.NewInventory(runtime),
		dockerrunner.NewRuntimeInspector(runtime),
		dockerrunner.NewLifecycle(runtime),
	).WithRegistryAuth(stores.credential, cfg.Jwt.SecretKey)

	router := worker.NewRouter()
	router.Register(status.TaskTypePipelineRunExecute, pipelinerunworker.NewHandler(pipelineRunService))
	router.Register(status.TaskTypeDeploymentDeploy, deploymentworker.NewDeployHandler(deploymentService))
	router.Register(status.TaskTypeDeploymentRestart, deploymentworker.NewRestartHandler(deploymentService))
	router.Register(status.TaskTypeDeploymentStop, deploymentworker.NewStopHandler(deploymentService))
	return router
}
