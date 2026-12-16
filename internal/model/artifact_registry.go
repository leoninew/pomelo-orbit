package model

import "time"

type ArtifactRegistry struct {
	Id             string
	Name           string
	Host           string
	Namespace      string
	CredentialId   string
	CredentialName string
	CreatedAt      time.Time
	UpdatedAt      time.Time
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
