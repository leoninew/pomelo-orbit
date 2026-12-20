package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// ServiceReader provides runtime service binding queries to other domains.
type ServiceReader interface {
	DirectoryServices(ctx context.Context, projectId string) ([]model.Service, error)
	ListServicesByApplication(ctx context.Context, projectId string, applicationId string) ([]model.Service, error)
	ListServicesByVersion(ctx context.Context, projectId string, versionId string) ([]model.Service, error)
	ListServicesByProject(ctx context.Context, projectId string, applicationId string, status string, search string, page int, perPage int) (Page[model.ServiceListItem], error)
	ListServicesByProjectAndKindAndStatus(ctx context.Context, projectId string, applicationKind string, status string) ([]model.ServiceListItem, error)
	ServiceListItem(ctx context.Context, projectId string, id string) (model.ServiceListItem, error)
	ServiceByProjectAndCode(ctx context.Context, projectId string, code string) (model.Service, error)
	Service(ctx context.Context, projectId string, id string) (model.Service, error)
	ServiceEnvByService(ctx context.Context, projectId string, serviceId string) ([]model.ServiceEnv, error)
	ServiceEnvByServices(ctx context.Context, projectId string, serviceIds []string) (map[string][]model.ServiceEnv, error)
	ServiceComponentsByService(ctx context.Context, projectId string, serviceId string) ([]model.ServiceComponent, error)
	ServiceComponentsByServices(ctx context.Context, projectId string, serviceIds []string) (map[string][]model.ServiceComponent, error)
	ServiceComponent(ctx context.Context, projectId string, id string) (model.ServiceComponent, error)
}

// ServiceStore persists runtime service bindings.
type ServiceStore interface {
	SetServiceCurrentDeployment(ctx context.Context, projectId, id, deploymentId string) error
	UpdateServiceDeploymentResult(ctx context.Context, projectId, id, deploymentId, status string, versionId *string) (bool, error)
	ReconcileServiceAfterCancellation(ctx context.Context, projectId, id, deploymentId, status string) (bool, error)
	UpdateServiceDeploymentDirectory(ctx context.Context, projectId, id, directory string, targetRevision int64) error
	BindServiceRuntimeDirectory(ctx context.Context, projectId, id, deploymentId, directory string, targetRevision int64) (bool, error)
	ServiceReader
	CreateServiceWithComponents(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error
	UpdateServiceConfiguration(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error
	ReplaceServiceEnv(ctx context.Context, projectId string, serviceId string, env []model.ServiceEnv) error
	UpdateServiceComponentOverlay(ctx context.Context, projectId string, component model.ServiceComponent) error
	DeleteService(ctx context.Context, projectId string, id string) error
	UpdateServiceStatus(ctx context.Context, projectId string, id string, status string) error
	UpdateServiceObservedStatus(ctx context.Context, baseline model.Service, environmentId string, targetRevision int64, status string) (bool, error)
}
