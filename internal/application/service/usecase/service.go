package servicesvc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	serviceport "github.com/leoninew/pomelo-orbit/internal/application/service/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type applicationReader interface {
	Application(ctx context.Context, projectId string, id string) (model.Application, error)
	Version(ctx context.Context, projectId string, id string) (model.Version, error)
	VersionComponentsByVersion(ctx context.Context, projectId string, versionId string) ([]model.VersionComponent, error)
	VersionComponentsByVersions(ctx context.Context, projectId string, versionIds []string) (map[string][]model.VersionComponent, error)
}

type Service struct {
	project     repository.ProjectReader
	application applicationReader
	service     repository.ServiceStore
	deployment  repository.DeploymentStore
	transaction serviceport.TransactionRunner
}

var serviceEnvironmentKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func New(project repository.ProjectReader, application applicationReader, service repository.ServiceStore, deployment repository.DeploymentStore) Service {
	return Service{project: project, application: application, service: service, deployment: deployment}
}

func (s Service) WithTransactionRunner(runner serviceport.TransactionRunner) Service {
	s.transaction = runner
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "service transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
}

func (s Service) DeleteService(ctx context.Context, userId, projectId, serviceId string) error {
	item, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return err
	}
	if item.Status != status.ServiceStatusStopped && item.Status != status.ServiceStatusFaulted {
		return apperror.New(apperror.KindValidation, "Only stopped or faulted services can be deleted")
	}
	if err := s.service.DeleteService(ctx, projectId, item.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.Wrap(apperror.KindConflict, "Cannot delete service because it is still referenced by other resources", err)
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete service", err)
	}
	return nil
}

func (s Service) ListServices(ctx context.Context, userId string, input servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error) {
	projectId := input.ProjectId
	if projectId == "" {
		return repository.Page[servicedto.ServiceView]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[servicedto.ServiceView]{}, err
	}
	page, err := s.service.ListServicesByProject(ctx, projectId, input.ApplicationId, input.Status, input.Search, input.Page, input.PerPage)
	if err != nil {
		return repository.Page[servicedto.ServiceView]{}, apperror.Wrap(apperror.KindInternal, "Failed to list services", err)
	}
	items, err := s.serviceViews(ctx, projectId, page.Items)
	if err != nil {
		return repository.Page[servicedto.ServiceView]{}, err
	}
	return repository.Page[servicedto.ServiceView]{Items: items, Total: page.Total, Page: page.Page, PerPage: page.PerPage}, nil
}

func (s Service) GetService(ctx context.Context, userId, projectId, serviceId string) (servicedto.ServiceView, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return servicedto.ServiceView{}, err
	}
	item, err := s.service.ServiceListItem(ctx, projectId, serviceId)
	if err != nil {
		return servicedto.ServiceView{}, serviceReadError("Service", serviceId, err)
	}
	return s.serviceView(ctx, projectId, item)
}

func (s Service) CreateService(ctx context.Context, userId string, projectId string, input servicedto.ServiceCreateInput) (servicedto.ServiceView, error) {
	app, version, declarations, code, err := s.validateServiceCreateTarget(ctx, userId, projectId, input.ApplicationId, input.VersionId, input.Code)
	if err != nil {
		return servicedto.ServiceView{}, err
	}
	svc := model.Service{
		ApplicationId: app.Id,
		Code:          code,
		VersionId:     version.Id,
		Status:        status.ServiceStatusStopped,
	}
	return s.createValidatedService(ctx, projectId, svc, mappedServiceComponents("", declarations), nil)
}

