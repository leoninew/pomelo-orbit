package sshrunner

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/dockerauth"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const maxRemoteErrorOutputBytes = 4 * 1024

var windowsDrivePath = regexp.MustCompile(`^[A-Za-z]:/`)

type Runtime struct {
	dialContext func(context.Context, string, string) (net.Conn, error)
	locks       sync.Map
}

const (
	sshDialTimeout       = 15 * time.Second
	sshKeepAliveInterval = 30 * time.Second
)

func NewRuntime() *Runtime {
	dialer := net.Dialer{
		Timeout:   sshDialTimeout,
		KeepAlive: sshKeepAliveInterval,
	}
	return &Runtime{dialContext: dialer.DialContext}
}

func (r *Runtime) ServiceDir(target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	if !safePathSegment(location.Code) {
		return "", errors.New("invalid service code")
	}
	return workspacepath.NormalizeServiceDirectory(location.Directory, target.Environment.Platform)
}
func (r *Runtime) ResolveDirectory(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return "", err
	}
	defer cleanup()
	return newSFTPPathResolver(client, target.Environment.Platform).canonical(serviceDir)
}

func (r *Runtime) ComposeMountSourceDir(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	return r.ResolveDirectory(ctx, target, location)
}

func (r *Runtime) ServiceDirExists(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (bool, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return false, err
	}
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return false, err
	}
	defer cleanup()
	serviceDir, err = newSFTPPathResolver(client, target.Environment.Platform).resolve(serviceDir)
	if err != nil {
		return false, err
	}
	info, err := client.Stat(serviceDir)
	if err == nil {
		return info.IsDir(), nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("inspect remote service workspace: %w", err)
}

func (r *Runtime) StageWorkspace(ctx context.Context, target environmentport.Target, workspace deploymentport.Workspace) error {
	logicalServiceDir, err := r.ServiceDir(target, workspace.Location)
	if err != nil {
		return err
	}
	unlock, err := r.lock(ctx, target.Environment.Id+"\x00"+workspace.Location.Directory)
	if err != nil {
		return err
	}
	defer unlock()

	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	pathResolver := newSFTPPathResolver(client, target.Environment.Platform)
	serviceDir, err := pathResolver.canonical(logicalServiceDir)
	if err != nil {
		return err
	}
	if err := client.MkdirAll(serviceDir); err != nil {
		return fmt.Errorf("create remote service workspace: %w", err)
	}
	for _, directory := range workspace.Directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		directory, err = pathResolver.scoped(serviceDir, directory)
		if err != nil {
			return err
		}
		if err := client.MkdirAll(directory); err != nil {
			return fmt.Errorf("create remote mount directory: %w", err)
		}
	}
	for _, file := range workspace.Files {
		file.Path, err = pathResolver.scoped(serviceDir, file.Path)
		if err != nil {
			return err
		}
		if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, file.Path, file.Content, file.Mode, file.IgnoreIfExists, workspace.DeploymentId); err != nil {
			return err
		}
	}
	composePath, err := pathResolver.scoped(serviceDir, path.Join(serviceDir, "docker-compose.yml"))
	if err != nil {
		return err
	}
	if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, composePath, []byte(workspace.Compose), 0o600, false, workspace.DeploymentId); err != nil {
		return err
	}
	return nil
}

