package localrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/stream"
)

const logStreamWaitDelay = 3 * time.Second

func (r *Runtime) StreamAtEnvironmentRoot(ctx context.Context, target environmentport.Target, output io.Writer, name string, args ...string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("log stream command is required")
	}
	directory, err := r.localWorkspaceRoot(target)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return fmt.Errorf("create local environment workspace: %w", err)
	}
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = directory
	command.Stdout = output
	command.WaitDelay = logStreamWaitDelay
	configureLogStreamCommand(command)
	var diagnostic stream.Diagnostic
	command.Stderr = &diagnostic
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if detail := strings.TrimSpace(diagnostic.String()); detail != "" {
			return fmt.Errorf("follow container logs: %w: %s", err, detail)
		}
		return fmt.Errorf("follow container logs: %w", err)
	}
	return nil
}
