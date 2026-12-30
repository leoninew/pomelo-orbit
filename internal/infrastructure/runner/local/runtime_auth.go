package localrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/dockerauth"
)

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