func (s Service) validateServiceCreateTarget(ctx context.Context, userId, projectId, applicationId, versionId, rawCode string) (model.Application, model.Version, []model.VersionComponent, string, error) {
	code, err := normalizeServiceCode(rawCode)
	if err != nil {
		return model.Application{}, model.Version{}, nil, "", apperror.New(apperror.KindValidation, err.Error())
	}
	if applicationId == "" || versionId == "" || code == "" {
		return model.Application{}, model.Version{}, nil, "", apperror.New(apperror.KindValidation, "application_id, version_id and code are required")
	}
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return model.Application{}, model.Version{}, nil, "", err
	}
	version, declarations, err := s.versionComponents(ctx, projectId, versionId, app.Id)
	if err != nil {
		return model.Application{}, model.Version{}, nil, "", err
	}
	if _, err := s.service.ServiceByProjectAndCode(ctx, projectId, code); err == nil {
		return model.Application{}, model.Version{}, nil, "", apperror.New(apperror.KindConflict, "Service code already exists")
	} else if !errors.Is(err, repository.ErrNotFound) {
		return model.Application{}, model.Version{}, nil, "", apperror.Wrap(apperror.KindInternal, "Failed to load service code", err)
	}
	return app, version, declarations, code, nil
}

func (s Service) createValidatedService(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent, env []model.ServiceEnv) (servicedto.ServiceView, error) {
	svc.Id = idutil.NewId()
	svc.ProjectId = projectId
	for index := range components {
		components[index].Id = idutil.NewId()
		components[index].ServiceId = svc.Id
	}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.service.CreateServiceWithComponents(txCtx, projectId, svc, components); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to create service", err)
		}
		if len(env) > 0 {
			if err := s.service.ReplaceServiceEnv(txCtx, projectId, svc.Id, env); err != nil {
				return apperror.Wrap(apperror.KindInternal, "Failed to save service environment", err)
			}
		}
		return nil
	}); err != nil {
		return servicedto.ServiceView{}, err
	}
	created, err := s.service.ServiceListItem(ctx, projectId, svc.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	return s.serviceView(ctx, projectId, created)
}

func (s Service) updateServiceVersion(ctx context.Context, userId, projectId, serviceId, versionId string) (model.Service, error) {
	svc, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return model.Service{}, err
	}
	if versionId == "" {
		return model.Service{}, apperror.New(apperror.KindValidation, "version_id is required")
	}
	version, declarations, err := s.versionComponents(ctx, projectId, versionId, svc.ApplicationId)
	if err != nil {
		return model.Service{}, err
	}
	mappings, err := s.service.ServiceComponentsByService(ctx, projectId, svc.Id)
	if err != nil {
		return model.Service{}, apperror.Wrap(apperror.KindInternal, "Failed to load service components", err)
	}
	if err := remapServiceComponents(mappings, declarations); err != nil {
		return model.Service{}, apperror.New(apperror.KindValidation, err.Error())
	}
	svc.VersionId = version.Id
	if err := s.service.UpdateServiceConfiguration(ctx, projectId, svc, mappings); err != nil {
		return model.Service{}, apperror.Wrap(apperror.KindInternal, "Failed to update service", err)
	}
	return svc, nil
}

func (s Service) UpdateServiceBasic(ctx context.Context, userId, projectId, serviceId string, input servicedto.ServiceBasicUpdateInput) (servicedto.ServiceView, error) {
	svc, err := s.updateServiceVersion(ctx, userId, projectId, serviceId, input.VersionId)
	if err != nil {
		return servicedto.ServiceView{}, err
	}
	updated, err := s.service.ServiceListItem(ctx, projectId, svc.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	return s.serviceView(ctx, projectId, updated)
}

func (s Service) SelectServiceDeploymentVersion(ctx context.Context, userId, projectId, serviceId, versionId string) (model.Service, error) {
	return s.updateServiceVersion(ctx, userId, projectId, serviceId, versionId)
}

func (s Service) GetServiceComponent(ctx context.Context, userId, projectId, serviceId, componentId string) (servicedto.ServiceComponentDetail, error) {
	svc, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return servicedto.ServiceComponentDetail{}, err
	}
	component, err := s.service.ServiceComponent(ctx, projectId, componentId)
	if err != nil {
		return servicedto.ServiceComponentDetail{}, serviceReadError("Service component", componentId, err)
	}
	if component.ServiceId != svc.Id {
		return servicedto.ServiceComponentDetail{}, apperror.New(apperror.KindNotFound, "Service component not found")
	}
	declarations, err := s.application.VersionComponentsByVersion(ctx, projectId, svc.VersionId)
	if err != nil {
		return servicedto.ServiceComponentDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load version components", err)
	}
	for _, declaration := range declarations {
		if declaration.Id == component.SourceVersionComponentId {
			return servicedto.ServiceComponentDetail{ServiceComponent: component, VersionComponent: declaration}, nil
		}
	}
	return servicedto.ServiceComponentDetail{}, apperror.New(apperror.KindValidation, "Service component declaration is no longer available")
}

