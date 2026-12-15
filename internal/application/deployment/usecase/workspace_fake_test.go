package deploymentsvc

import (
	"bytes"
	"context"
	"io"
	"io/fs"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type workspaceFake struct {
	dataRoot      string
	hasServiceDir bool
	staged        []deploymentport.Workspace
	removedLog    workspaceRemovedLog
	removeLogErr  error
}

type workspaceRemovedLog struct {
	serviceCode  string
	deploymentId string
}

type lifecycleCommandsFake struct{}

func (lifecycleCommandsFake) DeployDescription(string, deploymentport.DeploySettings) string {
	return "deployment command"
}
func (lifecycleCommandsFake) StopDescription(string, bool) string { return "stop command" }

func testWorkspace(dataRoot string) *workspaceFake {
	return &workspaceFake{dataRoot: dataRoot}
}

func (w *workspaceFake) ServiceDir(_ environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	return location.Directory, nil
}

func (w *workspaceFake) ServiceDirExists(context.Context, environmentport.Target, deploymentport.ServiceLocation) (bool, error) {
	return w.hasServiceDir, nil
}

func (w *workspaceFake) ComposeMountSourceDir(_ context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	return w.ServiceDir(target, location)
}

func (w *workspaceFake) StageWorkspace(_ context.Context, _ environmentport.Target, workspace deploymentport.Workspace) error {
	w.staged = append(w.staged, workspace)
	return nil
}

func (w *workspaceFake) OpenReader(context.Context, string, string) (logport.Reader, error) {
	return emptyLogReader{}, nil
}

type emptyLogReader struct{}

func (emptyLogReader) Read(context.Context, int64, int) ([]byte, bool, error) { return nil, false, nil }
func (emptyLogReader) Close() error                                           { return nil }

func (w *workspaceFake) Writer(string, string) (io.WriteCloser, error) {
	return nopWriteCloser{Writer: &bytes.Buffer{}}, nil
}

func (w *workspaceFake) Read(string, string, int) ([]byte, int, error) {
	return nil, 0, nil
}

func (w *workspaceFake) Remove(serviceCode string, deploymentId string) error {
	w.removedLog = workspaceRemovedLog{serviceCode: serviceCode, deploymentId: deploymentId}
	return w.removeLogErr
}

func (w *workspaceFake) SetMissingDeploymentLog() {
	w.removeLogErr = fs.ErrNotExist
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }

type staticTargetResolver struct {
	target environmentport.Target
	err    error
}

func (r staticTargetResolver) ResolveProjectTarget(context.Context, string) (environmentport.Target, error) {
	return r.target, r.err
}

func testSSHTarget(projectId string) environmentport.Target {
	revision := int64(1)
	status := "succeeded"
	return environmentport.Target{
		Environment: model.Environment{
			Id: "environment-1", ProjectId: projectId, Platform: model.EnvironmentPlatformLinux,
			WorkspaceRoot: "/srv/orbit", TargetRevision: revision,
		},
		Access: model.EnvironmentAccess{
			Id: "access-1", EnvironmentId: "environment-1", Name: "ssh-primary", TargetType: model.EnvironmentTargetTypeSSH,
			Revision: revision, LastProbeRevision: &revision, LastProbeStatus: &status,
			SSH: &model.EnvironmentSSHTarget{
				Host: "host.example.test", Port: 22, Username: "orbit",
				CredentialId: "credential-1", CredentialRevision: revision, HostKeyFingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde=",
			},
		},
	}
}

func (w *workspaceFake) ResolveDirectory(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	return w.ServiceDir(target, location)
}
