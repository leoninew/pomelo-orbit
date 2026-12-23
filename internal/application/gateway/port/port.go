package port

import (
	"context"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// ProjectReader is the membership read surface required by gateway operations.
type ProjectReader interface {
	Project(ctx context.Context, id string) (model.Project, error)
	IsProjectMember(ctx context.Context, projectId string, userId string) (bool, error)
}

// TransactionRunner groups Gateway resource creation into one database unit of
// work while reusing an existing request transaction when present.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}

// ApplicationStore is the narrow application/version persistence surface used by gateway.
type ApplicationStore interface {
	Application(ctx context.Context, projectId string, id string) (model.Application, error)
	ApplicationByProjectAndName(ctx context.Context, projectId string, name string) (model.Application, error)
	ApplicationByProjectAndCode(ctx context.Context, projectId string, code string) (model.Application, error)
	CreateApplication(ctx context.Context, app model.Application) error
	UpdateApplication(ctx context.Context, projectId string, app model.Application) error
	DeleteApplication(ctx context.Context, projectId string, id string) error
	Version(ctx context.Context, projectId string, id string) (model.Version, error)
	CreateVersion(ctx context.Context, projectId string, version model.Version) error
	VersionComponentsByVersion(ctx context.Context, projectId string, versionId string) ([]model.VersionComponent, error)
	VersionComponentsByVersions(ctx context.Context, projectId string, versionIds []string) (map[string][]model.VersionComponent, error)
	ReplaceVersionComponents(ctx context.Context, projectId string, versionId string, components []model.VersionComponent) error
}

// ConfigStore persists gateway configuration and resolves the active gateway.
type ConfigStore interface {
	GatewayConfig(ctx context.Context, applicationId string) (model.GatewayConfig, error)
	GatewayConfigByProject(ctx context.Context, projectId string) (model.GatewayConfig, error)
	UpsertGatewayConfig(ctx context.Context, cfg model.GatewayConfig) error
	ReplaceGatewayVersionBindings(ctx context.Context, applicationId string, bindings []model.GatewayVersionBinding) error
	DeleteGatewayConfig(ctx context.Context, applicationId string) error
}

// DNSConfigReader reads project-scoped DNS credentials to check DNS-01 readiness.
type DNSConfigReader interface {
	DNSConfigByProject(ctx context.Context, projectId string) (model.ProjectDNSConfig, error)
}

// EnvironmentStore persists and loads the project's gateway environment binding.
type EnvironmentStore interface {
	EnvironmentByProject(ctx context.Context, projectId string) (model.Environment, error)
	BindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)
	UnbindGatewayApplication(ctx context.Context, environmentId string, gatewayApplicationId string) (bool, error)
}

// ServiceStore reads and updates gateway-related service bindings and component overlays.
type ServiceStore interface {
	ListServicesByApplication(ctx context.Context, projectId string, applicationId string) ([]model.Service, error)
	ListServicesByProjectAndKindAndStatus(ctx context.Context, projectId string, applicationKind string, status string) ([]model.ServiceListItem, error)
	ServiceComponentsByService(ctx context.Context, projectId string, serviceId string) ([]model.ServiceComponent, error)
	ServiceComponentsByServices(ctx context.Context, projectId string, serviceIds []string) (map[string][]model.ServiceComponent, error)
	UpdateServiceConfiguration(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error
}

// DeploymentReader checks whether a managed gateway service has an active deployment.
type DeploymentReader interface {
	HasActiveDeployment(ctx context.Context, projectId string, serviceId string) (bool, error)
}

// ApplicationDefinitions manages Gateway Application definitions across handover and removal flows.
type ApplicationDefinitions interface {
	ApplicationDefinitionForUser(ctx context.Context, userId, projectId, applicationId string) (applicationdto.ApplicationDefinition, error)
	CreateApplicationFromDefinition(ctx context.Context, userId, projectId string, input applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error)
	RemoveApplication(ctx context.Context, userId, projectId, applicationId string) error
}

// ServiceDomain manages Gateway runtime Service creation, definition transfer, and removal.
type ServiceDomain interface {
	CreateService(ctx context.Context, userId string, projectId string, input servicedto.ServiceCreateInput) (servicedto.ServiceView, error)
	ServiceDefinitionForUser(ctx context.Context, userId, projectId, serviceId string) (servicedto.ServiceDefinition, error)
	CreateServiceFromDefinition(ctx context.Context, userId, projectId string, input servicedto.ServiceDefinition) (servicedto.ServiceView, error)
	RemoveService(ctx context.Context, userId, projectId, serviceId string) error
}
