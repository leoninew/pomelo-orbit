package deploymentsvc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// NewCommandService constructs the HTTP-facing command service. It keeps command
// creation and its asynchronous dispatch contract inside the deployment domain.
func NewCommandService(
	project repository.ProjectReader,
	application repository.ApplicationStore,
	service repository.ServiceStore,
	deployment repository.DeploymentStore,
	dispatcher deploymentport.Dispatcher,
	logger *slog.Logger,
	targetResolver environmentport.TargetResolver,
	runtime deploymentport.WorkspaceReader,
	logStore deploymentport.DeploymentLogs,
	containerLogs deploymentport.ContainerLogs,
	gatewayCoordinator deploymentport.GatewayDeploymentCoordinator,
	versionSelector deploymentport.ServiceVersionSelector,
	transactionRunner deploymentport.TransactionRunner,
	inspector deploymentport.RuntimeInspector,
	commands deploymentport.LifecycleCommands,
) Service {
	return Service{
		project:            project,
		application:        application,
		service:            service,
		deployment:         deployment,
		dispatcher:         dispatcher,
		logger:             logger,
		targetResolver:     targetResolver,
		runtime:            runtime,
		logStore:           logStore,
		containerLogs:      containerLogs,
		gatewayCoordinator: gatewayCoordinator,
		versionSelector:    versionSelector,
		transactionRunner:  transactionRunner,
		inspector:          inspector,
		commands:           commands,
	}
}

type preparedDeploymentPlan struct {
	service  model.Service
	version  model.Version
	plan     model.EffectiveServicePlan
	gateway  *model.GatewayConfig
	planHash string
}

