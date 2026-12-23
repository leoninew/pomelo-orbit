package gatewaysvc

import (
	"context"
	"errors"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) ensureDefinitionServicesConfigured() error {
	if s.applicationDefinitions == nil || s.serviceDomain == nil {
		return apperror.New(apperror.KindInternal, "gateway definition services are not configured")
	}
	return nil
}

// GatewayDefinitionForUser returns the complete managed Gateway definition.
func (s Service) GatewayDefinitionForUser(ctx context.Context, userId, projectId, applicationId string) (gatewaydto.GatewayDefinition, error) {
	if err := s.ensureDefinitionServicesConfigured(); err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	view, err := s.gatewayViewForUser(ctx, userId, projectId, applicationId, false)
	if err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	application, err := s.applicationDefinitions.ApplicationDefinitionForUser(ctx, userId, projectId, view.Application.Id)
	if err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	service, err := s.serviceDomain.ServiceDefinitionForUser(ctx, userId, projectId, view.Service.Id)
	if err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	return gatewaydto.GatewayDefinition{Application: application, Config: view.Config, RuntimeService: service}, nil
}

// CreateGatewayFromDefinition restores a complete managed Gateway definition
// without probing the Environment, deploying containers, or publishing
// Traefik state.
func (s Service) CreateGatewayFromDefinition(ctx context.Context, userId, projectId string, input gatewaydto.GatewayDefinition) (gatewaydto.GatewayDefinition, error) {
	if err := s.ensureDefinitionServicesConfigured(); err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	if projectId == "" {
		return gatewaydto.GatewayDefinition{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	if s.environment == nil {
		return gatewaydto.GatewayDefinition{}, apperror.New(apperror.KindInternal, "gateway environment store is not configured")
	}
	if input.Application.Application.Id == "" {
		return gatewaydto.GatewayDefinition{}, apperror.New(apperror.KindValidation, "Gateway Application definition id is required")
	}
	environment, err := s.loadUnboundProjectEnvironment(ctx, projectId, "Project environment is required before registering a gateway")
	if err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	var createdApplicationId string
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		createdApplication, err := s.applicationDefinitions.CreateApplicationFromDefinition(txCtx, userId, projectId, input.Application)
		if err != nil {
			return err
		}
		versionIds, componentIds, err := definitionIdMaps(input.Application, createdApplication)
		if err != nil {
			return err
		}
		cfg, err := gatewayConfigFromDefinition(input.Config, createdApplication.Application.Id, versionIds)
		if err != nil {
			return err
		}
		if err := s.ensureDNS01TokenConfigured(txCtx, projectId, cfg.AcmeProfile); err != nil {
			return err
		}
		if err := s.validateGatewayVersionBindings(txCtx, projectId, createdApplication.Application.Id, cfg.VersionBindings); err != nil {
			return err
		}
		if err := s.config.UpsertGatewayConfig(txCtx, cfg); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to create gateway config", err)
		}
		if err := s.config.ReplaceGatewayVersionBindings(txCtx, createdApplication.Application.Id, cfg.VersionBindings); err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to bind gateway versions", err)
		}
		bound, err := s.environment.BindGatewayApplication(txCtx, environment.Id, createdApplication.Application.Id)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to bind gateway to project environment", err)
		}
		if !bound {
			return apperror.New(apperror.KindConflict, "Project environment already has a gateway")
		}
		serviceDefinition, err := targetGatewayServiceDefinition(input, createdApplication.Application.Id, versionIds, componentIds)
		if err != nil {
			return err
		}
		if _, err := s.serviceDomain.CreateServiceFromDefinition(txCtx, userId, projectId, serviceDefinition); err != nil {
			return err
		}
		createdApplicationId = createdApplication.Application.Id
		return nil
	}); err != nil {
		return gatewaydto.GatewayDefinition{}, err
	}
	return s.GatewayDefinitionForUser(ctx, userId, projectId, createdApplicationId)
}

// RemoveGateway removes the complete saved Gateway configuration without
// operating containers or publishing Traefik state.
func (s Service) RemoveGateway(ctx context.Context, userId, projectId, applicationId string) error {
	if err := s.ensureDefinitionServicesConfigured(); err != nil {
		return err
	}
	definition, err := s.GatewayDefinitionForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return err
	}
	environment, err := s.loadProjectEnvironment(ctx, projectId, nil)
	if err != nil {
		return err
	}
	applicationId = definition.Application.Application.Id
	if environment.GatewayApplicationId == nil || *environment.GatewayApplicationId != applicationId {
		return apperror.New(apperror.KindConflict, "Project environment gateway binding changed")
	}
	return s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.serviceDomain.RemoveService(txCtx, userId, projectId, definition.RuntimeService.Service.Id); err != nil {
			return err
		}
		unbound, err := s.environment.UnbindGatewayApplication(txCtx, environment.Id, applicationId)
		if err != nil {
			return apperror.Wrap(apperror.KindInternal, "Failed to unbind gateway from project environment", err)
		}
		if !unbound {
			return apperror.New(apperror.KindConflict, "Project environment gateway binding changed")
		}
		if err := s.config.DeleteGatewayConfig(txCtx, applicationId); err != nil {
			if errors.Is(err, repository.ErrReferenced) {
				return apperror.Wrap(apperror.KindConflict, "Cannot remove gateway config because it is still referenced by other resources", err)
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to remove gateway config", err)
		}
		if err := s.applicationDefinitions.RemoveApplication(txCtx, userId, projectId, applicationId); err != nil {
			if errors.Is(err, repository.ErrReferenced) {
				return apperror.Wrap(apperror.KindConflict, "Cannot remove gateway application because it is still referenced by other resources", err)
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to remove gateway application", err)
		}
		return nil
	})
}

