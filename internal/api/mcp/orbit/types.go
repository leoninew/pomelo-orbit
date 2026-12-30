// Package orbit exposes Pomelo Orbit use cases as MCP tools.
package orbit

import (
	"context"
	"log/slog"
	"time"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	applicationsvc "github.com/leoninew/pomelo-orbit/internal/application/application/usecase"
	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	artifactregistrysvc "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/usecase"
	credentialsvc "github.com/leoninew/pomelo-orbit/internal/application/credential/usecase"
	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentsvc "github.com/leoninew/pomelo-orbit/internal/application/deployment/usecase"
	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnssvc "github.com/leoninew/pomelo-orbit/internal/application/dns/usecase"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewaysvc "github.com/leoninew/pomelo-orbit/internal/application/gateway/usecase"
	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	pipelinesvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline/usecase"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunsvc "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/usecase"
	projectsvc "github.com/leoninew/pomelo-orbit/internal/application/project/usecase"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	repositorysvc "github.com/leoninew/pomelo-orbit/internal/application/repository/usecase"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	routesvc "github.com/leoninew/pomelo-orbit/internal/application/route/usecase"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	servicesvc "github.com/leoninew/pomelo-orbit/internal/application/service/usecase"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// Transport identifiers recorded in structured MCP audit logs.
const (
	TransportHTTP     = "http"
	TransportStdio    = "stdio"
	TransportInMemory = "inmemory"
	TransportUnknown  = "unknown"
)

// Dependencies is the MCP adapter's complete application boundary. The
// concrete services are composed in bootstrap; tool handlers never see stores
// or infrastructure implementations.
type Dependencies struct {
	Logger             *slog.Logger
	Transport          string
	ActorUserId        string
	ActorAuthenticator ActorAuthenticator
	SelectedProjectId  string
	ScopeFixed         bool
	Project            ProjectService
	Repository         RepositoryService
	Credential         CredentialService
	ArtifactRegistry   ArtifactRegistryService
	Pipeline           PipelineService
	PipelineRun        PipelineRunService
	Application        ApplicationService
	Service            ServiceService
	ServiceCopy        ServiceCopyService
	ServiceStatusCheck ServiceStatusCheck
	Deployment         DeploymentService
	Environment        EnvironmentService
	Gateway            GatewayService
	DNS                DNSService
	Route              RouteService
}

// ActorAuthenticator validates the configured stdio credential before every
// tool invocation. Fixed in-process callers supply ActorUserId directly.
type ActorAuthenticator func(context.Context) (string, error)

type ProjectService interface {
	LoadForUser(context.Context, string, string) (model.Project, error)
	ListByMember(context.Context, string) ([]model.Project, error)
}

type RepositoryService interface {
	ListRepositories(context.Context, string, string, int, int, string) (repository.Page[model.Repository], error)
	RepositoryForUser(context.Context, string, string, string) (repositorydto.RepositoryDetail, error)
	CreateRepository(context.Context, string, repositorydto.RepositoryCreateInput) (repositorydto.RepositoryDetail, error)
	UpdateRepository(context.Context, string, string, string, repositorydto.RepositoryUpdateInput) (repositorydto.RepositoryDetail, error)
	DeleteRepository(context.Context, string, string, string) error
}

type CredentialService interface {
	ListCredentials(context.Context, string, string, int, int, string, string) (repository.Page[model.Credential], error)
	CredentialForUser(context.Context, string, string, string) (model.Credential, error)
}

type ArtifactRegistryService interface {
	List(context.Context, string, string, int, int, string) (repository.Page[model.ArtifactRegistry], error)
	Get(context.Context, string, string, string) (model.ArtifactRegistry, error)
	Create(context.Context, string, string, artifactregistrydto.CreateInput) (model.ArtifactRegistry, error)
	Update(context.Context, string, string, string, artifactregistrydto.UpdateInput) (model.ArtifactRegistry, error)
	Delete(context.Context, string, string, string) error
}

type PipelineService interface {
	ListPipelineStageTemplates(context.Context, string, string, int, int, string) (repository.Page[pipelinedto.PipelineStageTemplateDetail], error)
	PipelineStageTemplateForUser(context.Context, string, string, string) (pipelinedto.PipelineStageTemplateDetail, error)
	CreatePipelineStageTemplate(context.Context, string, pipelinedto.PipelineStageTemplateCreateInput) (pipelinedto.PipelineStageTemplateDetail, error)
	UpdatePipelineStageTemplate(context.Context, string, string, string, pipelinedto.PipelineStageTemplateUpdateInput) (pipelinedto.PipelineStageTemplateDetail, error)
	DeletePipelineStageTemplate(context.Context, string, string, string) error
	ListPipelines(context.Context, string, string, string, int, int, string) (repository.Page[pipelinedto.PipelineDetail], error)
	PipelineForUser(context.Context, string, string, string) (pipelinedto.PipelineDetail, error)
	CreatePipeline(context.Context, string, pipelinedto.PipelineCreateInput) (pipelinedto.PipelineDetail, error)
	UpdatePipeline(context.Context, string, string, string, pipelinedto.PipelineUpdateInput) (pipelinedto.PipelineDetail, error)
	DeletePipeline(context.Context, string, string, string) error
	InstantiatePipeline(context.Context, string, string, string, pipelinedto.PipelineInstantiateInput) (pipelinedto.PipelineDetail, error)
	ImportPipelineStage(context.Context, string, string, string, pipelinedto.PipelineStageImportInput) (pipelinedto.PipelineDetail, error)
	UpdatePipelineStageNode(context.Context, string, string, string, string, pipelinedto.PipelineStageNodeUpdateInput) (pipelinedto.PipelineDetail, error)
	DeletePipelineStageNode(context.Context, string, string, string, string) (pipelinedto.PipelineDetail, error)
	PipelineTemplateUpdatePreviewForUser(context.Context, string, string, string) (pipelinedto.PipelineTemplateUpdatePreview, error)
	ApplyPipelineTemplateUpdate(context.Context, string, string, string, pipelinedto.PipelineTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error)
	PipelineStageTemplateUpdatePreview(context.Context, string, string, string, string) (pipelinedto.PipelineStageTemplateUpdatePreview, error)
	ApplyPipelineStageTemplateUpdate(context.Context, string, string, string, string, pipelinedto.PipelineStageTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error)
	PipelineSnapshotForUser(context.Context, string, string, string) (pipelinedto.PipelineSnapshotDetail, error)
}

type PipelineRunService interface {
	ListPipelineRuns(context.Context, string, pipelinerundto.PipelineRunListInput) (repository.Page[pipelinerundto.PipelineRunDetail], error)
	PipelineRunForUser(context.Context, string, string, string) (pipelinerundto.PipelineRunDetail, error)
	ListPipelineRunOutputs(context.Context, string, string, string) (pipelinerundto.PipelineRunOutputs, error)
	ListArtifacts(context.Context, string, pipelinerundto.ArtifactListInput) (repository.Page[model.RegistryArtifact], error)
	ArtifactForUser(context.Context, string, string, string) (model.RegistryArtifact, error)
	SharedArtifactForUser(context.Context, string, string) (model.RegistryArtifact, error)
	DeletePipelineRun(context.Context, string, string, string) error
	TriggerPipeline(context.Context, string, string, string, string) (pipelinerundto.PipelineRunDetail, error)
	RetryPipelineRun(context.Context, string, string, string) (pipelinerundto.PipelineRunDetail, error)
	CancelPipelineRun(context.Context, string, string, string) (pipelinerundto.PipelineRunDetail, error)
	WaitPipelineRun(context.Context, string, string, string, *time.Duration) (pipelinerundto.PipelineRunWaitResult, error)
	StageLog(context.Context, string, string, string, string, int64, int) (pipelinerundto.StageLog, error)
}

type ApplicationService interface {
	UpdateApplication(context.Context, string, string, string, applicationdto.ApplicationUpdateInput) (model.Application, error)
	ForkVersion(context.Context, string, string, string, string) (applicationdto.VersionView, error)
	UnpublishVersion(context.Context, string, string, string) (applicationdto.VersionView, error)
	DeleteVersionComponent(context.Context, string, string, string, string) error
	ListApplications(context.Context, string, string, int, int, string, string) (repository.Page[model.Application], error)
	CreateApplication(context.Context, string, applicationdto.ApplicationCreateInput) (model.Application, error)
	ApplicationForUser(context.Context, string, string, string) (model.Application, error)
	RemoveApplication(context.Context, string, string, string) error
	ListVersions(context.Context, string, string, string) ([]applicationdto.VersionView, error)
	VersionForUser(context.Context, string, string, string) (applicationdto.VersionView, error)
	CreateVersion(context.Context, string, string, applicationdto.VersionCreateInput) (applicationdto.VersionView, error)
	UpdateVersion(context.Context, string, string, string, applicationdto.VersionUpdateInput) (applicationdto.VersionView, error)
	CreateVersionComponent(context.Context, string, string, string, applicationdto.VersionComponentInput) (model.VersionComponent, error)
	UpdateVersionComponentBasic(context.Context, string, string, string, string, applicationdto.VersionComponentBasicUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentIdentity(context.Context, string, string, string, string, applicationdto.VersionComponentIdentityUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentRuntime(context.Context, string, string, string, string, applicationdto.VersionComponentRuntimeUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentEndpoints(context.Context, string, string, string, string, applicationdto.VersionComponentEndpointsUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentEnv(context.Context, string, string, string, string, applicationdto.VersionComponentEnvUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentMounts(context.Context, string, string, string, string, applicationdto.VersionComponentMountsUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentDependencies(context.Context, string, string, string, string, applicationdto.VersionComponentDependenciesUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentAdvanced(context.Context, string, string, string, string, applicationdto.VersionComponentAdvancedUpdateInput) (model.VersionComponent, error)
	UpdateVersionComponentDevices(context.Context, string, string, string, string, applicationdto.VersionComponentDevicesUpdateInput) (model.VersionComponent, error)
	PublishVersion(context.Context, string, string, string) (applicationdto.VersionView, error)
	DeleteVersion(context.Context, string, string, string) error
}

type ServiceService interface {
	ListServices(context.Context, string, servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error)
	DeleteService(context.Context, string, string, string) error
	ListServicesByApplication(context.Context, string, string, string) ([]model.Service, error)
	GetService(context.Context, string, string, string) (servicedto.ServiceView, error)
	GetServiceComponent(context.Context, string, string, string, string) (servicedto.ServiceComponentDetail, error)
	CreateService(context.Context, string, string, servicedto.ServiceCreateInput) (servicedto.ServiceView, error)
	UpdateServiceComponentOverlay(context.Context, string, string, string, string, servicedto.ServiceComponentOverlayInput) (model.ServiceComponent, error)
	UpdateServiceEnv(context.Context, string, string, string, servicedto.ServiceEnvUpdateInput) (servicedto.ServiceView, error)
	UpdateServiceBasic(context.Context, string, string, string, servicedto.ServiceBasicUpdateInput) (servicedto.ServiceView, error)
}

type ServiceCopyService interface {
	Copy(context.Context, string, string, string, servicedto.ServiceCopyInput) (model.Service, error)
}

type ServiceStatusCheck interface {
	PreviewServiceStatusCheck(context.Context, string, string) (deploymentdto.ServiceStatusCheckPreview, error)
	ConfirmServiceStatusCheck(context.Context, string, string, string, string) (string, error)
}

type DeploymentService interface {
	PreviewVersion(context.Context, string, string, string, deploymentdto.PreviewComposeInput) (string, error)
	ListDeployments(context.Context, string, deploymentdto.DeploymentListInput) (repository.Page[model.Deployment], error)
	CancelDeployment(context.Context, string, string, string) (model.Deployment, error)
	PreviewService(context.Context, string, string, string, deploymentdto.PreviewComposeInput) (string, error)
	DeployService(context.Context, string, string, string, deploymentdto.DeployServiceInput) (deploymentdto.DeployServiceResult, error)
	StopApplication(context.Context, string, string, string, deploymentdto.ServiceTargetInput) (string, error)
	RestartApplication(context.Context, string, string, string, deploymentdto.ServiceTargetInput) (string, error)
	DeploymentForUser(context.Context, string, string, string) (model.Deployment, error)
	DeploymentLog(context.Context, string, string, string, int) (deploymentdto.DeploymentLog, error)
	WaitDeployment(context.Context, string, string, string, *time.Duration) (deploymentdto.DeploymentWaitResult, error)
	ResolveRuntimeTarget(context.Context, string, string, string, bool) (deploymentdto.RuntimeTarget, error)
	RuntimeDoctor(context.Context, *deploymentdto.RuntimeTarget) (map[string]any, error)
	RuntimeComposeConfig(context.Context, deploymentdto.RuntimeTarget) (deploymentdto.RuntimeTextResult, error)
	RuntimeComposePS(context.Context, deploymentdto.RuntimeTarget) (deploymentdto.RuntimeComposePSResult, error)
	RuntimeComposeLogs(context.Context, deploymentdto.RuntimeTarget, int, string, []string) (deploymentdto.RuntimeTextResult, error)
	RuntimeContainerInspect(context.Context, deploymentdto.RuntimeTarget, string) (deploymentdto.RuntimeInspectResult, error)
	RuntimeNetworkInspect(context.Context, deploymentdto.RuntimeTarget, string) (deploymentdto.RuntimeInspectResult, error)
	RuntimeHTTPProbe(context.Context, deploymentdto.RuntimeTarget, string, int, string) (deploymentdto.RuntimeTextResult, error)
	VerifyDeployment(context.Context, string, string, string, string, deploymentdto.DeploymentVerificationInput) (deploymentdto.DeploymentVerificationResult, error)
}

type EnvironmentService interface {
	EnvironmentForUser(context.Context, string, string) (environmentdto.View, error)
	UpdateEnvironmentForUser(context.Context, string, string, environmentdto.UpdateEnvironmentInput) (environmentdto.View, error)
	CreateAccessForUser(context.Context, string, string, environmentdto.CreateAccessInput) (environmentdto.View, error)
	UpdateAccessForUser(context.Context, string, string, string, environmentdto.UpdateAccessInput) (environmentdto.View, error)
	DeleteAccessForUser(context.Context, string, string, string) (environmentdto.View, error)
	ActivateAccessForUser(context.Context, string, string, string) (environmentdto.View, error)
	ProbeForUser(context.Context, string, string, string) (environmentdto.View, error)
}

type GatewayService interface {
	ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error)
	GatewayForUser(context.Context, string, string, string) (gatewaydto.GatewayView, error)
	UpdateGateway(context.Context, string, string, string, gatewaydto.GatewayUpdateInput) (gatewaydto.GatewayView, error)
	ProvisionGateway(context.Context, string, gatewaydto.ProvisionGatewayInput) (gatewaydto.ProvisionGatewayResult, error)
}

type RouteService interface {
	DeleteRoute(context.Context, string, string, string) error
	ListTraefikRoutes(context.Context, string, string) ([]routeport.TraefikRouter, error)
	TraefikRouteConfig(context.Context, string, string) (routedto.TraefikConfigView, error)
	CheckRouteStatus(context.Context, string, string) (routedto.RouteStatusCheckResult, error)
	ListRoutes(context.Context, string, string, int, int, string, string) (repository.Page[model.RouteView], error)
	CreateRoute(context.Context, string, string, routedto.RouteCreateInput) (model.RouteView, error)
	RouteForUser(context.Context, string, string, string) (model.RouteView, error)
	UpdateRoute(context.Context, string, string, string, routedto.RouteUpdateInput) (model.RouteView, error)
	EnableRoute(context.Context, string, string, string) (model.RouteView, error)
	DisableRoute(context.Context, string, string, string) (model.RouteView, error)
	PreviewRouteSync(context.Context, string, string, routedto.RouteSyncPreviewInput) (routedto.RouteSyncPreview, error)
	ConfirmRouteSync(context.Context, string, string, routedto.RouteSyncConfirmInput) (routedto.RouteSyncConfirmResult, error)
}

var (
	_ ProjectService          = projectsvc.Service{}
	_ RepositoryService       = repositorysvc.Service{}
	_ CredentialService       = credentialsvc.Service{}
	_ ArtifactRegistryService = artifactregistrysvc.Service{}
	_ PipelineService         = pipelinesvc.Service{}
	_ PipelineRunService      = pipelinerunsvc.Service{}
	_ ApplicationService      = applicationsvc.Service{}
	_ ServiceService          = servicesvc.Service{}
	_ ServiceCopyService      = servicesvc.CopyService{}
	_ ServiceStatusCheck      = (*deploymentsvc.StatusCheckService)(nil)
	_ DeploymentService       = deploymentsvc.Service{}
	_ EnvironmentService      = environmentsvc.Service{}
	_ GatewayService          = gatewaysvc.Service{}
	_ DNSService              = dnssvc.Service{}
	_ RouteService            = routesvc.Service{}
)

type DNSService interface {
	GetConfig(context.Context, string, string) (dnsdto.ConfigStatus, error)
	ListZones(context.Context, string, string) ([]dnsdto.Zone, error)
	ListManagedDomains(context.Context, string, string) ([]dnsdto.ManagedDomain, error)
	SetDomainEnabled(context.Context, string, string, string, bool) (dnsdto.ManagedDomain, error)
	ListRecords(context.Context, string, string, string, []string, string, int, int) (repository.Page[dnsdto.Record], error)
	CreateRecord(context.Context, string, string, string, dnsdto.CreateRecordInput) (dnsdto.Record, error)
	DeleteRecord(context.Context, string, string, string, string) error
	UpdateRecord(context.Context, string, string, string, string, dnsdto.UpdateRecordInput) (dnsdto.Record, error)
}