func (r *Runtime) Run(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, log io.Writer, name string, args ...string) error {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	command, display, err := remoteCommand(target.Environment.Platform, serviceDir, name, args...)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(log, "Running: %s\n", display); err != nil {
		return err
	}
	client, cleanup, err := r.openSSH(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("create SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	var output bytes.Buffer
	writer := &synchronizedWriter{writer: io.MultiWriter(&output, log)}
	session.Stdout = writer
	session.Stderr = writer
	if err := session.Run(command); err != nil {
		if detail := boundedRemoteOutput(output.String()); detail != "" {
			return fmt.Errorf("run remote %s: %w\n%s", display, err, detail)
		}
		return fmt.Errorf("run remote %s: %w", display, err)
	}
	return nil
}

func (r *Runtime) RunWithDockerAuth(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, credentials []deploymentport.RegistryCredential, log io.Writer, name string, args ...string) (err error) {
	if len(credentials) == 0 {
		return r.Run(ctx, target, location, log, name, args...)
	}
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	workspaceRoot := strings.TrimSpace(target.Environment.WorkspaceRoot)
	if workspaceRoot == "" {
		return errors.New("environment workspace root is required")
	}
	platform := target.Environment.Platform
	if platform != model.EnvironmentPlatformLinux && platform != model.EnvironmentPlatformWindows {
		return errors.New("unsupported environment platform")
	}
	authCreds, hosts := toDockerAuthCredentials(credentials)
	client, closeClient, err := openCancelableSFTP(ctx, r, target)
	if err != nil {
		return err
	}
	root, err := newSFTPPathResolver(client, platform).resolve(workspaceRoot)
	if err != nil {
		closeClient()
		return err
	}
	configDir := path.Join(root, ".orbit-docker-config-"+idutil.NewId())
	if err := client.MkdirAll(root); err != nil {
		closeClient()
		return fmt.Errorf("ensure remote workspace root: %w", err)
	}
	if err := client.Mkdir(configDir); err != nil {
		closeClient()
		return fmt.Errorf("create remote Docker configuration: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		err = errors.Join(err, r.removeDockerConfig(cleanupCtx, target, configDir))
	}()
	if platform == model.EnvironmentPlatformLinux {
		if err := client.Chmod(configDir, 0o700); err != nil {
			closeClient()
			return fmt.Errorf("secure remote Docker configuration: %w", err)
		}
	}
	if err := writeWorkspaceFile(ctx, client, platform, path.Join(configDir, "config.json"), dockerauth.FileStoreConfig(hosts...), 0o600, false, "auth"); err != nil {
		closeClient()
		return err
	}
	closeClient()

	if err := dockerauth.LoginAll(ctx, configDir, authCreds, log, func(loginCtx context.Context, loginArgs []string, stdin string, stdout, stderr io.Writer) error {
		return r.runRemoteWithStdin(loginCtx, target, serviceDir, stdin, stdout, stderr, "docker", loginArgs...)
	}); err != nil {
		return err
	}
	cmdArgs := make([]string, 0, len(args)+2)
	cmdArgs = append(cmdArgs, "--config", configDir)
	cmdArgs = append(cmdArgs, args...)
	_, display, err := remoteCommand(platform, serviceDir, name, cmdArgs...)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(log, "Running: %s\n", display); err != nil {
		return err
	}
	var output bytes.Buffer
	redactedLog := dockerauth.NewRedactingWriter(log, authCreds)
	writer := &synchronizedWriter{writer: io.MultiWriter(&output, redactedLog)}
	runErr := r.runRemoteWithStdin(ctx, target, serviceDir, "", writer, writer, name, cmdArgs...)
	flushErr := redactedLog.Flush()
	if runErr != nil {
		redactedErr := dockerauth.RedactSecrets(runErr.Error(), authCreds)
		if detail := dockerauth.RedactSecrets(boundedRemoteOutput(output.String()), authCreds); detail != "" {
			return errors.Join(fmt.Errorf("run remote %s: %s\n%s", display, redactedErr, detail), flushErr)
		}
		return errors.Join(fmt.Errorf("run remote %s: %s", display, redactedErr), flushErr)
	}
	return flushErr
}

func (r *Runtime) runRemoteWithStdin(ctx context.Context, target environmentport.Target, workingDirectory, stdin string, stdout, stderr io.Writer, name string, args ...string) error {
	command, _, err := remoteCommand(target.Environment.Platform, workingDirectory, name, args...)
	if err != nil {
		return err
	}
	client, cleanup, err := r.openSSH(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("create SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	stopSession := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stopSession()
	if err := ctx.Err(); err != nil {
		return err
	}
	if stdin != "" {
		session.Stdin = strings.NewReader(stdin)
	}
	session.Stdout = stdout
	session.Stderr = stderr
	return session.Run(command)
}

func (r *Runtime) removeDockerConfig(ctx context.Context, target environmentport.Target, directory string) error {
	client, closeClient, err := r.openSFTP(ctx, target)
	if err != nil {
		return fmt.Errorf("open SFTP to remove Docker configuration: %w", err)
	}
	defer closeClient()
	if err := client.RemoveAll(directory); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove remote Docker configuration: %w", err)
	}
	return nil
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
	return r.queryAt(ctx, target, serviceDir, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRoot(ctx context.Context, target environmentport.Target, name string, args ...string) (string, error) {
	return r.QueryAtEnvironmentRootInput(ctx, target, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRootInput(ctx context.Context, target environmentport.Target, stdin []byte, name string, args ...string) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	root := normalizeRemotePath(target.Environment.WorkspaceRoot)
	if root == "" {
		return "", errors.New("environment workspace root is required")
	}
	return r.queryAt(ctx, target, root, stdin, name, args...)
}

func (r *Runtime) queryAt(ctx context.Context, target environmentport.Target, workingDirectory string, stdin []byte, name string, args ...string) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	command, _, err := remoteCommand(target.Environment.Platform, workingDirectory, name, args...)
	if err != nil {
		return "", err
	}
	client, cleanup, err := r.openSSH(ctx, target)
	if err != nil {
		return "", err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("create SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	if len(stdin) > 0 {
		session.Stdin = bytes.NewReader(stdin)
	}
	if err := session.Run(command); err != nil {
		return remoteQueryDiagnostic(stdout.String(), stderr.String()), err
	}
	return stdout.String(), nil
}

func (r *Runtime) openSFTP(ctx context.Context, target environmentport.Target) (*sftp.Client, func(), error) {
	sshClient, closeSSH, err := r.openSSH(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	var client *sftp.Client
	if scope, ok := ctx.Value(sessionContextKey{}).(*runtimeSession); ok {
		client, err = scope.fileClient(sshClient)
	} else {
		client, err = sftp.NewClient(sshClient)
	}
	if err != nil {
		closeSSH()
		return nil, nil, fmt.Errorf("start SFTP client: %w", err)
	}
	return client, func() {
		if _, scoped := ctx.Value(sessionContextKey{}).(*runtimeSession); !scoped {
			_ = client.Close()
		}
		closeSSH()
	}, nil
}

func (r *Runtime) openSSH(ctx context.Context, target environmentport.Target) (*ssh.Client, func(), error) {
	if scope, ok := ctx.Value(sessionContextKey{}).(*runtimeSession); ok {
		if !scope.matches(r, target) {
			return nil, nil, errors.New("SSH runtime session target revision changed")
		}
		client, err := scope.acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		stop := context.AfterFunc(ctx, func() { scope.discard(client) })
		return client, func() {
			if !stop() {
				scope.discard(client)
			}
		}, nil
	}
	client, err := r.dialSSH(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	return client, func() {
		stop()
		_ = client.Close()
	}, nil
}

func (r *Runtime) dialSSH(ctx context.Context, target environmentport.Target) (*ssh.Client, error) {
	return r.dialSSHWithHostKey(ctx, target, nil)
}

func (r *Runtime) dialSSHWithHostKey(ctx context.Context, target environmentport.Target, observed *string) (*ssh.Client, error) {
	if r == nil || r.dialContext == nil {
		return nil, errors.New("SSH runtime dialer is not configured")
	}
	if !target.IsSSH() || target.PrivateKey == nil {
		return nil, errors.New("SSH deployment runtime received an invalid SSH target")
	}
	signer, err := parseSigner(*target.PrivateKey)
	if err != nil {
		return nil, err
	}
	sshTarget := target.Access.SSH
	address := net.JoinHostPort(strings.TrimSpace(sshTarget.Host), strconv.Itoa(sshTarget.Port))
	connection, err := r.dialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial SSH target: %w", err)
	}
	stopCancelClose := context.AfterFunc(ctx, func() { _ = connection.Close() })
	clientConfig := &ssh.ClientConfig{
		User:            sshTarget.Username,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: strictHostKeyCallback(sshTarget.HostKeyFingerprint, sshTarget.HostIdentityPolicy),
		Timeout:         sshDialTimeout,
	}
	if observed != nil {
		clientConfig.HostKeyCallback = probeHostKeyCallback(sshTarget.HostKeyFingerprint, sshTarget.HostIdentityPolicy, observed)
	}
	clientConnection, channels, requests, err := ssh.NewClientConn(connection, address, clientConfig)
	if err != nil {
		stopCancelClose()
		_ = connection.Close()
		return nil, fmt.Errorf("establish SSH connection: %w", err)
	}
	client := ssh.NewClient(clientConnection, channels, requests)
	stopCancelClose()
	if err := ctx.Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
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

func writeWorkspaceFile(ctx context.Context, client *sftp.Client, platform string, filePath string, content []byte, mode uint32, ignoreIfExists bool, revision string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	filePath = normalizeRemotePath(filePath)
	if filePath == "" {
		return errors.New("remote file path is required")
	}
	if info, err := client.Stat(filePath); err == nil {
		if info.IsDir() {
			return fmt.Errorf("remote path %s is a directory", filePath)
		}
		if ignoreIfExists {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect remote file: %w", err)
	}
	if err := client.MkdirAll(path.Dir(filePath)); err != nil {
		return fmt.Errorf("create remote file parent: %w", err)
	}
	tempPath := filePath + ".orbit-" + safeTempSuffix(revision)
	file, err := client.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open remote staged file: %w", err)
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("write remote staged file: %w", writeErr)
	}
	if closeErr != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("close remote staged file: %w", closeErr)
	}
	if platform == model.EnvironmentPlatformLinux {
		if err := client.Chmod(tempPath, os.FileMode(mode)); err != nil {
			_ = client.Remove(tempPath)
			return fmt.Errorf("set remote file mode: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		_ = client.Remove(tempPath)
		return err
	}
	if err := commitWorkspaceFile(client, platform, tempPath, filePath); err != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("commit remote staged file: %w", err)
	}
	return nil
}

type workspaceFileRenamer interface {
	Rename(string, string) error
	PosixRename(string, string) error
	Remove(string) error
}

func commitWorkspaceFile(client workspaceFileRenamer, platform, tempPath, filePath string) error {
	if platform != model.EnvironmentPlatformWindows {
		return client.PosixRename(tempPath, filePath)
	}
	if err := client.Rename(tempPath, filePath); err == nil {
		return nil
	}

	// Windows OpenSSH SFTP cannot reliably rename over an existing file.
	backupPath := tempPath + ".previous-" + idutil.NewId()
	if err := client.Rename(filePath, backupPath); err != nil {
		return fmt.Errorf("back up remote file before replacement: %w", err)
	}
	if err := client.Rename(tempPath, filePath); err != nil {
		if restoreErr := client.Rename(backupPath, filePath); restoreErr != nil {
			return errors.Join(fmt.Errorf("replace remote file: %w", err), fmt.Errorf("restore remote file: %w", restoreErr))
		}
		return fmt.Errorf("replace remote file: %w", err)
	}
	if err := client.Remove(backupPath); err != nil {
		return fmt.Errorf("remove remote file backup: %w", err)
	}
	return nil
}

func remoteCommand(platform string, workingDirectory string, name string, args ...string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return "", "", errors.New("remote command is required")
	}
	displayParts := append([]string{name}, args...)
	display := strings.Join(displayParts, " ")
	switch platform {
	case model.EnvironmentPlatformLinux:
		parts := make([]string, 0, len(args)+1)
		parts = append(parts, posixQuote(name))
		for _, arg := range args {
			parts = append(parts, posixRemoteArgument(arg))
		}
		script := "cd " + posixRemotePath(workingDirectory) + " && exec " + strings.Join(parts, " ")
		return "sh -lc " + posixQuote(script), display, nil
	case model.EnvironmentPlatformWindows:
		psArgs := make([]string, 0, len(args))
		for _, arg := range args {
			psArgs = append(psArgs, powerShellRemoteArgument(arg))
		}
		commandName := name
		switch {
		case strings.EqualFold(name, "docker"):
			commandName = "docker.exe"
		case strings.EqualFold(name, "curl"):
			commandName = "curl.exe"
		}
		script := "$ErrorActionPreference = 'Stop'; Set-Location -LiteralPath " + powerShellRemotePath(workingDirectory) + "; & " + powerShellQuote(commandName)
		if len(psArgs) > 0 {
			script += " @(" + strings.Join(psArgs, ",") + ")"
		}
		script += "; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"
		return powerShellEncodedCommand(script), display, nil
	default:
		return "", "", errors.New("unsupported environment platform")
	}
}

func normalizeRemotePath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "//") {
		return "//" + strings.TrimPrefix(path.Clean(value), "/")
	}
	return path.Clean(value)
}

type sftpHomeResolver interface {
	RealPath(string) (string, error)
}

type sftpPathResolver struct {
	client   sftpHomeResolver
	platform string
	home     string
}

func newSFTPPathResolver(client sftpHomeResolver, platform string) *sftpPathResolver {
	return &sftpPathResolver{client: client, platform: platform}
}

func (r *sftpPathResolver) resolve(value string) (string, error) {
	value = normalizeRemotePath(value)
	if value == "" {
		return "", errors.New("remote path is required")
	}
	if !isRemoteHomePath(value) {
		return value, nil
	}
	if r.home == "" {
		home, err := r.client.RealPath(".")
		if err != nil {
			return "", fmt.Errorf("resolve remote SSH home directory: %w", err)
		}
		r.home = normalizeSFTPHomePath(r.platform, home)
		if r.home == "" {
			return "", errors.New("remote SSH home directory is empty")
		}
	}
	if value == "~" {
		return r.home, nil
	}
	return path.Join(r.home, strings.TrimPrefix(value, "~/")), nil
}

// Resolve existing ancestors before appending children that staging will create.
func (r *sftpPathResolver) canonical(value string) (string, error) {
	value, err := r.resolve(value)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		resolved, err := r.client.RealPath(value)
		if err == nil {
			resolved = normalizeSFTPHomePath(r.platform, resolved)
			if resolved == "" {
				return "", errors.New("remote canonical path is empty")
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = path.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) || path.Dir(value) == value {
			return "", fmt.Errorf("resolve remote deployment path: %w", err)
		}
		suffix = append(suffix, path.Base(value))
		value = path.Dir(value)
	}
}

func (r *sftpPathResolver) scoped(root, value string) (string, error) {
	root, err := r.resolve(root)
	if err != nil {
		return "", err
	}
	value, err = r.resolve(value)
	if err != nil {
		return "", err
	}
	if !remotePathWithin(root, value, r.platform) {
		return "", errors.New("remote path is outside the service scope")
	}
	canonicalRoot, err := r.canonical(root)
	if err != nil {
		return "", err
	}
	canonicalValue, err := r.canonical(value)
	if err != nil {
		return "", err
	}
	if !remotePathWithin(canonicalRoot, canonicalValue, r.platform) {
		return "", errors.New("remote path is outside the service scope")
	}
	return value, nil
}

func normalizeSFTPHomePath(platform, home string) string {
	home = normalizeRemotePath(home)
	if platform == model.EnvironmentPlatformWindows && strings.HasPrefix(home, "/") && windowsDrivePath.MatchString(home[1:]) {
		return home[1:]
	}
	return home
}

func isRemoteHomePath(value string) bool {
	return value == "~" || strings.HasPrefix(value, "~/")
}

func posixRemotePath(value string) string {
	value = normalizeRemotePath(value)
	if !isRemoteHomePath(value) {
		return posixQuote(value)
	}
	if value == "~" {
		return `"$HOME"`
	}
	return `"$HOME"` + posixQuote(strings.TrimPrefix(value, "~"))
}

func posixRemoteArgument(value string) string {
	if strings.HasPrefix(value, "@") && isRemoteHomePath(strings.TrimPrefix(value, "@")) {
		return posixQuote("@") + posixRemotePath(strings.TrimPrefix(value, "@"))
	}
	if isRemoteHomePath(value) {
		return posixRemotePath(value)
	}
	return posixQuote(value)
}

func powerShellRemotePath(value string) string {
	value = normalizeRemotePath(value)
	if !isRemoteHomePath(value) {
		return powerShellQuote(value)
	}
	if value == "~" {
		return "$HOME"
	}
	return "(Join-Path -Path $HOME -ChildPath " + powerShellQuote(strings.TrimPrefix(value, "~/")) + ")"
}

func powerShellRemoteArgument(value string) string {
	if strings.HasPrefix(value, "@") && isRemoteHomePath(strings.TrimPrefix(value, "@")) {
		return "('@' + " + powerShellRemotePath(strings.TrimPrefix(value, "@")) + ")"
	}
	if isRemoteHomePath(value) {
		return powerShellRemotePath(value)
	}
	return powerShellQuote(value)
}

func safePathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\r\n")
}

func safeTempSuffix(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			builder.WriteRune(r)
		}
	}
	if builder.Len() == 0 {
		return "staged"
	}
	return builder.String()
}

func posixQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func powerShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

const powerShellEncodedCommandPrefix = "powershell.exe -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand "

func powerShellEncodedCommand(script string) string {
	script = "$ProgressPreference = 'SilentlyContinue'; " + script
	codeUnits := utf16.Encode([]rune(script))
	bytes := make([]byte, len(codeUnits)*2)
	for index, codeUnit := range codeUnits {
		bytes[index*2] = byte(codeUnit)
		bytes[index*2+1] = byte(codeUnit >> 8)
	}
	return powerShellEncodedCommandPrefix + base64.StdEncoding.EncodeToString(bytes)
}

func remoteQueryDiagnostic(stdout string, stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return stdout
	}
	if strings.TrimSpace(stdout) == "" {
		return stderr
	}
	return stdout + "\n" + stderr
}

func formatRemoteCommandError(prefix string, err error, stderr string, stdout string) error {
	detail := boundedRemoteOutput(stderr)
	if detail == "" {
		detail = boundedRemoteOutput(stdout)
	}
	if detail != "" {
		return fmt.Errorf("%s: %w: %s", prefix, err, detail)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}

type synchronizedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *synchronizedWriter) Write(content []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(content)
}

func boundedRemoteOutput(output string) string {
	output = strings.TrimSpace(output)
	if len(output) <= maxRemoteErrorOutputBytes {
		return output
	}
	return "...\n" + output[len(output)-maxRemoteErrorOutputBytes:]
}

func (r *Runtime) SyncFiles(ctx context.Context, target environmentport.Target, directory string, files []deploymentport.WorkspaceFile, pruneSuffix string) error {
	directory = normalizeRemotePath(directory)
	if directory == "" {
		return errors.New("remote sync directory is required")
	}
	unlock, err := r.lock(ctx, target.Environment.Id+"\x00"+directory)
	if err != nil {
		return err
	}
	defer unlock()
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	pathResolver := newSFTPPathResolver(client, target.Environment.Platform)
	directory, err = pathResolver.scoped(target.FileScope, directory)
	if err != nil {
		return err
	}
	if err := client.MkdirAll(directory); err != nil {
		return fmt.Errorf("create remote sync directory: %w", err)
	}
	keep := make(map[string]struct{}, len(files))
	for _, file := range files {
		file.Path, err = pathResolver.scoped(target.FileScope, file.Path)
		if err != nil {
			return err
		}
		if path.Dir(file.Path) != directory || !safePathSegment(path.Base(file.Path)) {
			return errors.New("remote sync file must be a direct child of the sync directory")
		}
		keep[path.Base(file.Path)] = struct{}{}
		if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, file.Path, file.Content, file.Mode, file.IgnoreIfExists, "sync"); err != nil {
			return err
		}
	}
	if pruneSuffix == "" {
		return nil
	}
	entries, err := client.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("inspect remote sync directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), pruneSuffix) {
			continue
		}
		if _, found := keep[entry.Name()]; found {
			continue
		}
		if err := client.Remove(path.Join(directory, entry.Name())); err != nil {
			return fmt.Errorf("prune remote sync file: %w", err)
		}
	}
	return nil
}

func remotePathWithin(root, value, platform string) bool {
	root, value = normalizeRemotePath(root), normalizeRemotePath(value)
	if platform == model.EnvironmentPlatformWindows {
		root, value = strings.ToLower(root), strings.ToLower(value)
	}
	return root != "" && (value == root || strings.HasPrefix(value, strings.TrimRight(root, "/")+"/"))
}
