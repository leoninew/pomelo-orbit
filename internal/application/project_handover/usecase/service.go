package handoversvc

import (
	"context"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const handoverPageSize = 10_000

// TransactionRunner groups a handover import write sequence inside a single database transaction.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}

type projectDomain interface {
	LoadForUser(context.Context, string, string) (model.Project, error)
	CreateFromDefinition(context.Context, string, projectdto.ProjectDefinition) (model.Project, error)
}

type environmentDomain interface {
	TargetDefinitionForUser(context.Context, string, string) (environmentdto.TargetDefinition, error)
	SaveTargetDefinitionForHandover(context.Context, string, string, environmentdto.TargetDefinition) (environmentdto.TargetDefinition, error)
}

type applicationDomain interface {
	ListApplications(context.Context, string, string, int, int, string, string) (repository.Page[model.Application], error)
	ApplicationDefinitionForUser(context.Context, string, string, string) (applicationdto.ApplicationDefinition, error)
	CreateApplicationFromDefinition(context.Context, string, string, applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error)
	RemoveApplication(context.Context, string, string, string) error
}

type serviceDomain interface {
	ListServices(context.Context, string, servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error)
	ServiceDefinitionForUser(context.Context, string, string, string) (servicedto.ServiceDefinition, error)
	CreateServiceFromDefinition(context.Context, string, string, servicedto.ServiceDefinition) (servicedto.ServiceView, error)
	RemoveService(context.Context, string, string, string) error
}

type routeDomain interface {
	ListAllRoutes(context.Context, string, string) ([]model.Route, error)
	CreateRouteFromDefinition(context.Context, string, string, routedto.RouteDefinitionInput) (model.Route, error)
	RemoveRoute(context.Context, string, string, string) error
}

type gatewayDomain interface {
	ListGateways(context.Context, string, string, int, int, string) (repository.Page[gatewaydto.GatewayView], error)
	GatewayDefinitionForUser(context.Context, string, string, string) (gatewaydto.GatewayDefinition, error)
	CreateGatewayFromDefinition(context.Context, string, string, gatewaydto.GatewayDefinition) (gatewaydto.GatewayDefinition, error)
	RemoveGateway(context.Context, string, string, string) error
}

type pipelineDomain interface {
	EnsureNoCDConfigurationReferences(context.Context, string, string) error
}

type pipelineRunDomain interface {
	EnsureNoCDConfigurationReferences(context.Context, string, string) error
}

type deploymentDomain interface {
	ClearProjectDeploymentHistory(context.Context, string, string) error
}

type dnsDomain interface {
	DNSConfigByProject(context.Context, string) (model.ProjectDNSConfig, error)
	UpsertDNSConfig(context.Context, model.ProjectDNSConfig) error
	DeleteDNSConfig(context.Context, string) error
	ListEnabledZones(context.Context, string) ([]model.ProjectDNSZone, error)
	EnableZone(context.Context, string, string, string) error
	DisableZone(context.Context, string, string) error
}

// Service is an application-layer coordinator. All persistent reads and
// writes go through the business domains; it owns only package format and
// source-to-target identity mapping.
type Service struct {
	project           projectDomain
	environment       environmentDomain
	application       applicationDomain
	service           serviceDomain
	route             routeDomain
	gateway           gatewayDomain
	dns               dnsDomain
	pipeline          pipelineDomain
	pipelineRun       pipelineRunDomain
	deployment        deploymentDomain
	transactionRunner TransactionRunner
	secretKey         string
}

func New(project projectDomain, environment environmentDomain, application applicationDomain, service serviceDomain, route routeDomain, gateway gatewayDomain, pipeline pipelineDomain, pipelineRun pipelineRunDomain, deployment deploymentDomain, secretKey string) Service {
	return Service{
		project:     project,
		environment: environment,
		application: application,
		service:     service,
		route:       route,
		gateway:     gateway,
		pipeline:    pipeline,
		pipelineRun: pipelineRun,
		deployment:  deployment,
		secretKey:   secretKey,
	}
}

func (s Service) WithTransactionRunner(runner TransactionRunner) Service {
	s.transactionRunner = runner
	return s
}

func (s Service) WithDNSStore(store dnsDomain) Service {
	s.dns = store
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transactionRunner != nil {
		return s.transactionRunner.RunInTransaction(ctx, fn)
	}
	return fn(ctx)
}
