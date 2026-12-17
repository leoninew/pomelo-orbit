package sshrunner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	environmentcredentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment_credential"
)

func TestWindowsPipelineRemoteEndToEnd(t *testing.T) {
	testSSHPipelineRemoteEndToEnd(t, "WINDOWS", model.EnvironmentPlatformWindows)
}

func TestLinuxPipelineRemoteEndToEnd(t *testing.T) {
	testSSHPipelineRemoteEndToEnd(t, "LINUX", model.EnvironmentPlatformLinux)
}

func testSSHPipelineRemoteEndToEnd(t *testing.T, targetName string, platform string) {
	projectId := os.Getenv("POMELO_ORBIT_" + targetName + "_PIPELINE_E2E_PROJECT_ID")
	image := os.Getenv("POMELO_ORBIT_" + targetName + "_PIPELINE_E2E_IMAGE")
	if projectId == "" || image == "" {
		t.Skipf("set %s SSH Project ID and an already-available shell image to run remote E2E", targetName)
	}
	_, sourceFile, _, _ := runtime.Caller(0)
	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(filepath.Dir(sourceFile), "../../../..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDirectory) })
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.Open(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	nodeId := cfg.Orbit.NodeId
	if nodeId == "" {
		if host, err := os.Hostname(); err == nil {
			nodeId, _ = config.NormalizeNodeId(host)
		}
	}
	target, err := environmentsvc.NewTargetResolver(environmentrepo.NewRepository(database),
		environmentcredentialrepo.NewRepository(database), cfg.Jwt.SecretKey, nodeId).ResolveProjectTarget(ctx, projectId)
	if err != nil {
		t.Fatal(err)
	}
	if override := os.Getenv("POMELO_ORBIT_" + targetName + "_PIPELINE_E2E_WORKSPACE_ROOT"); override != "" {
		target.Environment.WorkspaceRoot = override
	}
	if !target.IsSSH() || target.Environment.Platform != platform {
		t.Fatal("selected Project is not the expected SSH pipeline target")
	}
	untrustedTarget := target
	sshTarget := *target.Access.SSH
	untrustedTarget.Access.SSH = &sshTarget
	untrustedTarget.Access.SSH.HostKeyFingerprint = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if _, _, _, err := NewPipelineRuntime().RuntimeForTarget(ctx, untrustedTarget); err == nil || !strings.Contains(err.Error(), "host key fingerprint mismatch") {
		t.Fatalf("remote target accepted an untrusted host key: %v", err)
	}
	workspace, container, logs, err := NewPipelineRuntime().RuntimeForTarget(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	runner := container.(*pipelineDockerRunner)
	projectCode := strings.ToLower(targetName) + "-e2e"
	runId := projectCode + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	stageId := "stage-1"
	t.Cleanup(func() {
		cleanupCtx, stopCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCleanup()
		cleanupWorkspace := *workspace.(*pipelineWorkspace)
		cleanupWorkspace.ctx = cleanupCtx
		if err := cleanupWorkspace.RemoveRunFiles(runId); err != nil && !os.IsNotExist(err) {
			t.Errorf("cleanup remote run: %v", err)
		}
	})
	if err := workspace.CreateRunDirectories(projectCode, runId); err != nil {
		t.Fatal(err)
	}
	mounts, err := workspace.DockerStageMounts(ctx, projectCode, runId)
	if err != nil {
		t.Fatal(err)
	}
	options := pipelinerunport.RunOptions{ContainerName: "pomelo-orbit-stage-" + runId,
		Image: image, Script: "echo remote-stage-ready; echo remote-artifact > /artifacts/report.txt", Volumes: mounts}
	logPath := workspace.StageLogPath(runId, stageId)
	writer, err := logs.Writer(logPath)
	if err != nil {
		t.Fatal(err)
	}
	options.LogWriter = writer
	if _, err := writer.Write([]byte("remote-stage-started\n")); err != nil {
		t.Fatal(err)
	}
	logReader, err := logs.OpenReader(ctx, logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = logReader.Close() }()
	initialContent, _, err := logReader.Read(ctx, 0, 64*1024)
	if err != nil || !bytes.Contains(initialContent, []byte("remote-stage-started")) {
		t.Fatalf("read active remote stage log err=%v", err)
	}
	exitCode, runErr := runner.Run(ctx, options)
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if runErr != nil || exitCode != 0 {
		content, _, _ := logReader.Read(ctx, 0, 64*1024)
		t.Fatalf("remote stage exit=%d err=%v log=%s", exitCode, runErr, boundedRemoteOutput(string(content)))
	}
	content, _, err := logReader.Read(ctx, 0, 64*1024)
	if err != nil || !bytes.Contains(content, []byte("remote-stage-ready")) {
		t.Fatalf("remote log read err=%v content=%q", err, content)
	}
	more, _, err := logReader.Read(ctx, int64(len(content)), 64*1024)
	if err != nil || len(more) != 0 {
		t.Fatalf("incremental log read more=%q err=%v", more, err)
	}
	exists, err := workspace.ArtifactExists(runId, "report.txt")
	if err != nil || !exists {
		t.Fatalf("remote artifact exists=%v err=%v", exists, err)
	}
	location, err := workspace.(pipelinerunport.ArtifactLocator).ArtifactLocation(runId, "report.txt")
	if err != nil || !strings.HasPrefix(location, workspace.ArtifactsPath(runId)) {
		t.Fatalf("remote artifact location=%q err=%v", location, err)
	}
	output, err := runner.RunCommand(ctx, options, "printf collector-ready")
	if err != nil || strings.TrimSpace(output) != "collector-ready" {
		t.Fatalf("remote collector output=%q err=%v", output, err)
	}
	imageId, err := runner.ImageId(ctx, image)
	if err != nil || !strings.HasPrefix(imageId, "sha256:") {
		t.Fatalf("remote image ID=%q err=%v", imageId, err)
	}
	cancelCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	options.ContainerName += "-cancel"
	options.Script = "sleep 30"
	options.LogWriter = &bytes.Buffer{}
	_, err = runner.Run(cancelCtx, options)
	if err == nil || cancelCtx.Err() == nil {
		t.Fatalf("remote cancellation returned %v", err)
	}
	var containerState bytes.Buffer
	if err := runner.runDocker(ctx, []string{"container", "ls", "--all", "--filter", "name=^/" + options.ContainerName + "$", "--format", "{{.Names}}"}, "", &containerState, &containerState); err != nil || strings.TrimSpace(containerState.String()) != "" {
		t.Fatalf("canceled remote container was not removed: %v: %s", err, boundedRemoteOutput(containerState.String()))
	}
	if err := workspace.RemoveRunFiles(runId); err != nil {
		t.Fatal(err)
	}
	exists, err = workspace.ArtifactExists(runId, "report.txt")
	if err != nil || exists {
		t.Fatalf("remote artifact after cleanup exists=%v err=%v", exists, err)
	}
	t.Logf("%s SSH pipeline probe and runtime verified for Project %s", platform, projectId)
}
