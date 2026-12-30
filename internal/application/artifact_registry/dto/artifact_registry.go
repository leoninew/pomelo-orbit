package artifactregistrydto

type CreateInput struct {
	Name             string
	Host             string
	Namespace        string
	PushCredentialId *string
	PullCredentialId *string
}

type UpdateInput struct {
	Name             *string
	Host             *string
	Namespace        *string
	PushCredentialId *string
	PullCredentialId *string
}

type ArtifactListInput struct {
	RepositoryId string
	PipelineId   string
	ImageName    string
	Search       string
	Page         int
	PerPage      int
}