func (s Service) prepareDeploymentPlan(ctx context.Context, projectId string, app model.Application, service model.Service, joinTraefikNetwork *bool) (preparedDeploymentPlan, error) {
	if s.application == nil || s.service == nil {
		return preparedDeploymentPlan{}, apperror.New(apperror.KindInternal, "deployment stores are not configured")
	}
	service, err := s.selectGatewayVersionForDeployment(ctx, projectId, app, service)
	if err != nil {
		return preparedDeploymentPlan{}, err
	}
	version, err := s.application.Version(ctx, projectId, service.VersionId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return preparedDeploymentPlan{}, apperror.New(apperror.KindNotFound, "Version "+service.VersionId+" not found")
		}
		return preparedDeploymentPlan{}, apperror.Wrap(apperror.KindInternal, "Failed to load version", err)
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return preparedDeploymentPlan{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	for _, component := range components {
		if err := validateVersionComponent(component); err != nil {
			return preparedDeploymentPlan{}, apperror.New(apperror.KindValidation, err.Error())
		}
	}
	overlays, err := s.service.ServiceComponentsByService(ctx, projectId, service.Id)
	if err != nil {
		return preparedDeploymentPlan{}, apperror.Wrap(apperror.KindInternal, "Failed to load service components", err)
	}
	env, err := s.service.ServiceEnvByService(ctx, projectId, service.Id)
	if err != nil {
		return preparedDeploymentPlan{}, apperror.Wrap(apperror.KindInternal, "Failed to load service environment", err)
	}
	plan, _, err := model.BuildEffectiveServicePlan(app, version, service, components, overlays, env, nil)
	if err != nil {
		return preparedDeploymentPlan{}, apperror.New(apperror.KindValidation, err.Error())
	}
	setPlanJoinTraefikNetwork(&plan, joinTraefikNetwork)
	gateway, err := s.gatewayForDeployment(ctx, projectId, app, plan)
	if err != nil {
		return preparedDeploymentPlan{}, err
	}
	plan.Gateway = gateway
	setPlanJoinTraefikNetwork(&plan, joinTraefikNetwork)
	dnsApiToken, err := s.gatewayDNSApiToken(ctx, projectId, plan)
	if err != nil {
		return preparedDeploymentPlan{}, err
	}
	if err := enrichGatewayPlan(&plan, dnsApiToken); err != nil {
		return preparedDeploymentPlan{}, apperror.New(apperror.KindValidation, err.Error())
	}
	planHash, err := model.EffectiveServicePlanHash(plan)
	if err != nil {
		return preparedDeploymentPlan{}, apperror.Wrap(apperror.KindInternal, "Failed to hash deployment plan", err)
	}
	return preparedDeploymentPlan{
		service:  service,
		version:  version,
		plan:     plan,
		gateway:  gateway,
		planHash: planHash,
	}, nil
}

func (s Service) deployService(ctx context.Context, userId string, projectId string, serviceId string, input deploymentdto.DeployServiceInput) (deploymentdto.DeployServiceResult, error) {
	service, app, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return deploymentdto.DeployServiceResult{}, err
	}
	pullPolicy := "missing"
	if input.PullPolicy != nil {
		pullPolicy = *input.PullPolicy
	}
	if err := validateDeploymentPullPolicy(pullPolicy); err != nil {
		return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindValidation, err.Error())
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return deploymentdto.DeployServiceResult{}, err
	}
	if input.EnvironmentTargetRevision != target.Environment.TargetRevision {
		return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindConflict, "Environment changed. Confirm the deployment directory again.")
	}
	platform := target.Environment.Platform
	directory, err := workspacepath.NormalizeServiceDirectory(input.DeploymentDirectory, platform)
	if err != nil {
		return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if input.VersionId != nil && app.Kind != status.ApplicationKindGateway {
		if s.versionSelector == nil {
			return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindInternal, "service version selector is not configured")
		}
		service, err = s.versionSelector.SelectServiceDeploymentVersion(ctx, userId, projectId, service.Id, *input.VersionId)
		if err != nil {
			return deploymentdto.DeployServiceResult{}, err
		}
	}
	if err := s.service.UpdateServiceDeploymentDirectory(ctx, projectId, service.Id, directory, target.Environment.TargetRevision); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindNotFound, "Service not found")
		}
		return deploymentdto.DeployServiceResult{}, apperror.Wrap(apperror.KindInternal, "Failed to update service deployment directory", err)
	}
	service.DeploymentDirectory, service.DirectoryTargetRevision = directory, target.Environment.TargetRevision
	prepared, err := s.prepareDeploymentPlan(ctx, projectId, app, service, input.JoinTraefikNetwork)
	if err != nil {
		return deploymentdto.DeployServiceResult{}, err
	}
	registryAuthTargets, err := s.resolveRegistryAuthTargets(ctx, prepared.plan)
	if err != nil {
		return deploymentdto.DeployServiceResult{}, err
	}
	service = prepared.service
	if s.commands == nil {
		return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindInternal, "deployment lifecycle commands are not configured")
	}
	if s.dispatcher == nil {
		return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindInternal, "deployment dispatcher is not configured")
	}
	deployment := newDeployment(projectId, app, "deploy")
	deployment.WorkingDirectory = &directory
	deployment.VersionId = &prepared.version.Id
	forceRecreate := input.ForceRecreate || isGatewayCarrier(prepared.plan)
	opts := deploymentdto.DeployOptionsJSON{
		ForceRecreate:       forceRecreate,
		PullPolicy:          pullPolicy,
		JoinTraefikNetwork:  deploymentJoinTraefikNetwork(prepared.plan),
		GatewayConfig:       cloneGatewayConfig(prepared.gateway),
		RegistryAuthTargets: registryAuthTargets,
	}
	applyDeploymentTargetSnapshot(&deployment, target, prepared.gateway)
	if err := setDeploymentOptions(&deployment, opts); err != nil {
		return deploymentdto.DeployServiceResult{}, err
	}
	deployment.ServiceId = &service.Id
	deployment.EffectivePlanHash = &prepared.planHash
	deployment.CommandText = s.commands.DeployDescription(service.Code, deploymentport.DeploySettings{PullPolicy: opts.PullPolicy, ForceRecreate: forceRecreate})
	if err := s.createCurrentDeployment(ctx, projectId, deployment); err != nil {
		return deploymentdto.DeployServiceResult{}, apperror.Wrap(apperror.KindInternal, "Failed to create deployment", err)
	}
	if err := s.dispatcher.DispatchDeploy(ctx, deploymentdto.DeployDispatchInput{ProjectId: projectId, ApplicationId: app.Id, DeploymentId: deployment.Id, ForceRecreate: forceRecreate}); err != nil {
		return deploymentdto.DeployServiceResult{}, apperror.Wrap(apperror.KindInternal, "Failed to enqueue deployment", err)
	}
	return deploymentdto.DeployServiceResult{DeploymentId: deployment.Id}, nil
}

