package localrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

// PhysicalPathResolver maps a control-plane-visible path to the equivalent
// Docker-daemon-visible path when Orbit itself runs in a container.
type PhysicalPathResolver func(context.Context, string) (string, error)

type Runtime struct {
	pathResolver PhysicalPathResolver
	execRun      func(ctx context.Context, cwd, stdin string, stdout, stderr io.Writer, name string, args ...string) error
	locks        sync.Map
}

func NewRuntime(pathResolver PhysicalPathResolver) *Runtime {
	return &Runtime{pathResolver: pathResolver}
}

func (r *Runtime) ServiceDir(target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	if !target.IsLocal() {
		return "", errors.New("local deployment runtime received a non-local environment")
	}
	if !safePathSegment(location.Code) {
		return "", errors.New("invalid service code")
	}
	directory, err := workspacepath.NormalizeServiceDirectory(location.Directory, "")
	if err != nil {
		return "", err
	}
	return workspacepath.ExpandLocalHomePath(directory)
}

func (r *Runtime) ResolveDirectory(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	directory, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	return canonicalLocalPath(directory)
}

func (r *Runtime) ServiceDirExists(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (bool, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(serviceDir)
	if err == nil {
		return info.IsDir(), nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (r *Runtime) ComposeMountSourceDir(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	if r.pathResolver == nil {
		return "", errors.New("local Docker daemon path resolver is not configured")
	}
	serviceDir, err = canonicalLocalPath(serviceDir)
	if err != nil {
		return "", err
	}
	return r.pathResolver(ctx, serviceDir)
}

func (r *Runtime) Run(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, log io.Writer, name string, args ...string) error {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	return run(ctx, serviceDir, log, name, args...)
}

func (r *Runtime) Query(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, name string, args ...string) (string, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	return query(ctx, serviceDir, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRoot(ctx context.Context, target environmentport.Target, name string, args ...string) (string, error) {
	root, err := r.localWorkspaceRoot(target)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return "", fmt.Errorf("create local environment workspace: %w", err)
	}
	return query(ctx, root, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRootInput(ctx context.Context, target environmentport.Target, stdin []byte, name string, args ...string) (string, error) {
	root, err := r.localWorkspaceRoot(target)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return "", fmt.Errorf("create local environment workspace: %w", err)
	}
	return query(ctx, root, stdin, name, args...)
}

func (r *Runtime) ProbeLocal(ctx context.Context, environment model.Environment, access model.EnvironmentAccess) error {
	root, err := r.localWorkspaceRoot(environmentport.Target{Environment: environment, Access: access})
	if err != nil {
		return localProbeError{diagnostic: "Local Environment workspace_root must be configured."}
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return localProbeError{diagnostic: "Local deployment workspace is unavailable."}
	}
	output, err := query(ctx, root, nil, "docker", "version", "--format", "{{.Server.Version}}")
	if err != nil {
		return localProbeError{diagnostic: "Local Docker daemon is unavailable: " + strings.TrimSpace(output)}
	}
	output, err = query(ctx, root, nil, "docker", "compose", "version")
	if err != nil {
		return localProbeError{diagnostic: "Local Docker Compose is unavailable: " + strings.TrimSpace(output)}
	}
	return nil
}

type localProbeError struct{ diagnostic string }

func (e localProbeError) Error() string           { return e.diagnostic }
func (e localProbeError) ProbeDiagnostic() string { return e.diagnostic }

func (r *Runtime) localWorkspaceRoot(target environmentport.Target) (string, error) {
	if r == nil {
		return "", errors.New("local deployment runtime is not configured")
	}
	if !target.IsLocal() {
		return "", errors.New("local deployment runtime received a non-local environment")
	}
	root := strings.TrimSpace(target.Environment.WorkspaceRoot)
	if root == "" {
		return "", errors.New("local Environment workspace_root is required")
	}
	expanded, err := workspacepath.ExpandLocalHomePath(root)
	if err != nil {
		return "", err
	}
	return expanded, nil
}

func (r *Runtime) lock(ctx context.Context, key string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, _ := r.locks.LoadOrStore(key, make(chan struct{}, 1))
	gate := value.(chan struct{})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate
			return nil, err
		}
		return func() { <-gate }, nil
	}
}

func run(ctx context.Context, cwd string, log io.Writer, name string, args ...string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("command is required")
	}
	commandText := strings.Join(append([]string{name}, args...), " ")
	if _, err := fmt.Fprintf(log, "Running: %s\n", commandText); err != nil {
		return err
	}
	var output bytes.Buffer
	writer := io.MultiWriter(&output, log)
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = cwd
	command.Stdout = writer
	command.Stderr = writer
	if err := command.Run(); err != nil {
		if detail := boundedLocalOutput(output.String()); detail != "" {
			return fmt.Errorf("run %s: %w\n%s", commandText, err, detail)
		}
		return fmt.Errorf("run %s: %w", commandText, err)
	}
	return nil
}

func boundedLocalOutput(output string) string {
	const maxLocalErrorOutputBytes = 4096
	output = strings.TrimSpace(output)
	if len(output) <= maxLocalErrorOutputBytes {
		return output
	}
	return "...\n" + output[len(output)-maxLocalErrorOutputBytes:]
}

func query(ctx context.Context, cwd string, stdin []byte, name string, args ...string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("command is required")
	}
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = cwd
	if len(stdin) > 0 {
		command.Stdin = bytes.NewReader(stdin)
	}
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.String(), err
}
