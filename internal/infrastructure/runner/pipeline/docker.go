package pipelinerunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
)

var pushDigestPattern = regexp.MustCompile(`(?i)digest:\s*(sha256:[0-9a-f]{64})`)

type DockerRunner struct{}

func (DockerRunner) PublishImage(ctx context.Context, input pipelinerunport.PublishImageInput) (result pipelinerunport.PublishImageResult, err error) {
	directory, err := os.MkdirTemp("", "pomelo-orbit-docker-config-*")
	if err != nil {
		return pipelinerunport.PublishImageResult{}, fmt.Errorf("create temporary Docker configuration: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	if err := os.WriteFile(filepath.Join(directory, "config.json"), FileStoreConfig(input.RegistryHost), 0o600); err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	return PublishWithDocker(input, directory, func(args []string, stdin string, stdout, stderr io.Writer) error {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		return cmd.Run()
	})
}

func FileStoreConfig(host string) []byte {
	return fmt.Appendf(nil, `{"auths":{%q:{}}}`, host)
}

const (
	maxPublishErrorLines = 5
	maxPublishErrorRunes = 512
)

func PublishWithDocker(input pipelinerunport.PublishImageInput, directory string, run func(args []string, stdin string, stdout, stderr io.Writer) error) (pipelinerunport.PublishImageResult, error) {
	logWriter := &syncWriter{writer: input.LogWriter}
	if _, err := runPublishStep("docker login", []string{"--config", directory, "login", "--username", input.Username, "--password-stdin", input.RegistryHost}, input.Password+"\n", logWriter, run); err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	if _, err := runPublishStep("docker tag", []string{"tag", input.ImageId, input.TargetRef}, "", logWriter, run); err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	pushOutput, err := runPublishStep("docker push", []string{"--config", directory, "push", input.TargetRef}, "", logWriter, run)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	digest := ExtractPushDigest(pushOutput)
	if digest == "" && strings.TrimSpace(input.TargetRef) != "" {
		var inspectOutput bytes.Buffer
		if err := run([]string{"image", "inspect", "--format", "{{json .RepoDigests}}", input.TargetRef}, "", &inspectOutput, io.Discard); err == nil {
			digest = MatchRepoDigest(inspectOutput.String(), input.TargetRef)
		}
	}
	return pipelinerunport.PublishImageResult{RemoteDigest: digest}, nil
}

func runPublishStep(step string, args []string, stdin string, logWriter io.Writer, run func(args []string, stdin string, stdout, stderr io.Writer) error) (string, error) {
	var stdoutBuf, stderrBuf bytes.Buffer
	stdoutWriter := io.MultiWriter(&stdoutBuf, logWriter)
	stderrWriter := io.MultiWriter(&stderrBuf, logWriter)
	if err := run(args, stdin, stdoutWriter, stderrWriter); err != nil {
		if detail := publishFailureDetail(stderrBuf.String(), stdoutBuf.String()); detail != "" {
			return "", fmt.Errorf("%s: %w: %s", step, err, detail)
		}
		return "", fmt.Errorf("%s: %w", step, err)
	}
	return stdoutBuf.String() + "\n" + stderrBuf.String(), nil
}

func publishFailureDetail(stderrText, stdoutText string) string {
	detail := tailMeaningfulLines(stderrText, maxPublishErrorLines, maxPublishErrorRunes)
	if detail != "" {
		return detail
	}
	return tailMeaningfulLines(stdoutText, maxPublishErrorLines, maxPublishErrorRunes)
}

func tailMeaningfulLines(output string, maxLines, maxRunes int) string {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, rawLine := range rawLines {
		// Progress bars overwrite the same line using '\r'; keep only the final segment.
		if idx := strings.LastIndex(rawLine, "\r"); idx >= 0 {
			rawLine = rawLine[idx+1:]
		}
		if trimmed := strings.TrimSpace(rawLine); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	joined := strings.Join(lines, " | ")
	runes := []rune(joined)
	if len(runes) > maxRunes {
		return string(runes[len(runes)-maxRunes:])
	}
	return joined
}

func ExtractPushDigest(output string) string {
	matches := pushDigestPattern.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return ""
	}
	return strings.ToLower(matches[len(matches)-1][1])
}

func MatchRepoDigest(repoDigestsJSON string, targetRef string) string {
	var digests []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(repoDigestsJSON)), &digests); err != nil {
		return ""
	}
	address := imageAddressWithoutTag(targetRef)
	if address == "" {
		return ""
	}
	candidates := []string{address}
	if strings.HasPrefix(address, "docker.io/library/") {
		candidates = append(candidates, strings.TrimPrefix(address, "docker.io/library/"), strings.TrimPrefix(address, "docker.io/"))
	} else if strings.HasPrefix(address, "docker.io/") {
		candidates = append(candidates, strings.TrimPrefix(address, "docker.io/"))
	}
	for _, prefix := range candidates {
		needle := strings.ToLower(prefix) + "@sha256:"
		for _, entry := range digests {
			lower := strings.ToLower(strings.TrimSpace(entry))
			if !strings.HasPrefix(lower, needle) {
				continue
			}
			digest := lower[len(prefix)+1:]
			if isValidSha256Digest(digest) {
				return digest
			}
		}
	}
	return ""
}

func imageAddressWithoutTag(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if at := strings.Index(ref, "@"); at >= 0 {
		ref = ref[:at]
	}
	lastSlash := strings.LastIndex(ref, "/")
	if colon := strings.LastIndex(ref, ":"); colon > lastSlash {
		return ref[:colon]
	}
	return ref
}

