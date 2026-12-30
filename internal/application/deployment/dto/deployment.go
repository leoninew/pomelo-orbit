package dto

import (
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type DeploymentListInput struct {
	ProjectId     string
	ApplicationId string
	Status        string
	Search        string
	DateFrom      string
	DateTo        string
	Page          int
	PerPage       int
}

// DeployServiceInput describes a user-requested deployment of saved Service configuration.
type DeployServiceInput struct {
	VersionId                 *string
	DeploymentDirectory       string
	EnvironmentTargetRevision int64
	ForceRecreate             bool
	PullPolicy                *string
	JoinTraefikNetwork        *bool
}

// PreviewComposeInput controls a Compose preview without persisting a
// deployment. Nil uses the product default of joining the platform network.
type PreviewComposeInput struct {
	JoinTraefikNetwork *bool
}

type DeployServiceResult struct {
	DeploymentId string
	Warnings     []string
}

// ServiceTargetInput identifies the runtime service affected by an operation.
type ServiceTargetInput struct {
	ServiceId     string
	RemoveVolumes bool
}

// RegistryAuthTarget records non-sensitive pull-auth metadata frozen at
// deployment acceptance time. Plaintext credentials are never stored here.
type RegistryAuthTarget struct {
	RegistryId         string `json:"registry_id"`
	RegistryName       string `json:"registry_name"`
	Host               string `json:"host"`
	CredentialId       string `json:"credential_id"`
	CredentialRevision int64  `json:"credential_revision"`
}

// DeployOptionsJSON is persisted with a deployment and consumed by the worker.
type DeployOptionsJSON struct {
	ForceRecreate       bool                 `json:"force_recreate"`
	PullPolicy          string               `json:"pull_policy,omitempty"`
	RemoveVolumes       bool                 `json:"remove_volumes"`
	JoinTraefikNetwork  *bool                `json:"join_traefik_network"`
	GatewayConfig       *model.GatewayConfig `json:"gateway_config,omitempty"`
	RegistryAuthTargets []RegistryAuthTarget `json:"registry_auth_targets,omitempty"`
}

type DeployDispatchInput struct {
	ProjectId     string
	ApplicationId string
	DeploymentId  string
	ForceRecreate bool
}

type RestartDispatchInput struct {
	ProjectId     string
	ApplicationId string
	DeploymentId  string
}

type StopDispatchInput struct {
	ProjectId     string
	ApplicationId string
	DeploymentId  string
	RemoveVolumes bool
}

type DeploymentLog struct {
	Logs       string
	Offset     int
	IsComplete bool
	Status     string
}

// DeploymentWaitResult records a bounded wait over the persisted deployment
// state. TimedOut is distinct from a terminal deployment failure.
type DeploymentWaitResult struct {
	Deployment model.Deployment
	TimedOut   bool
}

// RuntimeContainer is a normalized docker compose ps record for one container.
type RuntimeContainer struct {
	Id           string
	Name         string
	Service      string
	State        string
	Status       string
	Health       string
	Image        string
	VersionId    string
	VersionLabel string
	ComponentId  string
}

// RuntimeTarget identifies one managed Compose workspace after the
// application use case has checked ownership and application scope.
type RuntimeTarget struct {
	ApplicationId    string
	ServiceId        string
	ServiceCode      string
	WorkingDirectory string
	ComposeProject   string
	ProjectId        string
}

type RuntimeComposePSResult struct {
	Target     RuntimeTarget
	Containers []RuntimeContainer
	Raw        any
}

type RuntimeTextResult struct {
	Target RuntimeTarget
	Text   string
}

type RuntimeInspectResult struct {
	Target RuntimeTarget
	Data   any
}

type DeploymentVerificationInput struct {
	StabilityWindow time.Duration
	StabilityPoll   time.Duration
}

type DeploymentVerificationResult struct {
	Conclusion  string
	Differences []string
	Evidence    map[string]any
	Summary     map[string]any
}
