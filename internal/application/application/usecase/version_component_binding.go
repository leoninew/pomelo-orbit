package applicationsvc

import (
	"context"
	"errors"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	"github.com/leoninew/pomelo-orbit/internal/common/commandline"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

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
