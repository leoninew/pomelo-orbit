package servicesvc

import (
	"fmt"
	"slices"

	"github.com/leoninew/pomelo-orbit/internal/common/commandline"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func remapServiceComponents(mappings []model.ServiceComponent, declarations []model.VersionComponent) error {
	if len(mappings) != len(declarations) {
		return fmt.Errorf("selected version has incompatible component declarations")
	}
	byName := make(map[string]model.VersionComponent, len(declarations))
	for _, declaration := range declarations {
		byName[declaration.Name] = declaration
	}
	for index := range mappings {
		declaration, ok := byName[mappings[index].ComponentName]
		if !ok {
			return fmt.Errorf("selected version does not declare component %s", mappings[index].ComponentName)
		}
		if err := normalizeOverlay(&mappings[index], declaration); err != nil {
			return fmt.Errorf("component %s is incompatible: %w", declaration.Name, err)
		}
		mappings[index].SourceVersionComponentId = declaration.Id
	}
	return nil
}

func normalizeOverlay(component *model.ServiceComponent, declaration model.VersionComponent) error {
	if err := model.ValidateComponentIdentity(component.User, component.GroupAdd); err != nil {
		return err
	}
	if component.User != nil && *component.User != "" && declaration.User != nil && *component.User == *declaration.User {
		component.User = nil
	}
	if len(component.GroupAdd) > 0 && slices.Equal(component.GroupAdd, declaration.GroupAdd) {
		component.GroupAdd = nil
	}
	// An empty argv is an intentional override that restores the image default;
	// it must remain distinct from a nil value that inherits the declaration.
	if len(component.Entrypoint) > 0 && slices.Equal(component.Entrypoint, declaration.Entrypoint) {
		component.Entrypoint = nil
	}
	if len(component.Command) > 0 && slices.Equal(component.Command, declaration.Command) {
		component.Command = nil
	}
	if component.PullPolicy != nil {
		if !validServicePullPolicy(*component.PullPolicy) {
			return fmt.Errorf("pull_policy must be always, missing or never")
		}
		if *component.PullPolicy == declaration.PullPolicy {
			component.PullPolicy = nil
		}
	}
	if component.RestartPolicy != nil {
		if !validServiceRestartPolicy(*component.RestartPolicy) {
			return fmt.Errorf("restart_policy must be no, on-failure, always or unless-stopped")
		}
		if declaration.RestartPolicy != nil && *component.RestartPolicy == *declaration.RestartPolicy {
			component.RestartPolicy = nil
		}
	}
	allowedEnv := map[string]string{}
	for _, item := range declaration.Env {
		allowedEnv[item.Key] = item.Value
	}
	env := make([]model.ServiceComponentEnv, 0, len(component.Env))
	seenEnv := map[string]struct{}{}
	for _, item := range component.Env {
		if _, exists := seenEnv[item.Key]; exists {
			return fmt.Errorf("duplicate environment overlay %s", item.Key)
		}
		seenEnv[item.Key] = struct{}{}
		defaultValue, ok := allowedEnv[item.Key]
		if !ok {
			return fmt.Errorf("environment %s is not declared by the version", item.Key)
		}
		switch item.State {
		case model.ServiceComponentOverlayDeleted:
			if item.Value != nil {
				return fmt.Errorf("deleted environment %s cannot have a value", item.Key)
			}
			env = append(env, item)
		case model.ServiceComponentOverlayOverride:
			if item.Value == nil {
				return fmt.Errorf("environment %s requires a value", item.Key)
			}
			if *item.Value != defaultValue {
				env = append(env, item)
			}
		default:
			return fmt.Errorf("environment %s has invalid overlay state", item.Key)
		}
	}
	component.Env = env
	allowedMounts := make(map[string]model.VersionComponentMount, len(declaration.Mounts))
	for _, item := range declaration.Mounts {
		allowedMounts[item.Target] = item
	}
	mounts := make([]model.ServiceComponentMount, 0, len(component.Mounts))
	seenMount := map[string]struct{}{}
	for _, item := range component.Mounts {
		declarationMount, ok := allowedMounts[item.Target]
		if !ok {
			return fmt.Errorf("mount target %s is not declared by the version", item.Target)
		}
		if _, exists := seenMount[item.Target]; exists {
			return fmt.Errorf("duplicate mount overlay %s", item.Target)
		}
		seenMount[item.Target] = struct{}{}
		if _, err := model.MergeServiceComponentMount(declarationMount, item); err != nil {
			return fmt.Errorf("component %s mount %s: %w", declaration.Name, item.Target, err)
		}
		mounts = append(mounts, item)
	}
	component.Mounts = mounts
	if component.Resources != nil {
		resource := component.Resources
		if declaration.Resources == nil {
			return fmt.Errorf("resources are not declared by the version")
		}
		if resource.State == model.ServiceComponentOverlayDeleted {
			if resource.LimitCPUs != nil || resource.LimitMemory != nil || resource.ReservationCPUs != nil || resource.ReservationMemory != nil {
				return fmt.Errorf("deleted resources cannot have values")
			}
		} else if resource.State != model.ServiceComponentOverlayOverride {
			return fmt.Errorf("resources have invalid overlay state")
		} else if resource.LimitCPUs == nil && resource.LimitMemory == nil && resource.ReservationCPUs == nil && resource.ReservationMemory == nil {
			component.Resources = nil
		}
	}
	allowedEndpoint := map[string]model.VersionComponentEndpoint{}
	for _, endpoint := range declaration.Endpoints {
		allowedEndpoint[model.EndpointDisplayName(endpoint.Protocol, endpoint.ContainerPort)] = endpoint
	}
	endpoints := make([]model.ServiceComponentEndpoint, 0, len(component.Endpoints))
	seenEndpoint := map[string]struct{}{}
	for _, item := range component.Endpoints {
		identity := model.EndpointDisplayName(item.Protocol, item.ContainerPort)
		base, ok := allowedEndpoint[identity]
		if !ok {
			return fmt.Errorf("endpoint %s is not declared by the version", identity)
		}
		if _, exists := seenEndpoint[identity]; exists {
			return fmt.Errorf("duplicate endpoint overlay %s", identity)
		}
		seenEndpoint[identity] = struct{}{}
		if item.State == model.ServiceComponentOverlayDeleted {
			if item.Mode != nil || item.BindAddress != nil || item.ListenPort != nil || item.Entrypoint != nil || item.PathPrefix != nil {
				return fmt.Errorf("deleted endpoint %s cannot have values", identity)
			}
			endpoints = append(endpoints, item)
			continue
		}
		if item.State != model.ServiceComponentOverlayOverride {
			return fmt.Errorf("endpoint %s has invalid overlay state", identity)
		}
		if item.Mode != nil {
			if *item.Mode != "internal" && *item.Mode != "local" && *item.Mode != "host" && *item.Mode != "gateway" {
				return fmt.Errorf("endpoint %s has invalid mode", identity)
			}
			if *item.Mode == "gateway" && base.Protocol != "http" {
				return fmt.Errorf("endpoint %s gateway mode requires http", identity)
			}
		}
		changed := (item.Mode != nil && *item.Mode != base.Mode) ||
			(item.BindAddress != nil && (base.BindAddress == nil || *item.BindAddress != *base.BindAddress)) ||
			(item.ListenPort != nil && (base.ListenPort == nil || *item.ListenPort != *base.ListenPort)) ||
			(item.Entrypoint != nil && (base.Entrypoint == nil || *item.Entrypoint != *base.Entrypoint)) ||
			(item.PathPrefix != nil && (base.PathPrefix == nil || *item.PathPrefix != *base.PathPrefix))
		if changed {
			endpoints = append(endpoints, item)
		}
	}
	component.Endpoints = endpoints
	return nil
}

func overlayCommand(input *string) ([]string, error) {
	if input == nil {
		return nil, nil
	}
	command, err := commandline.Parse(*input)
	if err != nil {
		return nil, fmt.Errorf("invalid component command")
	}
	return command, nil
}

func validServicePullPolicy(value string) bool {
	return value == "always" || value == "missing" || value == "never"
}

func validServiceRestartPolicy(value string) bool {
	return value == "no" || value == "on-failure" || value == "always" || value == "unless-stopped"
}
