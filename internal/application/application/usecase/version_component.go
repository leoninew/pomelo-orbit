package applicationsvc

import (
	"context"
	"errors"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s Service) VersionComponentForUser(ctx context.Context, userId string, projectId string, versionId string, componentId string) (model.VersionComponent, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return model.VersionComponent{}, err
	}
	return s.versionComponentById(ctx, projectId, version.Id, componentId)
}

func (s Service) versionComponentById(ctx context.Context, projectId string, versionId string, componentId string) (model.VersionComponent, error) {
	component, err := s.application.VersionComponent(ctx, projectId, componentId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.VersionComponent{}, apperror.New(apperror.KindNotFound, "Component "+componentId+" not found")
		}
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to load component", err)
	}
	if component.VersionId != versionId {
		return model.VersionComponent{}, apperror.New(apperror.KindNotFound, "Component "+componentId+" not found")
	}
	return component, nil
}

func (s Service) CreateVersionComponent(ctx context.Context, userId string, projectId string, versionId string, input applicationdto.VersionComponentInput) (model.VersionComponent, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return model.VersionComponent{}, err
	}
	if version.Status != status.VersionStatusUnpublished {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Published version components cannot be changed")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	componentsFromInput, err := s.versionComponentsFromInputs(ctx, userId, projectId, []applicationdto.VersionComponentInput{input})
	if err != nil {
		return model.VersionComponent{}, err
	}
	component := componentsFromInput[0]
	component.Id = idutil.NewId()
	component.VersionId = version.Id
	components = append(components, component)
	if err := validateVersionComponents(components); err != nil {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := s.application.CreateVersionComponent(ctx, projectId, component); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Component '"+component.Name+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Artifact registry does not exist")
		}
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to create component", err)
	}
	return s.versionComponentById(ctx, projectId, version.Id, component.Id)
}

func (s Service) UpdateVersionComponentBasic(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentBasicUpdateInput) (model.VersionComponent, error) {
	entrypoint, err := parseComponentCommand(input.Entrypoint)
	if err != nil {
		return model.VersionComponent{}, err
	}
	command, err := parseComponentCommand(input.Command)
	if err != nil {
		return model.VersionComponent{}, err
	}
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return model.VersionComponent{}, err
	}
	if version.Status != status.VersionStatusUnpublished {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Published version components cannot be changed")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	componentIndex := -1
	for index := range components {
		if components[index].Id == componentId {
			componentIndex = index
			break
		}
	}
	if componentIndex == -1 {
		return model.VersionComponent{}, apperror.New(apperror.KindNotFound, "Component "+componentId+" not found")
	}
	current := components[componentIndex]
	resolvedImage, resolvedRegistryId, resolvedArtifactId, resolvedArtifact, err := s.resolveComponentImageBinding(
		ctx, userId, projectId, &current, input.Image, input.ArtifactRegistryId, input.ArtifactId,
	)
	if err != nil {
		return model.VersionComponent{}, err
	}
	oldName := current.Name
	components[componentIndex].Name = input.Name
	components[componentIndex].Image = resolvedImage
	components[componentIndex].ArtifactRegistryId = resolvedRegistryId
	components[componentIndex].ArtifactId = resolvedArtifactId
	components[componentIndex].Artifact = resolvedArtifact
	components[componentIndex].Entrypoint = entrypoint
	components[componentIndex].Command = command
	components[componentIndex].PullPolicy = input.PullPolicy
	components[componentIndex].RestartPolicy = input.RestartPolicy
	component := components[componentIndex]
	if oldName != component.Name {
		for index := range components {
			for dependencyIndex := range components[index].Dependencies {
				if components[index].Dependencies[dependencyIndex].Name == oldName {
					components[index].Dependencies[dependencyIndex].Name = component.Name
				}
			}
		}
	}
	if err := validateVersionComponents(components); err != nil {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := s.application.UpdateVersionComponentBasic(ctx, projectId, component, oldName); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Component '"+component.Name+"' already exists")
		}
		if errors.Is(err, repository.ErrMissingReference) {
			return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Artifact registry does not exist")
		}
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to update component", err)
	}
	return s.versionComponentById(ctx, projectId, version.Id, component.Id)
}