func (s Service) stopApplication(ctx context.Context, userId string, projectId string, applicationId string, input deploymentdto.ServiceTargetInput) (string, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return "", err
	}
	service, err := s.resolveServiceTarget(ctx, projectId, app.Id, input)
	if err != nil {
		return "", err
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return "", err
	}
	location, err := lifecycleServiceLocation(target, service)
	if err != nil {
		return "", err
	}
	if s.commands == nil {
		return "", apperror.New(apperror.KindInternal, "deployment lifecycle commands are not configured")
	}
	if s.dispatcher == nil {
		return "", apperror.New(apperror.KindInternal, "deployment dispatcher is not configured")
	}
	deployment := newDeployment(projectId, app, "stop")
	deployment.WorkingDirectory = &location.Directory
	deployment.ServiceId = &service.Id
	deployment.VersionId = &service.VersionId
	options := deploymentdto.DeployOptionsJSON{RemoveVolumes: input.RemoveVolumes}
	applyDeploymentTargetSnapshot(&deployment, target, nil)
	if err := setDeploymentOptions(&deployment, options); err != nil {
		return "", err
	}
	deployment.CommandText = s.commands.StopDescription(service.Code, input.RemoveVolumes)
	if err := s.createCurrentDeployment(ctx, projectId, deployment); err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to create deployment", err)
	}
	if err := s.dispatcher.DispatchStop(ctx, deploymentdto.StopDispatchInput{ProjectId: projectId, ApplicationId: app.Id, DeploymentId: deployment.Id, RemoveVolumes: input.RemoveVolumes}); err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to enqueue deployment", err)
	}
	return deployment.Id, nil
}

func (s Service) restartApplication(ctx context.Context, userId string, projectId string, applicationId string, input deploymentdto.ServiceTargetInput) (string, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return "", err
	}
	service, err := s.resolveServiceTarget(ctx, projectId, app.Id, input)
	if err != nil {
		return "", err
	}
	target, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
	if err != nil {
		return "", err
	}
	location, err := lifecycleServiceLocation(target, service)
	if err != nil {
		return "", err
	}
	service.DeploymentDirectory, service.DirectoryTargetRevision = location.Directory, target.Environment.TargetRevision
	prepared, err := s.prepareDeploymentPlan(ctx, projectId, app, service, nil)
	if err != nil {
		return "", err
	}
	registryAuthTargets, err := s.resolveRegistryAuthTargets(ctx, prepared.plan)
	if err != nil {
		return "", err
	}
	service = prepared.service
	if s.commands == nil {
		return "", apperror.New(apperror.KindInternal, "deployment lifecycle commands are not configured")
	}
	if s.dispatcher == nil {
		return "", apperror.New(apperror.KindInternal, "deployment dispatcher is not configured")
	}
	deployment := newDeployment(projectId, app, "restart")
	deployment.WorkingDirectory = &location.Directory
	deployment.ServiceId = &service.Id
	deployment.VersionId = &prepared.version.Id
	restartOptions := deploymentdto.DeployOptionsJSON{
		ForceRecreate:       isGatewayCarrier(prepared.plan),
		PullPolicy:          deploymentPullPolicy(prepared.plan),
		JoinTraefikNetwork:  deploymentJoinTraefikNetwork(prepared.plan),
		GatewayConfig:       cloneGatewayConfig(prepared.gateway),
		RegistryAuthTargets: registryAuthTargets,
	}
	applyDeploymentTargetSnapshot(&deployment, target, prepared.gateway)
	if err := setDeploymentOptions(&deployment, restartOptions); err != nil {
		return "", err
	}
	deployment.EffectivePlanHash = &prepared.planHash
	deployment.CommandText = s.commands.DeployDescription(service.Code, deploymentport.DeploySettings{PullPolicy: restartOptions.PullPolicy, ForceRecreate: restartOptions.ForceRecreate})
	if err := s.createCurrentDeployment(ctx, projectId, deployment); err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to create deployment", err)
	}
	if err := s.dispatcher.DispatchRestart(ctx, deploymentdto.RestartDispatchInput{ProjectId: projectId, ApplicationId: app.Id, DeploymentId: deployment.Id}); err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to enqueue deployment", err)
	}
	return deployment.Id, nil
}

