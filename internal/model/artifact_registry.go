package model

import (
	"fmt"
	"strings"
	"time"
)

type ArtifactRegistry struct {
	Id                 string
	Name               string
	Host               string
	Namespace          string
	PushCredentialId   *string
	PushCredentialName string
	PullCredentialId   *string
	PullCredentialName string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// NormalizedRegistryHost returns a canonical lowercase registry hostname,
// folding Docker Hub's index.docker.io alias to docker.io.
func NormalizedRegistryHost(host string) string {
	normalized := strings.ToLower(strings.TrimSpace(host))
	if normalized == "index.docker.io" {
		return "docker.io"
	}
	return normalized
}

// RegistryImagePrefix returns the canonical image reference prefix for a registry
// ("<host>/" or "<host>/<namespace>/").
func RegistryImagePrefix(host, namespace string) string {
	normalizedHost := NormalizedRegistryHost(host)
	normalizedNamespace := strings.Trim(strings.TrimSpace(namespace), "/")
	if normalizedNamespace != "" {
		return normalizedHost + "/" + normalizedNamespace + "/"
	}
	return normalizedHost + "/"
}

// ValidateImageMatchesRegistry checks that an image reference (with optional tag
// or digest) starts with the registry's normalized host and optional namespace
// followed by a non-empty image path.
func ValidateImageMatchesRegistry(image string, registry ArtifactRegistry) error {
	trimmed := strings.TrimSpace(image)
	if trimmed == "" {
		return fmt.Errorf("image is required")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return fmt.Errorf("image must not contain whitespace")
	}
	refNoDigest := trimmed
	if digestIdx := strings.IndexByte(refNoDigest, '@'); digestIdx >= 0 {
		refNoDigest = refNoDigest[:digestIdx]
	}
	refPath := refNoDigest
	lastSlash := strings.LastIndexByte(refNoDigest, '/')
	lastColon := strings.LastIndexByte(refNoDigest, ':')
	if lastColon > lastSlash {
		refPath = refNoDigest[:lastColon]
	}
	hostPart, rest, hasSlash := strings.Cut(refPath, "/")
	if !hasSlash || hostPart == "" {
		return fmt.Errorf("image %q must start with %s", image, RegistryImagePrefix(registry.Host, registry.Namespace))
	}
	if NormalizedRegistryHost(hostPart) != NormalizedRegistryHost(registry.Host) {
		return fmt.Errorf("image %q does not match registry host %s", image, NormalizedRegistryHost(registry.Host))
	}
	namespace := strings.Trim(strings.TrimSpace(registry.Namespace), "/")
	if namespace != "" {
		nsPrefix := namespace + "/"
		if !strings.HasPrefix(rest, nsPrefix) {
			return fmt.Errorf("image %q must start with %s", image, RegistryImagePrefix(registry.Host, registry.Namespace))
		}
		rest = strings.TrimPrefix(rest, nsPrefix)
	}
	if rest == "" || strings.HasPrefix(rest, "/") || strings.HasSuffix(rest, "/") {
		return fmt.Errorf("image %q must include a repository path under %s", image, RegistryImagePrefix(registry.Host, registry.Namespace))
	}
	return nil
}

const (
	ArtifactStorageTypeRegistry = "registry"
	ArtifactStorageTypeLocal    = "local"
)

// RegistryArtifact records an immutable container image artifact, either pushed
// to an ArtifactRegistry (storage_type = "registry") or built locally on the
// execution environment (storage_type = "local").
// Its lifecycle is independent of PipelineRun and ArtifactRegistry deletions.
type RegistryArtifact struct {
	Id                    string    `db:"id"`
	ProjectId             string    `db:"project_id"`
	StorageType           string    `db:"storage_type"`
	ArtifactRegistryId    *string   `db:"artifact_registry_id"`
	ArtifactRegistryName  string    `db:"artifact_registry_name"`
	RegistryHost          string    `db:"registry_host"`
	RegistryNamespace     string    `db:"registry_namespace"`
	ImageName             string    `db:"image_name"`
	Tag                   string    `db:"tag"`
	ImageRef              string    `db:"image_ref"`
	RemoteDigest          *string   `db:"remote_digest"`
	LocalImageSha256      string    `db:"local_image_sha256"`
	Name                  string    `db:"name"`
	PipelineRunId         string    `db:"pipeline_run_id"`
	PipelineRunExists     bool      `db:"pipeline_run_exists"`
	RepositoryId          string    `db:"repository_id"`
	RepositoryName        string    `db:"repository_name"`
	PipelineId            string    `db:"pipeline_id"`
	PipelineName          string    `db:"pipeline_name"`
	PipelineStageId       string    `db:"pipeline_stage_id"`
	StageName             string    `db:"stage_name"`
	SourceCommitSha       *string   `db:"source_commit_sha"`
	ApplicationId         *string   `db:"application_id"`
	ApplicationName       *string   `db:"application_name"`
	SourceVersionId       *string   `db:"source_version_id"`
	SourceVersionLabel    *string   `db:"source_version_label"`
	GeneratedVersionId    *string   `db:"generated_version_id"`
	GeneratedVersionLabel *string   `db:"generated_version_label"`
	VersionComponentId    *string   `db:"version_component_id"`
	VersionComponentName  *string   `db:"version_component_name"`
	CreatedAt             time.Time `db:"created_at"`
}
