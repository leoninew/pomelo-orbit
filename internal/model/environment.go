package model

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

const (
	EnvironmentTargetTypeLocal = "local"
	EnvironmentTargetTypeSSH   = "ssh"

	EnvironmentPlatformLinux   = "linux"
	EnvironmentPlatformWindows = "windows"

	EnvironmentHostIdentityPolicyNegotiated = "negotiated"
	EnvironmentHostIdentityPolicyStable     = "stable"

	EnvironmentProbeStatusSucceeded = "succeeded"
	EnvironmentProbeStatusFailed    = "failed"
)

var nodeIdPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)

func NormalizeNodeId(value string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return "", nil
	}
	if !nodeIdPattern.MatchString(normalized) {
		return "", errors.New("must be 1-128 lowercase ASCII letters, digits, '.', '_' or '-', starting with a letter or digit")
	}
	return normalized, nil
}

// Environment is the unique physical runtime target of one Project.
// project_id and gateway_application_id are logical references by design.
type Environment struct {
	Id                   string    `db:"id"`
	ProjectId            string    `db:"project_id"`
	Code                 string    `db:"code"`
	Platform             string    `db:"platform"`
	WorkspaceRoot        string    `db:"workspace_root"`
	TargetRevision       int64     `db:"target_revision"`
	GatewayApplicationId *string   `db:"gateway_application_id"`
	CreatedAt            time.Time `db:"created_at"`
	UpdatedAt            time.Time `db:"updated_at"`
}

// EnvironmentAccess represents one local or SSH access path to an Environment.
type EnvironmentAccess struct {
	Id                  string                `db:"id"`
	EnvironmentId       string                `db:"environment_id"`
	Name                string                `db:"name"`
	TargetType          string                `db:"target_type"`
	LocalNodeId         *string               `db:"local_node_id"`
	SSH                 *EnvironmentSSHTarget `db:"-"`
	Revision            int64                 `db:"revision"`
	LastProbeRevision   *int64                `db:"last_probe_revision"`
	LastProbeStatus     *string               `db:"last_probe_status"`
	LastProbeAt         *time.Time            `db:"last_probe_at"`
	LastProbeDiagnostic *string               `db:"last_probe_diagnostic"`
	CreatedAt           time.Time             `db:"created_at"`
	UpdatedAt           time.Time             `db:"updated_at"`
}

// EnvironmentSSHTarget contains data that only exists when target_type is ssh.
type EnvironmentSSHTarget struct {
	Host     string
	Port     int
	Username string
	// Credential identity is projected from the child record, never stored on EnvironmentAccess.
	CredentialId       string
	CredentialRevision int64
	HostKeyFingerprint string
	HostIdentityPolicy string
}

// EnvironmentNodeAccess records which EnvironmentAccess a specific Orbit node
// currently activates for an Environment.
type EnvironmentNodeAccess struct {
	EnvironmentId string    `db:"environment_id"`
	NodeId        string    `db:"node_id"`
	AccessId      string    `db:"access_id"`
	UpdatedAt     time.Time `db:"updated_at"`
}

func (a EnvironmentAccess) IsLocal() bool {
	return a.TargetType == EnvironmentTargetTypeLocal
}

func (a EnvironmentAccess) IsSSH() bool {
	return a.TargetType == EnvironmentTargetTypeSSH && a.SSH != nil
}

func (a EnvironmentAccess) LocalNodeIdValue() string {
	if a.LocalNodeId == nil {
		return ""
	}
	return *a.LocalNodeId
}

func (a EnvironmentAccess) HasHostKeyFingerprint() bool {
	if !a.IsSSH() {
		return false
	}
	fingerprint := strings.TrimSpace(a.SSH.HostKeyFingerprint)
	return strings.HasPrefix(fingerprint, "SHA256:") && len(fingerprint) > len("SHA256:")
}

func (a EnvironmentAccess) HasSSHCredentialBinding() bool {
	return a.IsSSH() && a.SSH.CredentialId != "" && a.SSH.CredentialRevision > 0
}
