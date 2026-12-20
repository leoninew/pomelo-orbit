package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	tasksvc "github.com/leoninew/pomelo-orbit/internal/queue/task"
)

func TestPipelineRunDispatcherPreservesTaskContract(t *testing.T) {
	repo := &recordingTaskRepository{}
	dispatcher := NewPipelineRunDispatcher(tasksvc.New(repo, 1, "node-a"))

	if err := dispatcher.DispatchPipelineRun(context.Background(), pipelinerundto.PipelineRunDispatchInput{PipelineRunId: "run-1", ProjectId: "project-1"}); err != nil {
		t.Fatal(err)
	}
	if repo.taskType != status.TaskTypePipelineRunExecute {
		t.Fatalf("unexpected task type: %q", repo.taskType)
	}
	if repo.entityType != "pipeline_run" || repo.entityId != "run-1" {
		t.Fatalf("unexpected entity metadata: type=%q id=%q", repo.entityType, repo.entityId)
	}
	assertPayloadJSON(t, repo.payloadJSON, `{"pipeline_run_id":"run-1","project_id":"project-1"}`)
}

func TestDispatchersPropagateEnqueueError(t *testing.T) {
	want := errors.New("enqueue unavailable")
	tests := []struct {
		name     string
		dispatch func(PipelineRunDispatcher, DeploymentDispatcher) error
	}{
		{
			name: "pipeline_run execute",
			dispatch: func(pipelineRun PipelineRunDispatcher, _ DeploymentDispatcher) error {
				return pipelineRun.DispatchPipelineRun(context.Background(), pipelinerundto.PipelineRunDispatchInput{PipelineRunId: "run-1", ProjectId: "project-1"})
			},
		},
		{
			name: "deployment deploy",
			dispatch: func(_ PipelineRunDispatcher, deployment DeploymentDispatcher) error {
				return deployment.DispatchDeploy(context.Background(), deploymentdto.DeployDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "deploy-1"})
			},
		},
		{
			name: "deployment restart",
			dispatch: func(_ PipelineRunDispatcher, deployment DeploymentDispatcher) error {
				return deployment.DispatchRestart(context.Background(), deploymentdto.RestartDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "restart-1"})
			},
		},
		{
			name: "deployment stop",
			dispatch: func(_ PipelineRunDispatcher, deployment DeploymentDispatcher) error {
				return deployment.DispatchStop(context.Background(), deploymentdto.StopDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "stop-1"})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &recordingTaskRepository{enqueueErr: want}
			err := test.dispatch(NewPipelineRunDispatcher(tasksvc.New(repo, 1, "node-a")), NewDeploymentDispatcher(tasksvc.New(repo, 1, "node-a")))
			if !errors.Is(err, want) {
				t.Fatalf("expected enqueue error %v, got %v", want, err)
			}
		})
	}
}

func TestDeploymentDispatcherPreservesTaskContracts(t *testing.T) {
	tests := []struct {
		name     string
		dispatch func(DeploymentDispatcher) error
		taskType string
		entityId string
		payload  string
	}{
		{
			name: "deploy",
			dispatch: func(d DeploymentDispatcher) error {
				return d.DispatchDeploy(context.Background(), deploymentdto.DeployDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "deploy-1", ForceRecreate: true})
			},
			taskType: status.TaskTypeDeploymentDeploy,
			entityId: "deploy-1",
			payload:  `{"application_id":"app-1","deployment_id":"deploy-1","force_recreate":true,"project_id":"project-1"}`,
		},
		{
			name: "restart",
			dispatch: func(d DeploymentDispatcher) error {
				return d.DispatchRestart(context.Background(), deploymentdto.RestartDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "restart-1"})
			},
			taskType: status.TaskTypeDeploymentRestart,
			entityId: "restart-1",
			payload:  `{"application_id":"app-1","deployment_id":"restart-1","project_id":"project-1"}`,
		},
		{
			name: "stop",
			dispatch: func(d DeploymentDispatcher) error {
				return d.DispatchStop(context.Background(), deploymentdto.StopDispatchInput{ProjectId: "project-1", ApplicationId: "app-1", DeploymentId: "stop-1", RemoveVolumes: true})
			},
			taskType: status.TaskTypeDeploymentStop,
			entityId: "stop-1",
			payload:  `{"application_id":"app-1","deployment_id":"stop-1","remove_volumes":true,"project_id":"project-1"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &recordingTaskRepository{}
			if err := test.dispatch(NewDeploymentDispatcher(tasksvc.New(repo, 1, "node-a"))); err != nil {
				t.Fatal(err)
			}
			if repo.taskType != test.taskType {
				t.Fatalf("unexpected task type: got %q want %q", repo.taskType, test.taskType)
			}
			if repo.entityType != "deployment" || repo.entityId != test.entityId {
				t.Fatalf("unexpected entity metadata: type=%q id=%q want deployment/%s", repo.entityType, repo.entityId, test.entityId)
			}
			assertPayloadJSON(t, repo.payloadJSON, test.payload)
		})
	}
}

func assertPayloadJSON(t *testing.T, got string, want string) {
	t.Helper()
	var gotValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("decode dispatched payload: %v", err)
	}
	var wantValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("decode expected payload: %v", err)
	}
	gotJSON, err := json.Marshal(gotValue)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(wantValue)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("unexpected payload: got %s want %s", gotJSON, wantJSON)
	}
}

type recordingTaskRepository struct {
	id           string
	taskType     string
	payloadJSON  string
	maxAttempts  int
	targetNodeId string
	entityType   string
	entityId     string
	enqueueErr   error
}

func (r *recordingTaskRepository) Enqueue(_ context.Context, id string, taskType string, payloadJSON string, maxAttempts int, targetNodeId string, entityType string, entityId string) error {
	r.id = id
	r.taskType = taskType
	r.payloadJSON = payloadJSON
	r.maxAttempts = maxAttempts
	r.targetNodeId = targetNodeId
	r.entityType = entityType
	r.entityId = entityId
	return r.enqueueErr
}

func (r *recordingTaskRepository) FindById(_ context.Context, id string) (*tasksvc.Task, error) {
	return &tasksvc.Task{Id: id, TaskType: r.taskType, PayloadJSON: r.payloadJSON, MaxAttempts: r.maxAttempts, TargetNodeId: r.targetNodeId, EntityType: r.entityType, EntityId: r.entityId}, nil
}