func (s Service) UpdateServiceEnv(ctx context.Context, userId, projectId, serviceId string, input servicedto.ServiceEnvUpdateInput) (servicedto.ServiceView, error) {
	svc, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return servicedto.ServiceView{}, err
	}
	env, err := normalizeServiceEnv(input.Env)
	if err != nil {
		return servicedto.ServiceView{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := s.service.ReplaceServiceEnv(ctx, projectId, svc.Id, env); err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to update service environment", err)
	}
	item, err := s.service.ServiceListItem(ctx, projectId, svc.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	return s.serviceView(ctx, projectId, item)
}

func (s Service) UpdateServiceComponentOverlay(ctx context.Context, userId, projectId, serviceId, componentId string, input servicedto.ServiceComponentOverlayInput) (model.ServiceComponent, error) {
	detail, err := s.GetServiceComponent(ctx, userId, projectId, serviceId, componentId)
	if err != nil {
		return model.ServiceComponent{}, err
	}
	component := detail.ServiceComponent
	entrypoint, err := overlayCommand(input.Entrypoint)
	if err != nil {
		return model.ServiceComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	command, err := overlayCommand(input.Command)
	if err != nil {
		return model.ServiceComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	component.Entrypoint = entrypoint
	component.Command = command
	component.PullPolicy = input.PullPolicy
	component.RestartPolicy = input.RestartPolicy
	component.User = input.User
	component.GroupAdd = input.GroupAdd
	component.Env = append([]model.ServiceComponentEnv(nil), input.Env...)
	component.Mounts = append([]model.ServiceComponentMount(nil), input.Mounts...)
	component.Resources = input.Resources
	component.Endpoints = append([]model.ServiceComponentEndpoint(nil), input.Endpoints...)
	if err := normalizeOverlay(&component, detail.VersionComponent); err != nil {
		return model.ServiceComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := s.service.UpdateServiceComponentOverlay(ctx, projectId, component); err != nil {
		return model.ServiceComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to update service component", err)
	}
	return s.service.ServiceComponent(ctx, projectId, component.Id)
}

func (s Service) ListServicesByApplication(ctx context.Context, userId, projectId, applicationId string) ([]model.Service, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return nil, err
	}
	items, err := s.service.ListServicesByApplication(ctx, projectId, app.Id)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list services", err)
	}
	return items, nil
}

// ListServiceViewsByApplication provides the same runtime bindings as the
// application-scoped list, including active operation state for UI guards.
func (s Service) ListServiceViewsByApplication(ctx context.Context, userId, projectId, applicationId string) ([]servicedto.ServiceView, error) {
	items, err := s.ListServicesByApplication(ctx, userId, projectId, applicationId)
	if err != nil {
		return nil, err
	}
	activeByService := map[string]bool{}
	if s.deployment != nil && len(items) > 0 {
		serviceIds := make([]string, 0, len(items))
		for _, item := range items {
			serviceIds = append(serviceIds, item.Id)
		}
		activeByService, err = s.deployment.ActiveDeploymentServiceIds(ctx, projectId, serviceIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load active deployments", err)
		}
	}
	views := make([]servicedto.ServiceView, 0, len(items))
	for _, item := range items {
		views = append(views, servicedto.ServiceView{
			Service:          item,
			ActiveDeployment: activeByService[item.Id],
		})
	}
	return views, nil
}

func (s Service) ResolveServiceTarget(ctx context.Context, userId, projectId, applicationId string, input servicedto.ServiceTargetInput) (model.Service, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return model.Service{}, err
	}
	svc, err := s.service.Service(ctx, projectId, input.ServiceId)
	if err != nil {
		return model.Service{}, serviceReadError("Service", input.ServiceId, err)
	}
	if svc.ApplicationId != app.Id {
		return model.Service{}, apperror.New(apperror.KindNotFound, "Service not found")
	}
	return svc, nil
}

func mappedServiceComponents(serviceId string, declarations []model.VersionComponent) []model.ServiceComponent {
	items := make([]model.ServiceComponent, 0, len(declarations))
	for _, declaration := range declarations {
		items = append(items, model.ServiceComponent{Id: idutil.NewId(), ServiceId: serviceId, SourceVersionComponentId: declaration.Id, ComponentName: declaration.Name, Status: "active"})
	}
	return items
}

func normalizeServiceEnv(env []model.ServiceEnv) ([]model.ServiceEnv, error) {
	items := make([]model.ServiceEnv, 0, len(env))
	seen := make(map[string]struct{}, len(env))
	for _, item := range env {
		key := strings.TrimSpace(item.Key)
		if !serviceEnvironmentKey.MatchString(key) {
			return nil, fmt.Errorf("environment key %q is invalid", item.Key)
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate service environment %s", key)
		}
		seen[key] = struct{}{}
		items = append(items, model.ServiceEnv{Key: key, Value: item.Value})
	}
	return items, nil
}

func normalizeServiceCode(input string) (string, error) {
	code := strings.TrimSpace(input)
	if code == "" {
		return "", nil
	}
	if !model.IsDNSLabel(code) {
		return "", fmt.Errorf("service code %q is invalid", code)
	}
	return code, nil
}

func (s Service) serviceView(ctx context.Context, projectId string, item model.ServiceListItem) (servicedto.ServiceView, error) {
	env, err := s.service.ServiceEnvByService(ctx, projectId, item.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load service environment", err)
	}
	components, err := s.service.ServiceComponentsByService(ctx, projectId, item.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load service components", err)
	}
	if s.deployment == nil {
		return assembleServiceView(item, env, components, false, nil, false, nil), nil
	}
	active, err := s.deployment.HasActiveDeployment(ctx, projectId, item.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load active deployment", err)
	}
	declarations, err := s.application.VersionComponentsByVersion(ctx, projectId, item.VersionId)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load component plan context", err)
	}
	latest, err := s.deployment.LatestSuccessfulDeploymentPlanHash(ctx, projectId, item.Id)
	if err != nil {
		return servicedto.ServiceView{}, apperror.Wrap(apperror.KindInternal, "Failed to load deployed plan", err)
	}
	return assembleServiceView(item, env, components, active, declarations, true, latest), nil
}

