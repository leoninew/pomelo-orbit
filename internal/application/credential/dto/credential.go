package dto

import "github.com/leoninew/pomelo-orbit/internal/model"

const CredentialExportVersion = "2.0"

type CredentialCreateInput struct {
	ProjectId string
	Name      string
	Type      string
	Subtype   string
	Data      string
}

type CredentialImportInput struct {
	ProjectId string
	Version   string
	Name      string
	Type      string
	Subtype   string
	Data      string
}

type CredentialUpdateInput struct {
	Name *string
	Data *string
}

type CredentialExport struct {
	Version string
	Name    string
	Type    string
	Subtype string
	Data    string
}

type CredentialDetail struct {
	Credential model.Credential
	Data       string
}