func isValidSha256Digest(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	for _, ch := range value[len("sha256:"):] {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

type syncWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *syncWriter) Write(content []byte) (int, error) {
	if w.writer == nil {
		return len(content), nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(content)
}

const (
	containerStopGraceSeconds = "5"
	containerCleanupTimeout   = 30 * time.Second
)

func (DockerRunner) Run(ctx context.Context, opts pipelinerunport.RunOptions) (int, error) {
	args, err := runArgs(opts)
	if err != nil {
		return 1, err
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = opts.LogWriter
	cmd.Stderr = opts.LogWriter
	err = cmd.Run()
	if err == nil {
		return 0, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		if cleanupErr := stopAndRemoveContainer(opts.ContainerName); cleanupErr != nil {
			return 1, fmt.Errorf("%w; clean up canceled container: %v", ctxErr, cleanupErr)
		}
		return 1, ctxErr
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), nil
	}
	return 1, fmt.Errorf("run container: %w", err)
}

func (DockerRunner) ImageId(ctx context.Context, imageRef string) (string, error) {
	imageRef = strings.TrimSpace(imageRef)
	if imageRef == "" {
		return "", fmt.Errorf("image reference is required")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", imageRef)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := publishFailureDetail(stderr.String(), stdout.String()); detail != "" {
			return "", fmt.Errorf("inspect local image %s: %w: %s", imageRef, err, detail)
		}
		return "", fmt.Errorf("inspect local image %s: %w", imageRef, err)
	}
	imageId := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(imageId, "sha256:") || len(imageId) <= len("sha256:") {
		return "", fmt.Errorf("inspect local image %s returned invalid image Id", imageRef)
	}
	return imageId, nil
}

func (DockerRunner) RunCommand(ctx context.Context, opts pipelinerunport.RunOptions, command string) (string, error) {
	containerName := collectorContainerName(opts.ContainerName)
	args, err := commandArgs(opts, containerName, command)
	if err != nil {
		return "", err
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			if cleanupErr := stopAndRemoveContainer(containerName); cleanupErr != nil {
				return "", fmt.Errorf("%w; clean up canceled collector container: %v", ctxErr, cleanupErr)
			}
			return "", ctxErr
		}
		if detail := publishFailureDetail(stderr.String(), stdout.String()); detail != "" {
			return "", fmt.Errorf("run command collector: %w: %s", err, detail)
		}
		return "", fmt.Errorf("run command collector: %w", err)
	}
	return stdout.String(), nil
}

func runArgs(opts pipelinerunport.RunOptions) ([]string, error) {
	args := []string{"run", "--rm", "--init", "-w", "/workspace", "--entrypoint", "sh"}
	if opts.ContainerName != "" {
		args = append(args, "--name", opts.ContainerName)
	}
	for _, env := range opts.Environment {
		args = append(args, "-e", env)
	}
	for _, volume := range opts.Volumes {
		mount, err := bindMountArg(volume)
		if err != nil {
			return nil, err
		}
		args = append(args, "--mount", mount)
	}
	args = append(args, "--mount", "type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock")
	args = append(args, opts.Image, "-x", "-c", opts.Script)
	return args, nil
}

func collectorContainerName(stageContainerName string) string {
	stageContainerName = strings.TrimSpace(stageContainerName)
	if stageContainerName == "" {
		return ""
	}
	return stageContainerName + "-collector"
}

func commandArgs(opts pipelinerunport.RunOptions, containerName string, command string) ([]string, error) {
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("command collector command is required")
	}
	args := []string{"run", "--rm", "--init", "-w", "/workspace", "--entrypoint", "sh"}
	if containerName != "" {
		args = append(args, "--name", containerName)
	}
	for _, env := range opts.Environment {
		args = append(args, "-e", env)
	}
	for _, volume := range opts.Volumes {
		mount, err := bindMountArg(volume)
		if err != nil {
			return nil, err
		}
		args = append(args, "--mount", mount)
	}
	args = append(args, "--mount", "type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock")
	args = append(args, opts.Image, "-c", command)
	return args, nil
}

func stopAndRemoveContainer(containerName string) error {
	if containerName == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), containerCleanupTimeout)
	defer cancel()
	stopOutput, stopErr := exec.CommandContext(ctx, "docker", "stop", "--time", containerStopGraceSeconds, containerName).CombinedOutput()
	if stopErr != nil && isContainerGone(string(stopOutput)) {
		return nil
	}
	rmOutput, rmErr := exec.CommandContext(ctx, "docker", "rm", "--force", containerName).CombinedOutput()
	if rmErr != nil && !isContainerGone(string(rmOutput)) {
		if detail := publishFailureDetail(string(rmOutput), ""); detail != "" {
			return fmt.Errorf("docker rm --force %s: %w: %s", containerName, rmErr, detail)
		}
		return fmt.Errorf("docker rm --force %s: %w", containerName, rmErr)
	}
	return nil
}

func isContainerGone(output string) bool {
	return strings.Contains(output, "No such container") || strings.Contains(output, "already in progress")
}

func bindMountArg(volume pipelinerunport.VolumeMount) (string, error) {
	hostPath := strings.TrimSpace(volume.HostPath)
	containerPath := strings.TrimSpace(volume.ContainerPath)
	mode := strings.TrimSpace(volume.Mode)
	if hostPath == "" || containerPath == "" {
		return "", fmt.Errorf("docker bind mount requires host and container paths")
	}
	if !filepath.IsAbs(hostPath) {
		return "", fmt.Errorf("docker bind mount host path must be absolute: %s", hostPath)
	}
	mount := fmt.Sprintf("type=bind,source=%s,target=%s", hostPath, containerPath)
	if mode == "ro" {
		mount += ",readonly"
	}
	return mount, nil
}
