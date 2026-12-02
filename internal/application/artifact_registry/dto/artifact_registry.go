package artifactregistrydto

type CreateInput struct {
	Name         string
	Host         string
	Namespace    string
	CredentialId string
}

type UpdateInput struct {
	Name         *string
	Host         *string
	Namespace    *string
	CredentialId *string
}
