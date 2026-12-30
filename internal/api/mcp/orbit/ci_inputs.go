package orbit

type ciListInput struct {
	Page    int    `json:"page,omitempty"`
	PerPage int    `json:"per_page,omitempty"`
	Search  string `json:"search,omitempty"`
}

type repositoryIdInput struct {
	RepositoryId string `json:"repository_id"`
}

type repositoryCreateInput struct {
	Name              string                     `json:"name"`
	Code              string                     `json:"code"`
	RepositoryType    string                     `json:"repository_type,omitempty"`
	RepositoryUrl     string                     `json:"repository_url"`
	GitCredentialId   *string                    `json:"git_credential_id,omitempty"`
	DefaultBranch     string                     `json:"default_branch,omitempty"`
	VariableOverrides []repositoryVariableFields `json:"variable_overrides,omitempty"`
}

type repositoryUpdateInput struct {
	RepositoryId      string                      `json:"repository_id"`
	Name              *string                     `json:"name,omitempty"`
	RepositoryType    *string                     `json:"repository_type,omitempty"`
	RepositoryUrl     *string                     `json:"repository_url,omitempty"`
	GitCredentialId   *string                     `json:"git_credential_id,omitempty"`
	DefaultBranch     *string                     `json:"default_branch,omitempty"`
	VariableOverrides *[]repositoryVariableFields `json:"variable_overrides,omitempty"`
}

type repositoryVariableFields struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Default     any    `json:"default,omitempty"`
	Value       any    `json:"value,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
}

type pipelineVariableFields struct {
	repositoryVariableFields
	StageId string `json:"stage_id,omitempty"`
}

type credentialListInput struct {
	ciListInput
	Type string `json:"type,omitempty"`
}

type credentialIdInput struct {
	CredentialId string `json:"credential_id"`
}

type artifactRegistryIdInput struct {
	RegistryId string `json:"registry_id"`
}

type artifactRegistryCreateInput struct {
	Name             string  `json:"name"`
	Host             string  `json:"host"`
	Namespace        string  `json:"namespace,omitempty"`
	PushCredentialId *string `json:"push_credential_id,omitempty"`
	PullCredentialId *string `json:"pull_credential_id,omitempty"`
}

type artifactRegistryUpdateInput struct {
	RegistryId       string  `json:"registry_id"`
	Name             *string `json:"name,omitempty"`
	Host             *string `json:"host,omitempty"`
	Namespace        *string `json:"namespace,omitempty"`
	PushCredentialId *string `json:"push_credential_id,omitempty"`
	PullCredentialId *string `json:"pull_credential_id,omitempty"`
}

type stageIdInput struct {
	StageId string `json:"stage_id"`
}

type stageArtifactFields struct {
	Name      string `json:"name"`
	Collector string `json:"collector"`
	Reference string `json:"reference,omitempty"`
	Command   string `json:"command,omitempty"`
	Format    string `json:"format,omitempty"`
}

type pipelineStageCreateInput struct {
	Name        string                `json:"name"`
	Image       string                `json:"image"`
	Script      string                `json:"script,omitempty"`
	Description string                `json:"description,omitempty"`
	Artifacts   []stageArtifactFields `json:"artifacts,omitempty"`
}

type pipelineStageUpdateInput struct {
	StageId     string                 `json:"stage_id"`
	Name        *string                `json:"name,omitempty"`
	Image       *string                `json:"image,omitempty"`
	Script      *string                `json:"script,omitempty"`
	Description *string                `json:"description,omitempty"`
	Artifacts   *[]stageArtifactFields `json:"artifacts,omitempty"`
}

type pipelineListInput struct {
	ciListInput
	Kind string `json:"kind,omitempty"`
}

type pipelineIdInput struct {
	PipelineId string `json:"pipeline_id"`
}

type pipelineCreateInput struct {
	Kind                 string                   `json:"kind" jsonschema:"Only template pipelines can be created directly."`
	Name                 string                   `json:"name"`
	Description          string                   `json:"description,omitempty"`
	VariableDeclarations []pipelineVariableFields `json:"variable_declarations,omitempty"`
}

type pipelineUpdateInput struct {
	PipelineId           string                    `json:"pipeline_id"`
	Name                 *string                   `json:"name,omitempty"`
	Description          *string                   `json:"description,omitempty"`
	ApplicationId        *string                   `json:"application_id,omitempty"`
	VariableDeclarations *[]pipelineVariableFields `json:"variable_declarations,omitempty"`
}

type pipelineInstantiateInput struct {
	PipelineId          string                  `json:"pipeline_id" jsonschema:"ID of the shared source pipeline template."`
	Name                string                  `json:"name"`
	Description         string                  `json:"description,omitempty"`
	ApplicationId       *string                 `json:"application_id,omitempty"`
	RepositoryId        string                  `json:"repository_id"`
	VersionForkStrategy *string                 `json:"version_fork_strategy,omitempty"`
	FixedVersionId      *string                 `json:"fixed_version_id,omitempty"`
	ArtifactBindings    []artifactBindingFields `json:"artifact_bindings,omitempty"`
}

type artifactBindingFields struct {
	StageId       string `json:"stage_id"`
	ArtifactName  string `json:"artifact_name"`
	ComponentName string `json:"component_name"`
}

type pipelineStageImportInput struct {
	PipelineId            string   `json:"pipeline_id"`
	SourceTemplateStageId string   `json:"source_template_stage_id"`
	Name                  *string  `json:"name,omitempty"`
	Description           *string  `json:"description,omitempty"`
	DependsOn             []string `json:"depends_on,omitempty"`
	SortOrder             int      `json:"sort_order,omitempty"`
}

type stageNodeIdInput struct {
	PipelineId string `json:"pipeline_id"`
	StageId    string `json:"stage_id"`
}

type stageNodeUpdateInput struct {
	stageNodeIdInput
	Name            *string                 `json:"name,omitempty"`
	Image           *string                 `json:"image,omitempty"`
	Script          *string                 `json:"script,omitempty"`
	Description     *string                 `json:"description,omitempty"`
	DependsOn       *[]string               `json:"depends_on,omitempty"`
	SortOrder       *int                    `json:"sort_order,omitempty"`
	ArchiveBindings *[]archiveBindingFields `json:"archive_bindings,omitempty"`
}

type archiveBindingFields struct {
	ArtifactName string `json:"artifact_name"`
	RegistryId   string `json:"registry_id"`
	ImageName    string `json:"image_name"`
}

type applyPipelineTemplateInput struct {
	PipelineId                    string `json:"pipeline_id"`
	ExpectedPipelineVersion       int    `json:"expected_pipeline_version"`
	ExpectedSourceTemplateVersion int    `json:"expected_source_template_version"`
	TargetSourceTemplateVersion   int    `json:"target_source_template_version"`
}

type applyStageTemplateInput struct {
	stageNodeIdInput
	ExpectedSourceTemplateStageVersion int `json:"expected_source_template_stage_version"`
	TargetTemplateStageVersion         int `json:"target_template_stage_version"`
}

type snapshotIdInput struct {
	SnapshotId string `json:"snapshot_id"`
}
