package servicesvc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var serviceEnvironmentKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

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
	return projectaccess.EnsureMember(ctx, s.project, projectId, userId)
}

func serviceReadError(kind, id string, err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.New(apperror.KindNotFound, kind+" "+id+" not found")
	}
	return apperror.Wrap(apperror.KindInternal, "Failed to load "+strings.ToLower(kind), err)
}
