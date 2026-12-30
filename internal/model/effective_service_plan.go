package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
)

// EffectiveServicePlan is the only runtime configuration consumed by preview
// and deployment. It combines a Version declaration with one Service's sparse
// component overlays and, for gateways, a platform policy.
type EffectiveServicePlan struct {
	Application Application
	Version     Version
	Service     Service
	Components  []EffectiveServiceComponent
	Gateway     *GatewayConfig
	// JoinTraefikNetwork controls the shared platform network projection for a
	// standard Service. Nil retains the product default of joining it.
	JoinTraefikNetwork *bool
}

func (p EffectiveServicePlan) JoinsTraefikNetwork() bool {
	return p.JoinTraefikNetwork == nil || *p.JoinTraefikNetwork
}

type EffectiveServiceComponent struct {
	ServiceComponentId string
	SourceComponentId  string
	Name               string
	Image              string
	ArtifactRegistryId *string
	Entrypoint         []string
	Command            []string
	User               *string
	GroupAdd           []string
	Env                []VersionComponentEnv
	Mounts             []VersionComponentMount
	Dependencies       []VersionComponentDependency
	Healthcheck        *VersionComponentHealthcheck
	Resources          *VersionComponentResources
	PullPolicy         string
	RestartPolicy      *string
	Tmpfs              []VersionComponentTmpfs
	Ulimits            []VersionComponentUlimit
	Devices            []VersionComponentDeviceRequest
	Endpoints          []VersionComponentEndpoint
}

var (
	envPlaceholderRequired        = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)
	envPlaceholderDefault         = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):-([^}]*)\}$`)
	envPlaceholderRequiredMessage = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):\?[^}]*\}$`)
)

type placeholderNeed struct {
	Required   bool
	Default    string
	HasDefault bool
}

func parsePlaceholder(value string) (string, placeholderNeed, bool) {
	if m := envPlaceholderRequiredMessage.FindStringSubmatch(value); len(m) == 2 {
		return m[1], placeholderNeed{Required: true}, true
	}
	if m := envPlaceholderRequired.FindStringSubmatch(value); len(m) == 2 {
		return m[1], placeholderNeed{Required: true}, true
	}
	if m := envPlaceholderDefault.FindStringSubmatch(value); len(m) == 3 {
		return m[1], placeholderNeed{HasDefault: true, Default: m[2]}, true
	}
	return "", placeholderNeed{}, false
}

// BuildVersionPreviewPlan creates a compose preview from version declarations
// only. It does not load or merge Service runtime overlays.
func BuildVersionPreviewPlan(app Application, version Version, declarations []VersionComponent, gateway *GatewayConfig) (EffectiveServicePlan, error) {
	if version.ApplicationId != app.Id {
		return EffectiveServicePlan{}, fmt.Errorf("version %s does not belong to application %s", version.Id, app.Id)
	}
	plan := EffectiveServicePlan{
		Application: app,
		Version:     version,
		Service: Service{
			ApplicationId: app.Id,
			VersionId:     version.Id,
			Code:          app.Code + "-preview",
		},
		Gateway:    gateway,
		Components: make([]EffectiveServiceComponent, 0, len(declarations)),
	}
	for _, declaration := range declarations {
		plan.Components = append(plan.Components, effectiveComponentFromVersion(declaration))
	}
	return plan, nil
}

// BuildEffectiveServicePlan merges one Service's sparse overlays with its
// Version declarations. Both preview and execution call this function.
func BuildEffectiveServicePlan(app Application, version Version, service Service, declarations []VersionComponent, overlays []ServiceComponent, env []ServiceEnv, gateway *GatewayConfig) (EffectiveServicePlan, string, error) {
	if service.VersionId != version.Id {
		return EffectiveServicePlan{}, "", fmt.Errorf("service %s does not select version %s", service.Id, version.Id)
	}
	serviceEnv, err := serviceEnvironmentValues(env)
	if err != nil {
		return EffectiveServicePlan{}, "", err
	}
	overlayBySource, err := indexServiceComponentOverlays(service, declarations, overlays)
	if err != nil {
		return EffectiveServicePlan{}, "", err
	}
	plan := EffectiveServicePlan{Application: app, Version: version, Service: service, Gateway: gateway, Components: make([]EffectiveServiceComponent, 0, len(declarations))}
	for _, declaration := range declarations {
		component, err := MergeServiceComponent(declaration, overlayBySource[declaration.Id], serviceEnv)
		if err != nil {
			return EffectiveServicePlan{}, "", err
		}
		plan.Components = append(plan.Components, component)
	}
	hash, err := EffectiveServicePlanHash(plan)
	if err != nil {
		return EffectiveServicePlan{}, "", err
	}
	return plan, hash, nil
}

