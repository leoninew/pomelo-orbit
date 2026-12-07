package model

import "time"

type PipelineRun struct {
	ArchiveTargets            []RunArchiveTarget
	Id                        string     `db:"id"`
	ProjectId                 *string    `db:"project_id"`
	RepositoryId              string     `db:"repository_id"`
	RepositoryName            string     `db:"repository_name"`
	SnapshotId                string     `db:"snapshot_id"`
	PipelineId                string     `db:"pipeline_id"`
	PipelineName              string     `db:"pipeline_name"`
	PipelineVersion           int        `db:"pipeline_version"`
	Trigger                   string     `db:"trigger"`
	RepositoryRef             string     `db:"repository_ref"`
	VariablesSnapshot         string     `db:"variables_snapshot"`
	Status                    string     `db:"status"`
	RetryOf                   *string    `db:"retry_of"`
	EnvironmentId             *string    `db:"environment_id"`
	EnvironmentTargetType     *string    `db:"environment_target_type"`
	EnvironmentTargetRevision *int64     `db:"environment_target_revision"`
	SSHCredentialId           *string    `db:"ssh_credential_id"`
	SSHCredentialRevision     *int64     `db:"ssh_credential_revision"`
	StartedAt                 *time.Time `db:"started_at"`
	FinishedAt                *time.Time `db:"finished_at"`
	ErrorMessage              *string    `db:"error_message"`
	CreatedAt                 time.Time  `db:"created_at"`
}

type RunArchiveTarget struct {
	StageId      string `json:"stage_id"`
	ArtifactName string `json:"artifact_name"`
	RegistryId   string `json:"registry_id"`
	RegistryName string `json:"registry_name"`
	Host         string `json:"host"`
	Namespace    string `json:"namespace"`
	ImageName    string `json:"image_name"`
	CredentialId string `json:"credential_id"`
	Tag          string `json:"tag"`
}

type PipelineStageRun struct {
	Id            string     `db:"id"`
	PipelineRunId string     `db:"pipeline_run_id"`
	StageId       string     `db:"stage_id"`
	StageName     string     `db:"stage_name"`
	Status        string     `db:"status"`
	StartedAt     *time.Time `db:"started_at"`
	FinishedAt    *time.Time `db:"finished_at"`
	ExitCode      *int       `db:"exit_code"`
	ErrorMessage  *string    `db:"error_message"`
}

type Artifact struct {
	Id                    string    `db:"id"`
	ProjectId             *string   `db:"project_id"`
	PipelineRunId         string    `db:"pipeline_run_id"`
	RepositoryId          string    `db:"repository_id"`
	RepositoryName        string    `db:"repository_name"`
	PipelineId            string    `db:"pipeline_id"`
	PipelineName          string    `db:"pipeline_name"`
	PipelineStageId       string    `db:"pipeline_stage_id"`
	StageName             string    `db:"stage_name"`
	Collector             string    `db:"collector"`
	Name                  string    `db:"name"`
	Location              *string   `db:"location"`
	Value                 *string   `db:"value"`
	ValueFormat           *string   `db:"value_format"`
	ImageRef              *string   `db:"image_ref"`
	ArtifactRegistryId    *string   `db:"artifact_registry_id"`
	ArtifactRegistryName  *string   `db:"artifact_registry_name"`
	LocalImageSha256      *string   `db:"local_image_sha256"`
	SourceArtifactId      *string   `db:"source_artifact_id"`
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

// PipelineRunVersionBinding records the single source Version and optional
// generated Version for a Run. Component-to-artifact lineage lives on the
// generated Version's components.
type PipelineRunVersionBinding struct {
	PipelineRunId         string  `db:"pipeline_run_id"`
	ApplicationId         string  `db:"application_id"`
	ApplicationName       string  `db:"application_name"`
	SourceVersionId       string  `db:"source_version_id"`
	SourceVersionLabel    string  `db:"source_version_label"`
	GeneratedVersionId    *string `db:"generated_version_id"`
	GeneratedVersionLabel *string `db:"generated_version_label"`
}