func (s Service) loadApplicationForUser(ctx context.Context, userId string, projectId string, applicationId string) (model.Application, error) {
	if projectId == "" {
		return model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Application{}, err
	}
	return s.loadApplication(ctx, projectId, applicationId)
}

func (s Service) loadApplication(ctx context.Context, projectId string, applicationId string) (model.Application, error) {
	if s.application == nil {
		return model.Application{}, apperror.New(apperror.KindInternal, "deployment application store is not configured")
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

func (s Service) resolveServiceTarget(ctx context.Context, projectId, applicationId string, input deploymentdto.ServiceTargetInput) (model.Service, error) {
	serviceId := input.ServiceId
	if serviceId == "" {
		return model.Service{}, apperror.New(apperror.KindValidation, "service_id is required")
	}
	if s.service == nil {
		return model.Service{}, apperror.New(apperror.KindInternal, "deployment service store is not configured")
	}
	service, err := s.service.Service(ctx, projectId, serviceId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Service{}, apperror.New(apperror.KindNotFound, "Service not found")
		}
		return model.Service{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	if service.ApplicationId != applicationId {
		return model.Service{}, apperror.New(apperror.KindNotFound, "Service not found")
	}
	return service, nil
}

func (s Service) serviceForUser(ctx context.Context, userId string, projectId string, serviceId string) (model.Service, model.Application, error) {
	if projectId == "" {
		return model.Service{}, model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if serviceId == "" {
		return model.Service{}, model.Application{}, apperror.New(apperror.KindValidation, "service_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Service{}, model.Application{}, err
	}
	if s.service == nil {
		return model.Service{}, model.Application{}, apperror.New(apperror.KindInternal, "deployment service store is not configured")
	}
	service, err := s.service.Service(ctx, projectId, serviceId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Service{}, model.Application{}, apperror.New(apperror.KindNotFound, "Service not found")
		}
		return model.Service{}, model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	app, err := s.loadApplication(ctx, projectId, service.ApplicationId)
	if err != nil {
		return model.Service{}, model.Application{}, err
	}
	return service, app, nil
}

func deploymentPullPolicy(plan model.EffectiveServicePlan) string {
	allNever := len(plan.Components) > 0
	for _, component := range plan.Components {
		if component.PullPolicy == "always" {
			return "always"
		}
		if component.PullPolicy != "never" {
			allNever = false
		}
	}
	if allNever {
		return "never"
	}
	return "missing"
}

func newDeployment(projectId string, app model.Application, operationType string) model.Deployment {
	return model.Deployment{Id: idutil.NewId(), ProjectId: &projectId, ApplicationId: &app.Id, ApplicationName: app.Name, OperationType: operationType, TriggerType: "manual", Status: status.WorkStatusWaitingToRun}
}

func setDeploymentOptions(deployment *model.Deployment, options deploymentdto.DeployOptionsJSON) error {
	raw, err := json.Marshal(options)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to encode deployment options", err)
	}
	text := string(raw)
	deployment.OptionsJSON = &text
	return nil
}
