package localrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/dockerauth"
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

func (r *Runtime) StageWorkspace(ctx context.Context, target environmentport.Target, workspace deploymentport.Workspace) error {
	serviceDir, err := r.ServiceDir(target, workspace.Location)
	if err != nil {
		return err
	}
	unlock, err := r.lock(ctx, serviceDir)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(serviceDir, 0o750); err != nil {
		return fmt.Errorf("create local service workspace: %w", err)
	}
	for _, directory := range workspace.Directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := ensureWorkspacePath(serviceDir, directory); err != nil {
			return err
		}
		if err := os.MkdirAll(directory, 0o750); err != nil {
			return fmt.Errorf("create local mount directory: %w", err)
		}
	}
	for _, file := range workspace.Files {
		if err := r.writeFile(ctx, serviceDir, file); err != nil {
			return err
		}
	}
	if err := r.writeFile(ctx, serviceDir, deploymentport.WorkspaceFile{Path: filepath.Join(serviceDir, "docker-compose.yml"), Content: []byte(workspace.Compose), Mode: 0o600}); err != nil {
		return fmt.Errorf("write local compose configuration: %w", err)
	}
	return nil
}

func (r *Runtime) Run(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, log io.Writer, name string, args ...string) error {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	return run(ctx, serviceDir, log, name, args...)
}

func (r *Runtime) RunWithDockerAuth(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, credentials []deploymentport.RegistryCredential, log io.Writer, name string, args ...string) (err error) {
	if len(credentials) == 0 {
		return r.Run(ctx, target, location, log, name, args...)
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("command is required")
	}
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	authCreds, hosts := toDockerAuthCredentials(credentials)
	configDir, err := os.MkdirTemp("", "pomelo-orbit-docker-config-*")
	if err != nil {
		return fmt.Errorf("create local Docker configuration: %w", err)
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(configDir))
	}()
	configPath := filepath.Join(configDir, "config.json")
	if err := os.WriteFile(configPath, dockerauth.FileStoreConfig(hosts...), 0o600); err != nil {
		return fmt.Errorf("write local Docker configuration: %w", err)
	}
	execFn := r.execRun
	if execFn == nil {
		execFn = defaultExecRun
	}
	if err := dockerauth.LoginAll(ctx, configDir, authCreds, log, func(loginCtx context.Context, loginArgs []string, stdin string, stdout, stderr io.Writer) error {
		return execFn(loginCtx, serviceDir, stdin, stdout, stderr, "docker", loginArgs...)
	}); err != nil {
		return err
	}
	cmdArgs := make([]string, 0, len(args)+2)
	cmdArgs = append(cmdArgs, "--config", configDir)
	cmdArgs = append(cmdArgs, args...)
	commandText := strings.Join(append([]string{name}, cmdArgs...), " ")
	if _, err := fmt.Fprintf(log, "Running: %s\n", commandText); err != nil {
		return err
	}
	var output bytes.Buffer
	redactedLog := dockerauth.NewRedactingWriter(log, authCreds)
	writer := io.MultiWriter(&output, redactedLog)
	runErr := execFn(ctx, serviceDir, "", writer, writer, name, cmdArgs...)
	flushErr := redactedLog.Flush()
	if runErr != nil {
		redactedErr := dockerauth.RedactSecrets(runErr.Error(), authCreds)
		if detail := dockerauth.RedactSecrets(boundedLocalOutput(output.String()), authCreds); detail != "" {
			return errors.Join(fmt.Errorf("run %s: %s\n%s", commandText, redactedErr, detail), flushErr)
		}
		return errors.Join(fmt.Errorf("run %s: %s", commandText, redactedErr), flushErr)
	}
	return flushErr
}

func defaultExecRun(ctx context.Context, cwd, stdin string, stdout, stderr io.Writer, name string, args ...string) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = cwd
	if stdin != "" {
		command.Stdin = strings.NewReader(stdin)
	}
	command.Stdout = stdout
	command.Stderr = stderr
	return command.Run()
}

