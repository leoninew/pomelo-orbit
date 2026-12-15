package dto

import "time"

type UpdateEnvironmentInput struct {
	Platform      string
	WorkspaceRoot string
}

type CreateAccessInput struct {
	Name       string
	TargetType string
	SSH        *SSHAccessInput
	Activate   *bool
}

type UpdateAccessInput struct {
	Name       string
	BindToNode bool
	SSH        *SSHAccessInput
}

type SSHAccessInput struct {
	Host               string
	Port               int
	Username           string
	HostIdentityPolicy *string
}

// InitializationInput captures the single-step Project Initialization Wizard
// environment submission. It creates or updates the physical Environment and
// its initial access and activates that access on the current Orbit node.
type InitializationInput struct {
	TargetType    string
	Platform      string
	WorkspaceRoot string
	AccessName    string
	SSH           *SSHAccessInput
}

// TargetDefinition is the complete persisted Environment + multi-access state
// used by handover workflows. It deliberately has no Project or storage identity.
type TargetDefinition struct {
	Platform       string             `json:"platform"`
	WorkspaceRoot  string             `json:"workspace_root"`
	TargetRevision int64              `json:"target_revision"`
	Accesses       []AccessDefinition `json:"accesses"`
}

type AccessDefinition struct {
	Name                string                   `json:"name"`
	TargetType          string                   `json:"target_type"`
	Revision            int64                    `json:"revision"`
	LastProbeRevision   *int64                   `json:"last_probe_revision,omitempty"`
	LastProbeStatus     *string                  `json:"last_probe_status,omitempty"`
	LastProbeAt         *time.Time               `json:"last_probe_at,omitempty"`
	LastProbeDiagnostic *string                  `json:"last_probe_diagnostic,omitempty"`
	SSH                 *SSHDefinition           `json:"ssh,omitempty"`
	Credential          *SSHCredentialDefinition `json:"credential,omitempty"`
}

type SSHDefinition struct {
	Host               string `json:"host"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	CredentialRevision int64  `json:"credential_revision"`
	HostKeyFingerprint string `json:"host_key_fingerprint,omitempty"`
	HostIdentityPolicy string `json:"host_identity_policy"`
}

// SSHCredentialDefinition carries the logical key pair, not its encrypted
// persistence representation.
type SSHCredentialDefinition struct {
	PublicKey           string `json:"public_key"`
	PrivateKey          string `json:"private_key,omitempty"`
	EncryptedPrivateKey string `json:"encrypted_private_key,omitempty"`
	Revision            int64  `json:"revision"`
}

type SSHCommandView struct {
	Environment  View
	Access       AccessView
	PublicKey    string
	KeyCreatedAt time.Time
	SourceHost   string
}

// DeploymentSSHPrivateKey is decrypted only for an SSH probe or deployment.
// It must never cross an HTTP, MCP, log, or persistence boundary.
type DeploymentSSHPrivateKey struct {
	PrivateKey string
	Passphrase string
	PublicKey  string
}

type View struct {
	Id                   string
	ProjectId            string
	Code                 string
	Platform             string
	WorkspaceRoot        string
	TargetRevision       int64
	GatewayApplicationId *string
	CurrentNodeId        string
	LocalDisplay         LocalDisplaySnapshot
	ActiveAccessId       *string
	Accesses             []AccessView
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type AccessView struct {
	Id                  string
	EnvironmentId       string
	Name                string
	TargetType          string
	LocalNodeId         *string
	SSH                 *SSHAccessView
	TargetMayBeShared   bool
	IsActiveOnNode      bool
	CanActivateOnNode   bool
	NeedsLocalClaim     bool
	Revision            int64
	LastProbeRevision   *int64
	LastProbeStatus     *string
	LastProbeAt         *time.Time
	LastProbeDiagnostic *string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type SSHAccessView struct {
	Host               string
	Port               int
	Username           string
	HasCredential      bool
	HostKeyFingerprint string
	HostIdentityPolicy string
}

type LocalDisplaySnapshot struct {
	NodeId   string
	Platform string
	Host     string
	Username string
}