func indexServiceComponentOverlays(service Service, declarations []VersionComponent, overlays []ServiceComponent) (map[string]ServiceComponent, error) {
	overlayBySource := make(map[string]ServiceComponent, len(overlays))
	for _, overlay := range overlays {
		if overlay.ServiceId != service.Id {
			return nil, fmt.Errorf("service component %s does not belong to service", overlay.Id)
		}
		if _, duplicate := overlayBySource[overlay.SourceVersionComponentId]; duplicate {
			return nil, fmt.Errorf("duplicate service component mapping for %s", overlay.SourceVersionComponentId)
		}
		overlayBySource[overlay.SourceVersionComponentId] = overlay
	}
	for _, declaration := range declarations {
		overlay, found := overlayBySource[declaration.Id]
		if !found {
			return nil, fmt.Errorf("service %s has no component mapping for %s", service.Id, declaration.Name)
		}
		if overlay.ComponentName != declaration.Name {
			return nil, fmt.Errorf("service component %s no longer matches declaration %s", overlay.Id, declaration.Id)
		}
	}
	if len(overlays) != len(declarations) {
		return nil, fmt.Errorf("service %s component mapping does not match selected version", service.Id)
	}
	return overlayBySource, nil
}

// MergeServiceComponent applies one sparse ServiceComponent overlay to a
// VersionComponent declaration. It is shared by the service detail read model
// and whole-service plan construction.
func MergeServiceComponent(declaration VersionComponent, overlay ServiceComponent, serviceEnv map[string]string) (EffectiveServiceComponent, error) {
	result := effectiveComponentFromVersion(declaration)
	result.ServiceComponentId = overlay.Id
	if overlay.User != nil {
		result.User = EffectiveComponentUser(overlay.User)
	}
	if overlay.GroupAdd != nil {
		result.GroupAdd = append([]string(nil), overlay.GroupAdd...)
	}
	if overlay.Entrypoint != nil {
		result.Entrypoint = cloneStringSlice(overlay.Entrypoint)
	}
	if overlay.Command != nil {
		result.Command = cloneStringSlice(overlay.Command)
	}
	if overlay.PullPolicy != nil {
		result.PullPolicy = *overlay.PullPolicy
	}
	if overlay.RestartPolicy != nil {
		result.RestartPolicy = cloneString(overlay.RestartPolicy)
	}
	// Rebuild fields that accept sparse runtime overlays. Keeping the declaration
	// values here would emit both the original and the override.
	result.Env = make([]VersionComponentEnv, 0, len(declaration.Env))
	result.Mounts = make([]VersionComponentMount, 0, len(declaration.Mounts))
	envOverlay := make(map[string]ServiceComponentEnv, len(overlay.Env))
	for _, item := range overlay.Env {
		if _, exists := envOverlay[item.Key]; exists {
			return result, fmt.Errorf("component %s has duplicate environment overlay %s", declaration.Name, item.Key)
		}
		envOverlay[item.Key] = item
	}
	for _, item := range declaration.Env {
		merged, exists := envOverlay[item.Key]
		if !exists {
			value, err := resolveServiceEnvironment(item.Value, serviceEnv)
			if err != nil {
				return result, fmt.Errorf("component %s environment %s: %w", declaration.Name, item.Key, err)
			}
			item.Value = value
			result.Env = append(result.Env, item)
			continue
		}
		switch merged.State {
		case ServiceComponentOverlayOverride:
			if merged.Value == nil {
				return result, fmt.Errorf("component %s environment overlay %s has no value", declaration.Name, item.Key)
			}
			result.Env = append(result.Env, VersionComponentEnv{Key: item.Key, Value: *merged.Value})
		case ServiceComponentOverlayDeleted:
		default:
			return result, fmt.Errorf("component %s environment overlay %s has invalid state", declaration.Name, item.Key)
		}
		delete(envOverlay, item.Key)
	}
	if len(envOverlay) != 0 {
		return result, fmt.Errorf("component %s overlays an undeclared environment value", declaration.Name)
	}

	mountOverlay := make(map[string]ServiceComponentMount, len(overlay.Mounts))
	for _, item := range overlay.Mounts {
		if _, exists := mountOverlay[item.Target]; exists {
			return result, fmt.Errorf("component %s has duplicate mount overlay %s", declaration.Name, item.Target)
		}
		mountOverlay[item.Target] = item
	}
	for _, item := range declaration.Mounts {
		merged, exists := mountOverlay[item.Target]
		if !exists {
			result.Mounts = append(result.Mounts, item)
			continue
		}
		effective, err := MergeServiceComponentMount(item, merged)
		if err != nil {
			return result, fmt.Errorf("component %s mount overlay %s: %w", declaration.Name, item.Target, err)
		}
		if effective != nil {
			result.Mounts = append(result.Mounts, *effective)
		}
		delete(mountOverlay, item.Target)
	}
	if len(mountOverlay) != 0 {
		return result, fmt.Errorf("component %s overlays an undeclared mount", declaration.Name)
	}

	result.Resources = mergeServiceResources(declaration.Resources, overlay.Resources)
	if declaration.Resources == nil && overlay.Resources != nil {
		return result, fmt.Errorf("component %s overlays undeclared resources", declaration.Name)
	}

	endpoints, err := MergeServiceComponentEndpoints(declaration, overlay)
	if err != nil {
		return result, err
	}
	result.Endpoints = endpoints
	return result, nil
}