func toDockerAuthCredentials(credentials []deploymentport.RegistryCredential) ([]dockerauth.Credential, []string) {
	authCreds := make([]dockerauth.Credential, 0, len(credentials))
	hosts := make([]string, 0, len(credentials))
	for _, cred := range credentials {
		authCreds = append(authCreds, dockerauth.Credential{
			RegistryId:   cred.RegistryId,
			RegistryName: cred.RegistryName,
			Host:         cred.Host,
			Username:     cred.Username,
			Password:     cred.Password,
		})
		hosts = append(hosts, cred.Host)
	}
	return authCreds, hosts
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

func (r *Runtime) SyncFiles(ctx context.Context, target environmentport.Target, directory string, files []deploymentport.WorkspaceFile, pruneSuffix string) error {
	root := target.FileScope
	if root == "" {
		return errors.New("explicit service file scope is required")
	}
	directory = filepath.Clean(directory)
	if err := ensureWorkspacePath(root, directory); err != nil {
		return err
	}
	if directory == "." || !pathWithin(root, directory) {
		return errors.New("local sync directory is outside the deployment workspace")
	}
	unlock, err := r.lock(ctx, directory)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return fmt.Errorf("create local sync directory: %w", err)
	}
	keep := make(map[string]struct{}, len(files))
	for _, file := range files {
		if filepath.Dir(filepath.Clean(file.Path)) != directory || !safePathSegment(filepath.Base(file.Path)) {
			return errors.New("local sync file must be a direct child of the sync directory")
		}
		keep[filepath.Base(file.Path)] = struct{}{}
		if err := r.writeFile(ctx, directory, file); err != nil {
			return err
		}
	}
	if pruneSuffix == "" {
		return nil
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("inspect local sync directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), pruneSuffix) {
			continue
		}
		if _, found := keep[entry.Name()]; found {
			continue
		}
		if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil {
			return fmt.Errorf("prune local sync file: %w", err)
		}
	}
	return nil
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

func (r *Runtime) writeFile(ctx context.Context, serviceDir string, file deploymentport.WorkspaceFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := filepath.Clean(file.Path)
	if err := ensureWorkspacePath(serviceDir, path); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return fmt.Errorf("local workspace path %s is a directory", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect local workspace file: %w", err)
	}
	if file.IgnoreIfExists {
		if _, err := os.Stat(path); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect local workspace file: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create local workspace file parent: %w", err)
	}
	mode := fs.FileMode(file.Mode)
	staged, err := os.CreateTemp(filepath.Dir(path), ".orbit-*.tmp")
	if err != nil {
		return fmt.Errorf("create local staged file: %w", err)
	}
	defer func() { _ = os.Remove(staged.Name()) }()
	if err := staged.Chmod(mode); err != nil {
		_ = staged.Close()
		return fmt.Errorf("set local staged file mode: %w", err)
	}
	_, writeErr := staged.Write(file.Content)
	closeErr := staged.Close()
	if writeErr != nil {
		return fmt.Errorf("write local staged file: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close local staged file: %w", closeErr)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(staged.Name(), path); err != nil {
		return fmt.Errorf("commit local staged file: %w", err)
	}
	return nil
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

func ensureWorkspacePath(root, value string) error {
	canonicalRoot, err := canonicalLocalPath(root)
	if err != nil {
		return err
	}
	canonicalValue, err := canonicalLocalPath(value)
	if err != nil {
		return err
	}
	if !pathWithin(root, value) || !pathWithin(canonicalRoot, canonicalValue) {
		return errors.New("local workspace path is outside the service directory")
	}
	return nil
}

func pathWithin(root, value string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(value))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func safePathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\r\n")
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

func canonicalLocalPath(value string) (string, error) {
	value = filepath.Clean(value)
	suffix := []string{}
	for {
		resolved, err := filepath.EvalSymlinks(value)
		if err == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(value)
		if parent == value {
			return "", err
		}
		suffix = append(suffix, filepath.Base(value))
		value = parent
	}
}