func (s Service) serviceViews(ctx context.Context, projectId string, items []model.ServiceListItem) ([]servicedto.ServiceView, error) {
	if len(items) == 0 {
		return []servicedto.ServiceView{}, nil
	}
	serviceIds := make([]string, 0, len(items))
	versionIds := make([]string, 0, len(items))
	seenVersions := make(map[string]struct{}, len(items))
	for _, item := range items {
		serviceIds = append(serviceIds, item.Id)
		if _, exists := seenVersions[item.VersionId]; !exists {
			seenVersions[item.VersionId] = struct{}{}
			versionIds = append(versionIds, item.VersionId)
		}
	}
	envByService, err := s.service.ServiceEnvByServices(ctx, projectId, serviceIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load service environment", err)
	}
	componentsByService, err := s.service.ServiceComponentsByServices(ctx, projectId, serviceIds)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to load service components", err)
	}
	var (
		activeByService       map[string]bool
		declarationsByVersion map[string][]model.VersionComponent
		latestHashByService   map[string]string
	)
	includePlan := s.deployment != nil
	if includePlan {
		activeByService, err = s.deployment.ActiveDeploymentServiceIds(ctx, projectId, serviceIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load active deployments", err)
		}
		declarationsByVersion, err = s.application.VersionComponentsByVersions(ctx, projectId, versionIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load component plan context", err)
		}
		latestHashByService, err = s.deployment.LatestSuccessfulDeploymentPlanHashes(ctx, projectId, serviceIds)
		if err != nil {
			return nil, apperror.Wrap(apperror.KindInternal, "Failed to load deployed plans", err)
		}
	}
	views := make([]servicedto.ServiceView, 0, len(items))
	for _, item := range items {
		var latest *string
		if hash, ok := latestHashByService[item.Id]; ok {
			latest = &hash
		}
		views = append(views, assembleServiceView(
			item,
			envByService[item.Id],
			componentsByService[item.Id],
			activeByService[item.Id],
			declarationsByVersion[item.VersionId],
			includePlan,
			latest,
		))
	}
	return views, nil
}

