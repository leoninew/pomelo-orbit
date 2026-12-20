package servicesvc

import (
	"context"
	"errors"

	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// RemoveService removes the stored control-plane Service configuration. It
// does not operate a runtime; a later deployment operation reconciles it.
func (s Service) RemoveService(ctx context.Context, userId, projectId, serviceId string) error {
	item, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return err
	}
	if err := s.service.DeleteService(ctx, projectId, item.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.Wrap(apperror.KindConflict, "Cannot remove service because it is still referenced by other resources", err)
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to remove service", err)
	}
	return nil
}

// ServiceDefinitionForUser returns the complete saved Service configuration.
func (s Service) ServiceDefinitionForUser(ctx context.Context, userId, projectId, serviceId string) (servicedto.ServiceDefinition, error) {
	svc, err := s.serviceForUser(ctx, userId, projectId, serviceId)
	if err != nil {
		return servicedto.ServiceDefinition{}, err
	}
	env, err := s.service.ServiceEnvByService(ctx, projectId, svc.Id)
	if err != nil {
		return servicedto.ServiceDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to load service environment", err)
	}
	components, err := s.service.ServiceComponentsByService(ctx, projectId, svc.Id)
	if err != nil {
		return servicedto.ServiceDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to load service components", err)
	}
	return servicedto.ServiceDefinition{Service: svc, Env: env, Components: components}, nil
}

// CreateServiceFromDefinition persists a complete Service runtime
// configuration without operating a runtime. All component references must
// belong to the selected Version.
func (s Service) CreateServiceFromDefinition(ctx context.Context, userId, projectId string, input servicedto.ServiceDefinition) (servicedto.ServiceView, error) {
	app, version, declarations, code, err := s.validateServiceCreateTarget(ctx, userId, projectId, input.Service.ApplicationId, input.Service.VersionId, input.Service.Code)
	if err != nil {
		return servicedto.ServiceView{}, err
	}
	components, err := serviceComponentsFromDefinition(input.Components, declarations)
	if err != nil {
		return servicedto.ServiceView{}, err
	}
	env, err := normalizeServiceEnv(input.Env)
	if err != nil {
		return servicedto.ServiceView{}, apperror.New(apperror.KindValidation, err.Error())
	}
	svc := input.Service
	svc.ApplicationId = app.Id
	svc.VersionId = version.Id
	svc.Code = code
	return s.createValidatedService(ctx, projectId, svc, components, env)
}

func serviceComponentsFromDefinition(input []model.ServiceComponent, declarations []model.VersionComponent) ([]model.ServiceComponent, error) {
	components := append([]model.ServiceComponent(nil), input...)
	if err := remapServiceComponents(components, declarations); err != nil {
		return nil, apperror.New(apperror.KindValidation, err.Error())
	}
	for index := range components {
		if components[index].Status == "" {
			components[index].Status = "active"
		}
	}
	return components, nil
}
