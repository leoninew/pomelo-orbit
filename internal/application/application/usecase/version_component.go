package applicationsvc

import (
	"context"
	"errors"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	"github.com/leoninew/pomelo-orbit/internal/common/commandline"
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

func (s Service) versionComponentsFromInputs(ctx context.Context, userId string, projectId string, inputs []applicationdto.VersionComponentInput) ([]model.VersionComponent, error) {
	// Empty is allowed for unpublished drafts; PublishVersion enforces at least one component.
	if len(inputs) == 0 {
		return []model.VersionComponent{}, nil
	}
	components := make([]model.VersionComponent, 0, len(inputs))
	for _, input := range inputs {
		name := input.Name
		resolvedImage, resolvedRegistryId, resolvedArtifactId, resolvedArtifact, err := s.resolveComponentImageBinding(
			ctx, userId, projectId, nil, input.Image, input.ArtifactRegistryId, input.ArtifactId,
		)
		if err != nil {
			return nil, err
		}
		if name == "" || resolvedImage == "" {
			return nil, apperror.New(apperror.KindValidation, "Component name and image are required")
		}
		if !applicationCreateCodePattern.MatchString(name) {
			return nil, apperror.New(apperror.KindValidation, "Component name must match ^[a-z][a-z0-9-]*$")
		}
		if !validImagePullPolicy(input.PullPolicy) {
			return nil, apperror.New(apperror.KindValidation, "Component pull_policy must be always, missing or never")
		}
		entrypoint, err := parseComponentCommand(input.Entrypoint)
		if err != nil {
			return nil, err
		}
		command, err := parseComponentCommand(input.Command)
		if err != nil {
			return nil, err
		}
		healthcheck, err := componentHealthcheckFromInput(input.Healthcheck)
		if err != nil {
			return nil, err
		}
		components = append(components, model.VersionComponent{
			Name: name, Image: resolvedImage,
			ArtifactRegistryId: resolvedRegistryId,
			ArtifactId:         resolvedArtifactId,
			Artifact:           resolvedArtifact,
			Entrypoint:         entrypoint, Command: command,
			Env: append([]model.VersionComponentEnv(nil), input.Env...), Endpoints: append([]model.VersionComponentEndpoint(nil), input.Endpoints...),
			Mounts:       append([]model.VersionComponentMount(nil), input.Mounts...),
			Dependencies: append([]model.VersionComponentDependency(nil), input.Dependencies...), Healthcheck: healthcheck,
			Resources: cloneComponentResources(input.Resources), PullPolicy: input.PullPolicy, RestartPolicy: input.RestartPolicy,
			User: model.EffectiveComponentUser(input.User), GroupAdd: append([]string(nil), input.GroupAdd...),
			Tmpfs: append([]model.VersionComponentTmpfs(nil), input.Tmpfs...), Ulimits: append([]model.VersionComponentUlimit(nil), input.Ulimits...),
			Devices: cloneComponentDeviceRequests(input.Devices),
		})
	}
	return components, nil
}

func (s Service) resolveComponentImageBinding(
	ctx context.Context,
	userId string,
	projectId string,
	current *model.VersionComponent,
	image string,
	reqRegistryId *string,
	reqArtifactId *string,
) (resolvedImage string, registryId *string, artifactId *string, artifact *model.VersionComponentArtifact, err error) {
	if reqArtifactId != nil && strings.TrimSpace(*reqArtifactId) != "" {
		artId := strings.TrimSpace(*reqArtifactId)
		if s.registryArtifacts == nil {
			return "", nil, nil, nil, apperror.New(apperror.KindInternal, "registry artifact reader is not configured")
		}
		resolvedArtifact, loadErr := s.registryArtifacts.RegistryArtifact(ctx, projectId, artId)
		if errors.Is(loadErr, repository.ErrNotFound) {
			resolvedArtifact, loadErr = s.registryArtifacts.SharedRegistryArtifact(ctx, userId, artId)
		}
		if errors.Is(loadErr, repository.ErrNotFound) {
			return "", nil, nil, nil, apperror.New(apperror.KindValidation, "Artifact not found or not accessible")
		}
		if loadErr != nil {
			return "", nil, nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load artifact", loadErr)
		}
		if reqRegistryId != nil && strings.TrimSpace(*reqRegistryId) != "" {
			requestedRegistryId := strings.TrimSpace(*reqRegistryId)
			if resolvedArtifact.ArtifactRegistryId == nil || *resolvedArtifact.ArtifactRegistryId != requestedRegistryId {
				return "", nil, nil, nil, apperror.New(apperror.KindValidation, "artifact_registry_id does not match the selected artifact")
			}
		}
		sourceCommit := ""
		if resolvedArtifact.SourceCommitSha != nil {
			sourceCommit = *resolvedArtifact.SourceCommitSha
		}
		idCopy := resolvedArtifact.Id
		var regIdCopy *string
		if resolvedArtifact.ArtifactRegistryId != nil && strings.TrimSpace(*resolvedArtifact.ArtifactRegistryId) != "" {
			value := strings.TrimSpace(*resolvedArtifact.ArtifactRegistryId)
			if s.artifactRegistries == nil {
				return "", nil, nil, nil, apperror.New(apperror.KindInternal, "artifact registry reader is not configured")
			}
			_, regErr := s.artifactRegistries.ArtifactRegistry(ctx, value)
			switch {
			case regErr == nil:
				regIdCopy = &value
			case errors.Is(regErr, repository.ErrNotFound):
				if reqRegistryId != nil && strings.TrimSpace(*reqRegistryId) != "" {
					return "", nil, nil, nil, apperror.New(apperror.KindValidation, "Artifact registry not found")
				}
				regIdCopy = nil
			default:
				return "", nil, nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load artifact registry", regErr)
			}
		}
		return resolvedArtifact.ImageRef, regIdCopy, &idCopy, &model.VersionComponentArtifact{
			ArtifactId:       resolvedArtifact.Id,
			ArtifactName:     resolvedArtifact.Name,
			ImageRef:         resolvedArtifact.ImageRef,
			LocalImageSha256: resolvedArtifact.LocalImageSha256,
			SourceCommitSha:  sourceCommit,
		}, nil
	}

	resolvedImage = image
	if current != nil {
		if reqRegistryId == nil {
			registryId = cloneOptionalString(current.ArtifactRegistryId)
		} else if trimmed := strings.TrimSpace(*reqRegistryId); trimmed != "" {
			registryId = &trimmed
		}
	} else if reqRegistryId != nil {
		if trimmed := strings.TrimSpace(*reqRegistryId); trimmed != "" {
			registryId = &trimmed
		}
	}

	if registryId != nil {
		if s.artifactRegistries == nil {
			return "", nil, nil, nil, apperror.New(apperror.KindInternal, "artifact registry reader is not configured")
		}
		registry, loadErr := s.artifactRegistries.ArtifactRegistry(ctx, *registryId)
		if errors.Is(loadErr, repository.ErrNotFound) {
			return "", nil, nil, nil, apperror.New(apperror.KindValidation, "Artifact registry not found")
		}
		if loadErr != nil {
			return "", nil, nil, nil, apperror.Wrap(apperror.KindInternal, "Failed to load artifact registry", loadErr)
		}
		if err := model.ValidateImageMatchesRegistry(resolvedImage, registry); err != nil {
			return "", nil, nil, nil, apperror.New(apperror.KindValidation, err.Error())
		}
	}

	if current == nil {
		return resolvedImage, registryId, nil, nil, nil
	}

	explicitlyClearedArtifact := reqArtifactId != nil && strings.TrimSpace(*reqArtifactId) == ""
	imageChanged := resolvedImage != current.Image
	registryChanged := !equalOptionalString(registryId, current.ArtifactRegistryId)
	artifactImageMismatch := current.Artifact != nil && current.Artifact.ImageRef != "" && current.Artifact.ImageRef != resolvedImage
	if explicitlyClearedArtifact || imageChanged || registryChanged || artifactImageMismatch {
		return resolvedImage, registryId, nil, nil, nil
	}
	return resolvedImage, registryId, cloneOptionalString(current.ArtifactId), current.Artifact, nil
}

func cloneOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func equalOptionalString(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func cloneVersionDefinitionComponents(input []model.VersionComponent) []model.VersionComponent {
	components := make([]model.VersionComponent, 0, len(input))
	for _, component := range input {
		copied := component
		copied.Id = ""
		copied.VersionId = ""
		copied.Entrypoint = append([]string(nil), component.Entrypoint...)
		copied.Command = append([]string(nil), component.Command...)
		copied.User = model.EffectiveComponentUser(component.User)
		copied.GroupAdd = append([]string(nil), component.GroupAdd...)
		copied.Env = append([]model.VersionComponentEnv(nil), component.Env...)
		copied.Endpoints = append([]model.VersionComponentEndpoint(nil), component.Endpoints...)
		copied.Mounts = append([]model.VersionComponentMount(nil), component.Mounts...)
		copied.Dependencies = append([]model.VersionComponentDependency(nil), component.Dependencies...)
		copied.Tmpfs = append([]model.VersionComponentTmpfs(nil), component.Tmpfs...)
		copied.Ulimits = append([]model.VersionComponentUlimit(nil), component.Ulimits...)
		copied.Devices = cloneComponentDeviceRequests(component.Devices)
		copied.Resources = cloneComponentResources(component.Resources)
		components = append(components, copied)
	}
	return components
}

func parseComponentCommand(input string) ([]string, error) {
	command, err := commandline.Parse(input)
	if err != nil {
		return nil, apperror.New(apperror.KindValidation, "Invalid component command")
	}
	return command, nil
}

func componentHealthcheckFromInput(input *applicationdto.VersionComponentHealthcheckInput) (*model.VersionComponentHealthcheck, error) {
	if input == nil {
		return nil, nil
	}
	return &model.VersionComponentHealthcheck{
		TestMode:      input.TestMode,
		Test:          input.Test,
		Interval:      input.Interval,
		Timeout:       input.Timeout,
		Retries:       input.Retries,
		StartPeriod:   input.StartPeriod,
		StartInterval: input.StartInterval,
		Disabled:      input.Disabled,
	}, nil
}

func cloneComponentResources(input *model.VersionComponentResources) *model.VersionComponentResources {
	if input == nil {
		return nil
	}
	copied := *input
	return &copied
}

func cloneComponentDeviceRequests(input []model.VersionComponentDeviceRequest) []model.VersionComponentDeviceRequest {
	devices := make([]model.VersionComponentDeviceRequest, 0, len(input))
	for _, device := range input {
		devices = append(devices, model.VersionComponentDeviceRequest{
			Driver: device.Driver, Count: device.Count, Capabilities: append([]string(nil), device.Capabilities...),
		})
	}
	return devices
}