func assembleServiceView(
	item model.ServiceListItem,
	env []model.ServiceEnv,
	components []model.ServiceComponent,
	active bool,
	declarations []model.VersionComponent,
	includePlan bool,
	latest *string,
) servicedto.ServiceView {
	view := servicedto.ServiceView{
		Service:          item.Service(),
		Env:              env,
		Components:       components,
		ApplicationName:  item.ApplicationName,
		ApplicationCode:  item.ApplicationCode,
		ApplicationKind:  item.ApplicationKind,
		VersionLabel:     item.VersionLabel,
		ActiveDeployment: active,
	}
	if !includePlan {
		return view
	}
	view.ComponentDefinitions = declarations
	projectId := item.ProjectId
	app := model.Application{
		Id:        item.ApplicationId,
		ProjectId: &projectId,
		Name:      item.ApplicationName,
		Code:      item.ApplicationCode,
		Kind:      item.ApplicationKind,
	}
	version := model.Version{
		Id:            item.VersionId,
		ApplicationId: item.ApplicationId,
		Label:         item.VersionLabel,
	}
	plan, hash, err := model.BuildEffectiveServicePlan(app, version, view.Service, declarations, components, env, nil)
	if err != nil {
		view.PendingDeploy = true
		view.EffectiveError = err.Error()
		return view
	}
	view.EffectiveComponents = plan.Components
	view.EffectivePlanHash = hash
	view.PendingDeploy = latest == nil || *latest != hash
	return view
}

func (s Service) serviceForUser(ctx context.Context, userId, projectId, serviceId string) (model.Service, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Service{}, err
	}
	svc, err := s.service.Service(ctx, projectId, serviceId)
	if err != nil {
		return model.Service{}, serviceReadError("Service", serviceId, err)
	}
	return svc, nil
}

func (s Service) versionComponents(ctx context.Context, projectId, versionId, applicationId string) (model.Version, []model.VersionComponent, error) {
	version, err := s.application.Version(ctx, projectId, versionId)
	if err != nil {
		return model.Version{}, nil, serviceReadError("Version", versionId, err)
	}
	if version.ApplicationId != applicationId {
		return model.Version{}, nil, apperror.New(apperror.KindValidation, "Version does not belong to the service application")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return model.Version{}, nil, apperror.Wrap(apperror.KindInternal, "Failed to load version components", err)
	}
	return version, components, nil
}

func (s Service) loadApplicationForUser(ctx context.Context, userId, projectId, applicationId string) (model.Application, error) {
	if projectId == "" {
		return model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Application{}, err
	}
	app, err := s.application.Application(ctx, projectId, applicationId)
	if err != nil {
		return model.Application{}, serviceReadError("Application", applicationId, err)
	}
	return app, nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId, userId string) error {
	if _, err := s.project.Project(ctx, projectId); err != nil {
		return serviceReadError("Project", projectId, err)
	}
	member, err := s.project.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return nil
}

func serviceReadError(kind, id string, err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, kind+" "+id+" not found")
	}
	return apperror.Wrap(apperror.KindInternal, "Failed to load "+strings.ToLower(kind), err)
}