func serviceEnvironmentValues(env []ServiceEnv) (map[string]string, error) {
	if len(env) == 0 {
		return nil, nil
	}
	values := make(map[string]string, len(env))
	for _, item := range env {
		if _, exists := values[item.Key]; exists {
			return nil, fmt.Errorf("service has duplicate environment %s", item.Key)
		}
		values[item.Key] = item.Value
	}
	return values, nil
}

func resolveServiceEnvironment(value string, serviceEnv map[string]string) (string, error) {
	key, requirement, isPlaceholder := parsePlaceholder(value)
	if !isPlaceholder {
		return value, nil
	}
	if resolved, exists := serviceEnv[key]; exists && (!requirement.Required || resolved != "") {
		return resolved, nil
	}
	if requirement.HasDefault {
		return requirement.Default, nil
	}
	return "", fmt.Errorf("requires service environment %s", key)
}

func effectiveComponentFromVersion(declaration VersionComponent) EffectiveServiceComponent {
	return EffectiveServiceComponent{
		SourceComponentId:  declaration.Id,
		Name:               declaration.Name,
		Image:              declaration.Image,
		ArtifactRegistryId: cloneString(declaration.ArtifactRegistryId),
		Entrypoint:         cloneStringSlice(declaration.Entrypoint),
		Command:            cloneStringSlice(declaration.Command),
		User:               EffectiveComponentUser(declaration.User),
		GroupAdd:           append([]string(nil), declaration.GroupAdd...),
		Env:                append([]VersionComponentEnv(nil), declaration.Env...),
		Mounts:             append([]VersionComponentMount(nil), declaration.Mounts...),
		Dependencies:       append([]VersionComponentDependency(nil), declaration.Dependencies...),
		Healthcheck:        declaration.Healthcheck,
		Resources:          declaration.Resources,
		PullPolicy:         declaration.PullPolicy,
		RestartPolicy:      declaration.RestartPolicy,
		Tmpfs:              append([]VersionComponentTmpfs(nil), declaration.Tmpfs...),
		Ulimits:            append([]VersionComponentUlimit(nil), declaration.Ulimits...),
		Devices:            append([]VersionComponentDeviceRequest(nil), declaration.Devices...),
		Endpoints:          append([]VersionComponentEndpoint(nil), declaration.Endpoints...),
	}
}

