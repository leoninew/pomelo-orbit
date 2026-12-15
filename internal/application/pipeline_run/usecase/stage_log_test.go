package pipelinerunsvc

import (
	"bytes"
	"context"
	"strings"
	"testing"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type stageLogWorkspace struct {
	pipelinerunport.Workspace
	root string
}

func (workspace stageLogWorkspace) WorkspaceForTarget(_ context.Context, target environmentport.Target) (pipelinerunport.Workspace, error) {
	workspace.root = target.Environment.WorkspaceRoot
	return workspace, nil
}

func (workspace stageLogWorkspace) StageLogPath(runId, stageId string) string {
	return workspace.root + "/" + runId + "/" + stageId
}

type stageLogReaderStore struct {
	remoteLogStub
	closed int
}

func (store *stageLogReaderStore) OpenReader(ctx context.Context, path string) (logport.Reader, error) {
	reader, err := store.remoteLogStub.OpenReader(ctx, path)
	return trackedStageReader{Reader: reader, store: store}, err
}

type trackedStageReader struct {
	logport.Reader
	store *stageLogReaderStore
}

func (reader trackedStageReader) Close() error {
	reader.store.closed++
	return reader.Reader.Close()
}

func stageLogTestService(target environmentport.Target, stageStatus string) Service {
	run := model.PipelineRun{Id: "run-1"}
	applyRunTargetSnapshot(&run, target)
	store := runTargetLogStore{
		directTriggerPipelineRunStore: &directTriggerPipelineRunStore{run: run},
		stageRun:                      model.PipelineStageRun{Id: "stage-1", PipelineRunId: run.Id, Status: stageStatus},
	}
	return Service{
		store:          stores{project: directTriggerProjectStore{}, pipelineRun: store},
		environments:   &runTargetEnvironmentStore{target: target},
		workspace:      stageLogWorkspace{},
		targetResolver: directTriggerTargetResolver{target: target},
	}
}

func TestStageLogReadsBoundedUTF8Pages(t *testing.T) {
	target := readyLocalTarget()
	service := stageLogTestService(target, status.WorkStatusRanToCompletion)
	logs := &stageLogReaderStore{remoteLogStub: remoteLogStub{content: map[string]*bytes.Buffer{
		target.Environment.WorkspaceRoot + "/run-1/stage-1": bytes.NewBufferString("ab🍊界"),
	}}}
	service.logStore = logs
	var offset int64
	for index, page := range []struct {
		limit int
		want  pipelinerundto.StageLog
	}{
		{4, pipelinerundto.StageLog{Logs: "ab", Offset: 2, Truncated: true}},
		{2, pipelinerundto.StageLog{Offset: 2, Truncated: true}},
		{4, pipelinerundto.StageLog{Logs: "🍊", Offset: 6, Truncated: true}},
		{3, pipelinerundto.StageLog{Logs: "界", Offset: 9}},
		{3, pipelinerundto.StageLog{Offset: 9}},
	} {
		page.want.Status, page.want.IsComplete = status.WorkStatusRanToCompletion, true
		got, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", offset, page.limit)
		if err != nil || got != page.want || logs.closed != index+1 {
			t.Fatalf("page %d = %+v, err = %v, closed = %d; want %+v", index, got, err, logs.closed, page.want)
		}
		offset = got.Offset
	}
}

func TestStageLogReadsSSHFileWhenItAppears(t *testing.T) {
	service := stageLogTestService(readySSHTarget(), status.WorkStatusRunning)
	workspace, logs := &remoteWorkspaceStub{}, &remoteLogStub{}
	service.remoteRuntime = remoteResourcesStub{workspace: workspace, logs: logs}
	got, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", 7, 0)
	if err != nil || got != (pipelinerundto.StageLog{Offset: 7, Status: status.WorkStatusRunning}) {
		t.Fatalf("missing log = %+v, err = %v", got, err)
	}
	content := strings.Repeat("a", 65536)
	remaining := strings.Repeat("b", 262144)
	logs.content = map[string]*bytes.Buffer{workspace.StageLogPath("run-1", "stage-1"): bytes.NewBufferString("prefix:" + content + remaining)}
	got, err = service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", got.Offset, 0)
	if err != nil || got.Logs != content || got.Offset != 65543 || !got.Truncated || got.IsComplete {
		t.Fatalf("SSH log bytes = %d, offset = %d, truncated = %t, complete = %t, err = %v", len(got.Logs), got.Offset, got.Truncated, got.IsComplete, err)
	}
	next, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", got.Offset, len(remaining))
	if err != nil || next.Logs != remaining || next.Offset != got.Offset+int64(len(remaining)) || next.Truncated || next.IsComplete {
		t.Fatalf("maximum page: bytes = %d, offset = %d, truncated = %t, complete = %t, err = %v", len(next.Logs), next.Offset, next.Truncated, next.IsComplete, err)
	}
}

func TestStageLogResumesCharacterSplitAcrossAppends(t *testing.T) {
	target := readyLocalTarget()
	service := stageLogTestService(target, status.WorkStatusRunning)
	const output = "A界"
	content := bytes.NewBufferString(output[:2])
	service.logStore = &remoteLogStub{content: map[string]*bytes.Buffer{target.Environment.WorkspaceRoot + "/run-1/stage-1": content}}
	first, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", 0, 0)
	if err != nil || first.Logs != "A" || first.Offset != 1 || !first.Truncated {
		t.Fatalf("partial write = %+v, err = %v", first, err)
	}
	content.WriteString(output[2:])
	next, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", first.Offset, 0)
	if err != nil || next.Logs != "界" || next.Offset != int64(len(output)) || next.Truncated {
		t.Fatalf("completed write = %+v, err = %v", next, err)
	}
}

func TestStageLogRejectsInvalidBounds(t *testing.T) {
	for _, bounds := range []struct {
		offset int64
		limit  int
	}{{-1, 0}, {0, -1}, {0, 262145}} {
		_, err := (Service{}).StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", bounds.offset, bounds.limit)
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("bounds %+v: got %v", bounds, err)
		}
	}
}

