//go:build !unit

package dialogueusecase

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/api/mcp/orbit"
	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	orbitclient "github.com/leoninew/pomelo-orbit/internal/infrastructure/mcp/orbit"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDialogueUsesOrbitRunIdsForRetryAndWait(t *testing.T) {
	runs := &dialogueCIRuns{}
	factory := orbitclient.NewFactory(func(actor, project string, options port.SessionOptions) (*mcp.Server, error) {
		if !slices.Equal(options.Toolsets, []string{"ci_run"}) || options.ReadOnly {
			t.Fatalf("session options = %#v", options)
		}
		return orbit.NewServer(orbit.Dependencies{
			ActorUserId: actor, SelectedProjectId: project, ScopeFixed: true,
			Project: dialogueCIProject{}, Environment: dialogueCIEnvironment{}, PipelineRun: runs,
		}, orbit.SessionOptions{Toolsets: []orbit.Toolset{orbit.ToolsetCIRun}})
	})
	call := func(id, name, args string) port.ToolCall {
		return port.ToolCall{Id: id, Name: name, Arguments: json.RawMessage(args)}
	}
	const finalReply = "Build A completed. Build B is still running after the wait timed out."
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{
			call("start", "orbit_trigger_pipeline", `{"pipeline_id":"pipeline-a"}`),
			call("read", "orbit_get_pipeline_run", `{"run_id":"source-b"}`),
			call("retry", "orbit_retry_pipeline_run", `{"run_id":"source-b"}`),
			call("duplicate", "orbit_trigger_pipeline", `{"pipeline_id":"pipeline-b"}`),
		}},
		{Content: "Both builds were dispatched."},
		{ToolCalls: []port.ToolCall{
			call("wait-a", "orbit_wait_pipeline_run", `{"run_id":"built-a"}`),
			call("wait-b", "orbit_wait_pipeline_run", `{"run_id":"retried-b"}`),
		}},
		{Content: finalReply},
	}}
	service := newDialogueService(llm, factory)
	var deltas []string
	result, err := service.CompleteTurnWithProgress(t.Context(), "actor", "project", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "Start pipeline A and retry source B."}},
		Toolsets: []string{"ci_run"},
	}, func(event dialoguedto.StreamEvent) {
		if event.Type == dialoguedto.StreamEventContentDelta {
			deltas = append(deltas, event.Delta)
		}
	})
	if err != nil || result.Message != finalReply || len(result.ToolCalls) != 6 || len(llm.requests) != 4 {
		t.Fatalf("turn = %+v, err = %v", result, err)
	}
	for index, tool := range result.ToolCalls {
		if tool.IsError != (index == 3) {
			t.Fatalf("unexpected tool outcome: %+v", tool)
		}
	}
	if !strings.Contains(result.ToolCalls[3].ResultJSON, "one call per Pipeline") || runs.triggers != 1 || runs.retries != 1 {
		t.Fatalf("duplicate guard = %+v, dispatched %d triggers and %d retries", result.ToolCalls[3], runs.triggers, runs.retries)
	}
	if !slices.Equal(deltas, []string{"Both builds were dispatched.", finalReply}) {
		t.Fatalf("content deltas = %q", deltas)
	}
	detail, err := service.Conversation(t.Context(), "actor", "project", result.Conversation.Id)
	if err != nil || len(detail.Messages) != 2 || !slices.Equal(detail.Messages[1].ToolCalls, result.ToolCalls) {
		t.Fatalf("Conversation() = %#v, %v", detail, err)
	}
	messages := llm.requests[2].Messages
	reminder := messages[len(messages)-1]
	if reminder.Role != "user" || !strings.Contains(reminder.Content, "orbit_wait_pipeline_run") || !strings.Contains(reminder.Content, "built-a, retried-b") {
		t.Fatalf("wait reminder = %+v", reminder)
	}
	messages = llm.requests[3].Messages
	for _, message := range messages[len(messages)-2:] {
		var observed struct {
			RunId    string `json:"run_id"`
			Status   string `json:"status"`
			TimedOut *bool  `json:"timed_out"`
		}
		if message.Role != "tool" || json.Unmarshal([]byte(message.Content), &observed) != nil || observed.TimedOut == nil {
			t.Fatalf("wait response = %+v", message)
		}
		switch message.ToolCallId {
		case "wait-a":
			if observed.RunId != "built-a" || observed.Status != status.WorkStatusRanToCompletion || *observed.TimedOut {
				t.Fatalf("completed run = %+v", observed)
			}
		case "wait-b":
			if observed.RunId != "retried-b" || observed.Status != status.WorkStatusRunning || !*observed.TimedOut {
				t.Fatalf("timed out run = %+v", observed)
			}
		default:
			t.Fatalf("unexpected wait response = %+v", message)
		}
	}
}

type dialogueCIProject struct{ orbit.ProjectService }

func (dialogueCIProject) LoadForUser(_ context.Context, project, _ string) (model.Project, error) {
	return model.Project{Id: project}, nil
}

type dialogueCIEnvironment struct{ orbit.EnvironmentService }

func (dialogueCIEnvironment) EnvironmentForUser(_ context.Context, _, project string) (environmentdto.View, error) {
	return environmentdto.View{Id: "env", ProjectId: project}, nil
}

type dialogueCIRuns struct {
	orbit.PipelineRunService
	triggers, retries int
}

func (*dialogueCIRuns) PipelineRunForUser(_ context.Context, _, _, run string) (pipelinerundto.PipelineRunDetail, error) {
	return pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: run, PipelineId: "pipeline-b", Status: status.WorkStatusFaulted}}, nil
}

func (runs *dialogueCIRuns) TriggerPipeline(_ context.Context, _, _, pipeline, _ string) (pipelinerundto.PipelineRunDetail, error) {
	runs.triggers++
	return pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: "built-a", PipelineId: pipeline, Status: status.WorkStatusWaitingToRun}}, nil
}

func (runs *dialogueCIRuns) RetryPipelineRun(_ context.Context, _, _, source string) (pipelinerundto.PipelineRunDetail, error) {
	runs.retries++
	return pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: "retried-b", PipelineId: "pipeline-b", RetryOf: &source, Status: status.WorkStatusWaitingToRun}}, nil
}

func (*dialogueCIRuns) WaitPipelineRun(_ context.Context, _, _, run string, _ *time.Duration) (pipelinerundto.PipelineRunWaitResult, error) {
	state := status.WorkStatusRanToCompletion
	if run == "retried-b" {
		state = status.WorkStatusRunning
	}
	return pipelinerundto.PipelineRunWaitResult{Run: pipelinerundto.PipelineRunDetail{Run: model.PipelineRun{Id: run, Status: state}}, TimedOut: state == status.WorkStatusRunning}, nil
}