func mergeServiceResources(base *VersionComponentResources, overlay *ServiceComponentResources) *VersionComponentResources {
	if base == nil || overlay == nil {
		return base
	}
	if overlay.State == ServiceComponentOverlayDeleted {
		return nil
	}
	result := *base
	if overlay.LimitCPUs != nil {
		result.LimitCPUs = cloneString(overlay.LimitCPUs)
	}
	if overlay.LimitMemory != nil {
		result.LimitMemory = cloneString(overlay.LimitMemory)
	}
	if overlay.ReservationCPUs != nil {
		result.ReservationCPUs = cloneString(overlay.ReservationCPUs)
	}
	if overlay.ReservationMemory != nil {
		result.ReservationMemory = cloneString(overlay.ReservationMemory)
	}
	return &result
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneStringSlice(value []string) []string {
	if value == nil {
		return nil
	}
	return append([]string{}, value...)
}

// EffectiveServicePlanHash excludes identifiers, timestamps, and gateway
// configuration so it describes service configuration rather than persistence
// history or shared gateway state.
func EffectiveServicePlanHash(plan EffectiveServicePlan) (string, error) {
	type fingerprintComponent struct {
		Name               string
		Image              string
		ArtifactRegistryId *string
		Entrypoint         []string
		Command            []string
		Env                []VersionComponentEnv
		Mounts             []VersionComponentMount
		Dependencies       []VersionComponentDependency
		Healthcheck        *VersionComponentHealthcheck
		Resources          *VersionComponentResources
		PullPolicy         string
		RestartPolicy      *string
		User               *string
		GroupAdd           []string
		Tmpfs              []VersionComponentTmpfs
		Ulimits            []VersionComponentUlimit
		Devices            []VersionComponentDeviceRequest
		Endpoints          []VersionComponentEndpoint
	}
	type fingerprint struct {
		AppCode                 string
		AppKind                 string
		VersionLabel            string
		ServiceCode             string
		DeploymentDirectory     string
		DirectoryTargetRevision int64
		JoinTraefikNetwork      bool
		GatewayNetworkName      string
		Components              []fingerprintComponent
	}
	components := make([]fingerprintComponent, 0, len(plan.Components))
	for _, component := range plan.Components {
		components = append(components, fingerprintComponent{
			Name: component.Name, Image: component.Image, ArtifactRegistryId: cloneString(component.ArtifactRegistryId), Entrypoint: component.Entrypoint, Command: component.Command,
			User: EffectiveComponentUser(component.User), GroupAdd: append([]string(nil), component.GroupAdd...),
			Env: component.Env, Mounts: component.Mounts, Dependencies: component.Dependencies,
			Healthcheck: component.Healthcheck, Resources: component.Resources, PullPolicy: component.PullPolicy,
			RestartPolicy: component.RestartPolicy, Tmpfs: component.Tmpfs, Ulimits: component.Ulimits,
			Devices: component.Devices, Endpoints: component.Endpoints,
		})
	}
	sort.Slice(components, func(i, j int) bool { return components[i].Name < components[j].Name })
	gatewayNetworkName := ""
	if plan.JoinsTraefikNetwork() {
		gatewayNetworkName = GatewayNetworkName()
	}
	data := fingerprint{
		AppCode: plan.Application.Code, AppKind: plan.Application.Kind, VersionLabel: plan.Version.Label,
		ServiceCode: plan.Service.Code, DeploymentDirectory: plan.Service.DeploymentDirectory,
		DirectoryTargetRevision: plan.Service.DirectoryTargetRevision,
		JoinTraefikNetwork:      plan.JoinsTraefikNetwork(), GatewayNetworkName: gatewayNetworkName,
		Components: components,
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encode effective service plan: %w", err)
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}