func TestStageLogRejectsChangedEnvironmentAndAllowsCrossAccessRead(t *testing.T) {
	local := stageLogTestService(readyLocalTarget(), status.WorkStatusRunning)
	local.environments.(*runTargetEnvironmentStore).target.Environment.TargetRevision++
	if _, err := local.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", 0, 0); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("StageLog after target_revision change = %v", err)
	}

	// Historical run created via local access on node A can be read via SSH access on node B
	// when environment_id and target_revision remain unchanged.
	crossNode := stageLogTestService(readyLocalTarget(), status.WorkStatusRanToCompletion)
	sshTarget := readySSHTarget()
	workspace := &remoteWorkspaceStub{}
	logs := &remoteLogStub{content: map[string]*bytes.Buffer{
		workspace.StageLogPath("run-1", "stage-1"): bytes.NewBufferString("cross-node-log"),
	}}
	crossNode.targetResolver = directTriggerTargetResolver{target: sshTarget}
	crossNode.remoteRuntime = remoteResourcesStub{workspace: workspace, logs: logs}
	got, err := crossNode.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", 0, 0)
	if err != nil || got.Logs != "cross-node-log" {
		t.Fatalf("cross-node StageLog = %+v, err = %v", got, err)
	}
}

func TestStageLogRejectsStageFromAnotherRun(t *testing.T) {
	service := stageLogTestService(readyLocalTarget(), status.WorkStatusRunning)
	store := service.store.pipelineRun.(runTargetLogStore)
	store.stageRun.PipelineRunId = "another-run"
	service.store.pipelineRun = store
	_, err := service.StageLog(t.Context(), "user-1", "project-1", "run-1", "stage-1", 0, 0)
	if !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("StageLog error = %v", err)
	}
}
