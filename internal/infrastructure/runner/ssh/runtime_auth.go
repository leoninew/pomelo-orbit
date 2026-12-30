package sshrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/dockerauth"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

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