func definitionIdMaps(source, target applicationdto.ApplicationDefinition) (map[string]string, map[string]string, error) {
	if len(source.Versions) != len(target.Versions) {
		return nil, nil, apperror.New(apperror.KindValidation, "Gateway Version definition is incomplete")
	}
	versionIds := make(map[string]string, len(source.Versions))
	componentIds := make(map[string]string)
	for index, sourceVersion := range source.Versions {
		sourceVersionId := sourceVersion.Version.Id
		if sourceVersionId == "" || len(sourceVersion.Components) != len(target.Versions[index].Components) {
			return nil, nil, apperror.New(apperror.KindValidation, "Gateway Version definition is incomplete")
		}
		if _, exists := versionIds[sourceVersionId]; exists {
			return nil, nil, apperror.New(apperror.KindValidation, "Gateway Version definition has duplicate ids")
		}
		versionIds[sourceVersionId] = target.Versions[index].Version.Id
		for componentIndex, sourceComponent := range sourceVersion.Components {
			sourceComponentId := sourceComponent.Id
			if sourceComponentId == "" {
				return nil, nil, apperror.New(apperror.KindValidation, "Gateway Component definition id is required")
			}
			if _, exists := componentIds[sourceComponentId]; exists {
				return nil, nil, apperror.New(apperror.KindValidation, "Gateway Component definition has duplicate ids")
			}
			componentIds[sourceComponentId] = target.Versions[index].Components[componentIndex].Id
		}
	}
	return versionIds, componentIds, nil
}

func targetGatewayServiceDefinition(input gatewaydto.GatewayDefinition, applicationId string, versionIds, componentIds map[string]string) (servicedto.ServiceDefinition, error) {
	definition := input.RuntimeService
	if definition.Service.ApplicationId != input.Application.Application.Id {
		return servicedto.ServiceDefinition{}, apperror.New(apperror.KindValidation, "Gateway Service does not belong to the Gateway Application")
	}
	versionId, exists := versionIds[definition.Service.VersionId]
	if !exists {
		return servicedto.ServiceDefinition{}, apperror.New(apperror.KindValidation, "Gateway Service Version is not part of the Gateway definition")
	}
	definition.Service.ApplicationId = applicationId
	definition.Service.VersionId = versionId
	for index := range definition.Components {
		targetComponentId, exists := componentIds[definition.Components[index].SourceVersionComponentId]
		if !exists {
			return servicedto.ServiceDefinition{}, apperror.New(apperror.KindValidation, "Gateway Service Component is not part of the Gateway Version")
		}
		definition.Components[index].SourceVersionComponentId = targetComponentId
	}
	return definition, nil
}

func gatewayConfigFromDefinition(input model.GatewayConfig, applicationId string, versionIds map[string]string) (model.GatewayConfig, error) {
	configInput := input
	configInput.VersionBindings = make([]model.GatewayVersionBinding, 0, len(input.VersionBindings))
	for _, binding := range input.VersionBindings {
		versionId, exists := versionIds[binding.VersionId]
		if !exists {
			return model.GatewayConfig{}, apperror.New(apperror.KindValidation, "Gateway Version binding is not part of the Gateway definition")
		}
		configInput.VersionBindings = append(configInput.VersionBindings, model.GatewayVersionBinding{Profile: binding.Profile, VersionId: versionId})
	}
	return normalizeGatewayConfig(configInput, applicationId)
}

func (s Service) validateGatewayVersionBindings(ctx context.Context, projectId string, applicationId string, bindings []model.GatewayVersionBinding) error {
	required := map[string]struct{}{
		gatewayVersionRoleBase: {}, gatewayVersionProfileHTTP: {}, gatewayVersionProfileDNS: {}, gatewayVersionProfileBoth: {},
	}
	if len(bindings) != len(required) {
		return apperror.New(apperror.KindValidation, "Gateway requires base, http, dns, and http-dns Version bindings")
	}
	for _, binding := range bindings {
		if _, known := required[binding.Profile]; !known || binding.VersionId == "" {
			return apperror.New(apperror.KindValidation, "Gateway Version bindings are invalid")
		}
		delete(required, binding.Profile)
		version, err := s.application.Version(ctx, projectId, binding.VersionId)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return apperror.New(apperror.KindValidation, "Gateway Version binding was not found")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to load gateway Version binding", err)
		}
		if version.ApplicationId != applicationId {
			return apperror.New(apperror.KindValidation, "Gateway Version binding does not belong to the gateway application")
		}
	}
	return nil
}