func (s Service) UpdateVersionComponentIdentity(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentIdentityUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.User = model.EffectiveComponentUser(input.User)
		component.GroupAdd = append([]string(nil), input.GroupAdd...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentIdentity(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentRuntime(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentRuntimeUpdateInput) (model.VersionComponent, error) {
	healthcheck, err := componentHealthcheckFromInput(input.Healthcheck)
	if err != nil {
		return model.VersionComponent{}, err
	}
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Healthcheck = healthcheck
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentRuntime(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentEndpoints(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentEndpointsUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Endpoints = append([]model.VersionComponentEndpoint(nil), input.Endpoints...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentEndpoints(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentEnv(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentEnvUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Env = append([]model.VersionComponentEnv(nil), input.Env...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentEnv(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentMounts(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentMountsUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Mounts = append([]model.VersionComponentMount(nil), input.Mounts...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentMounts(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentDependencies(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentDependenciesUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Dependencies = append([]model.VersionComponentDependency(nil), input.Dependencies...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentDependencies(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentAdvanced(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentAdvancedUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Resources = cloneComponentResources(input.Resources)
		component.Tmpfs = append([]model.VersionComponentTmpfs(nil), input.Tmpfs...)
		component.Ulimits = append([]model.VersionComponentUlimit(nil), input.Ulimits...)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentAdvanced(ctx, projectId, component)
	})
}

func (s Service) UpdateVersionComponentDevices(ctx context.Context, userId string, projectId string, versionId string, componentId string, input applicationdto.VersionComponentDevicesUpdateInput) (model.VersionComponent, error) {
	return s.updateVersionComponentGroup(ctx, userId, projectId, versionId, componentId, func(component *model.VersionComponent) {
		component.Devices = cloneComponentDeviceRequests(input.Devices)
	}, func(ctx context.Context, projectId string, component model.VersionComponent, _ string) error {
		return s.application.UpdateVersionComponentDevices(ctx, projectId, component)
	})
}

func (s Service) updateVersionComponentGroup(ctx context.Context, userId string, projectId string, versionId string, componentId string, update func(*model.VersionComponent), persist func(context.Context, string, model.VersionComponent, string) error) (model.VersionComponent, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return model.VersionComponent{}, err
	}
	if version.Status != status.VersionStatusUnpublished {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Published version components cannot be changed")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	componentIndex := -1
	for index := range components {
		if components[index].Id == componentId {
			componentIndex = index
			break
		}
	}
	if componentIndex == -1 {
		return model.VersionComponent{}, apperror.New(apperror.KindNotFound, "Component "+componentId+" not found")
	}
	oldName := components[componentIndex].Name
	update(&components[componentIndex])
	component := components[componentIndex]
	if oldName != component.Name {
		for index := range components {
			for dependencyIndex := range components[index].Dependencies {
				if components[index].Dependencies[dependencyIndex].Name == oldName {
					components[index].Dependencies[dependencyIndex].Name = component.Name
				}
			}
		}
	}
	if err := validateVersionComponents(components); err != nil {
		return model.VersionComponent{}, apperror.New(apperror.KindValidation, err.Error())
	}
	if err := persist(ctx, projectId, component, oldName); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.VersionComponent{}, apperror.New(apperror.KindValidation, "Component '"+component.Name+"' already exists")
		}
		return model.VersionComponent{}, apperror.Wrap(apperror.KindInternal, "Failed to update component", err)
	}
	return s.versionComponentById(ctx, projectId, version.Id, component.Id)
}

func (s Service) DeleteVersionComponent(ctx context.Context, userId string, projectId string, versionId string, componentId string) error {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return err
	}
	if version.Status != status.VersionStatusUnpublished {
		return apperror.New(apperror.KindValidation, "Published version components cannot be changed")
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	componentIndex := -1
	for index := range components {
		if components[index].Id == componentId {
			componentIndex = index
			break
		}
	}
	if componentIndex == -1 {
		return apperror.New(apperror.KindNotFound, "Component "+componentId+" not found")
	}
	component := components[componentIndex]
	references := make([]string, 0)
	for _, candidate := range components {
		for _, dependency := range candidate.Dependencies {
			if dependency.Name == component.Name {
				references = append(references, "component "+candidate.Name)
			}
		}
	}
	if len(references) > 0 {
		return apperror.New(apperror.KindValidation, "Component is referenced by "+strings.Join(references, ", "))
	}
	if err := s.application.DeleteVersionComponent(ctx, projectId, component); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindValidation, "Component is referenced and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete component", err)
	}
	return nil
}
