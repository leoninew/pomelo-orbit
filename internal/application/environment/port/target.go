package port

import (
	"context"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// Target is the fully resolved, revision-pinned deployment target for one
// Project on the current Orbit node. PrivateKey is present only for SSH and is
// never persisted or logged.
type Target struct {
	// FileScope confines managed file operations to an explicit service directory.
	FileScope   string
	Environment model.Environment
	Access      model.EnvironmentAccess
	PrivateKey  *environmentdto.DeploymentSSHPrivateKey
}

func (t Target) IsLocal() bool {
	return t.Access.IsLocal()
}

func (t Target) IsSSH() bool {
	return t.Access.IsSSH()
}

type TargetResolver interface {
	ResolveProjectTarget(ctx context.Context, projectId string) (Target, error)
}
