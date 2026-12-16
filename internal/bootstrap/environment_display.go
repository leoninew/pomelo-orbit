package bootstrap

import (
	"fmt"
	"log/slog"
	"os"
	osuser "os/user"
	"runtime"
	"strings"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	"github.com/leoninew/pomelo-orbit/internal/config"
	runtimepath "github.com/leoninew/pomelo-orbit/internal/infrastructure/storage/local"
)

func resolveCurrentNodeId(cfg config.Config, logger *slog.Logger) (string, error) {
	return resolveNodeId(cfg, logger, runtimepath.IsRunningInContainer(), os.Hostname)
}

func resolveNodeId(cfg config.Config, logger *slog.Logger, runningInContainer bool, hostnameFn func() (string, error)) (string, error) {
	if explicit := strings.TrimSpace(cfg.Orbit.NodeId); explicit != "" {
		normalized, err := config.NormalizeNodeId(explicit)
		if err != nil {
			return "", fmt.Errorf("orbit.node_id: %w", err)
		}
		return normalized, nil
	}
	host, err := hostnameFn()
	if err != nil {
		return "", fmt.Errorf("resolve orbit.node_id from hostname: %w (configure orbit.node_id or POMELO_ORBIT_ORBIT__NODE_ID)", err)
	}
	normalized, err := config.NormalizeNodeId(host)
	if err != nil {
		return "", fmt.Errorf("resolve orbit.node_id from hostname %q: %w (configure orbit.node_id or POMELO_ORBIT_ORBIT__NODE_ID)", host, err)
	}
	if runningInContainer && logger != nil {
		logger.Warn("orbit.node_id is not explicitly configured inside a container; falling back to container hostname",
			"node_id", normalized, "env_var", "POMELO_ORBIT_ORBIT__NODE_ID")
	}
	return normalized, nil
}

func localEnvironmentDisplay(nodeId string) environmentdto.LocalDisplaySnapshot {
	snapshot := environmentdto.LocalDisplaySnapshot{
		NodeId: nodeId,
	}
	switch runtime.GOOS {
	case "linux", "windows":
		snapshot.Platform = runtime.GOOS
	}
	if host, err := os.Hostname(); err == nil {
		snapshot.Host = strings.TrimSpace(host)
	}
	if current, err := osuser.Current(); err == nil {
		snapshot.Username = sshUsernameHint(current.Username)
	}
	return snapshot
}

func sshUsernameHint(username string) string {
	username = strings.TrimSpace(username)
	if index := strings.LastIndex(username, `\`); index >= 0 && index+1 < len(username) {
		return username[index+1:]
	}
	return username
}
