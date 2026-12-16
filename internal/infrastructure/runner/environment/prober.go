package environmentrunner

import (
	"context"
	"errors"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	localrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/local"
	sshrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/ssh"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// Prober combines the explicit local and SSH prerequisite checks without
// allowing either target type to invoke the other's runtime.
type Prober struct {
	Local *localrunner.Runtime
	SSH   sshrunner.EnvironmentProber
}

func NewProber(local *localrunner.Runtime, ssh sshrunner.EnvironmentProber) Prober {
	return Prober{Local: local, SSH: ssh}
}

func (p Prober) Probe(ctx context.Context, environment model.Environment, access model.EnvironmentAccess, privateKey environmentdto.DeploymentSSHPrivateKey) (string, error) {
	if !access.IsSSH() {
		return "", errors.New("SSH probe received a non-SSH access")
	}
	return p.SSH.Probe(ctx, environment, access, privateKey)
}

func (p Prober) ProbeLocal(ctx context.Context, environment model.Environment, access model.EnvironmentAccess) error {
	if p.Local == nil {
		return errors.New("local environment probe is not configured")
	}
	return p.Local.ProbeLocal(ctx, environment, access)
}
