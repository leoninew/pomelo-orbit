package dialogueusecase

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTurnExecutionRejectsSecondTriggerForPipeline(t *testing.T) {
	execution := newTurnExecution()
	arguments := json.RawMessage(`{"pipeline_id":"pipeline-1","repository_ref":"main"}`)
	if err := execution.before("orbit_trigger_pipeline", arguments); err != nil {
		t.Fatal(err)
	}
	execution.record("orbit_trigger_pipeline", arguments, nil, true)
	if err := execution.before("orbit_trigger_pipeline", json.RawMessage(`{"pipeline_id":"pipeline-1","repository_ref":"release"}`)); err == nil {
		t.Fatal("second trigger of pipeline-1 passed after a failed tool call")
	}
	if err := execution.before("orbit_trigger_pipeline", json.RawMessage(`{"pipeline_id":"pipeline-2"}`)); err != nil {
		t.Fatalf("trigger of a different Pipeline failed: %v", err)
	}
}

func TestTurnExecutionRejectsRepeatDispatchAfterRetry(t *testing.T) {
	execution := newTurnExecution()
	retryArgs := json.RawMessage(`{"run_id":"source-1"}`)
	if err := execution.before("orbit_retry_pipeline_run", retryArgs); err != nil {
		t.Fatal(err)
	}
	execution.record("orbit_retry_pipeline_run", retryArgs, json.RawMessage(`{"resource_ids":{"source_run_id":"source-1","run_id":"new-run","pipeline_id":"pipeline-1"}}`), false)

	if err := execution.before("orbit_retry_pipeline_run", retryArgs); err == nil || !strings.Contains(err.Error(), "one call per source run") {
		t.Fatalf("retry of the same source returned %v", err)
	}
	if err := execution.before("orbit_trigger_pipeline", json.RawMessage(`{"pipeline_id":"pipeline-1"}`)); err == nil {
		t.Fatal("trigger of the Pipeline that was already retried passed")
	}
	if err := execution.before("orbit_retry_pipeline_run", json.RawMessage(`{"run_id":"new-run"}`)); err == nil || !strings.Contains(err.Error(), "one call per Pipeline") {
		t.Fatalf("retry of the newly created run returned %v", err)
	}

	otherRunArgs := json.RawMessage(`{"run_id":"source-2"}`)
	if err := execution.before("orbit_retry_pipeline_run", otherRunArgs); err == nil || !strings.Contains(err.Error(), "orbit_get_pipeline_run") {
		t.Fatalf("retry without the source Pipeline returned %v", err)
	}
	execution.record("orbit_get_pipeline_run", otherRunArgs, json.RawMessage(`{"run":{"pipeline_id":"pipeline-2"}}`), false)
	if err := execution.before("orbit_retry_pipeline_run", otherRunArgs); err != nil {
		t.Fatalf("retry of a different Pipeline failed: %v", err)
	}
}

func TestTurnExecutionChecksSourcePipelineBeforeRetryAfterTrigger(t *testing.T) {
	execution := newTurnExecution()
	triggerArgs := json.RawMessage(`{"pipeline_id":"pipeline-1"}`)
	if err := execution.before("orbit_trigger_pipeline", triggerArgs); err != nil {
		t.Fatal(err)
	}
	execution.record("orbit_trigger_pipeline", triggerArgs, json.RawMessage(`{"resource_ids":{"run_id":"new-run","pipeline_id":"pipeline-1"}}`), false)
	retryArgs := json.RawMessage(`{"run_id":"previous-run"}`)
	execution.record("orbit_get_pipeline_run", retryArgs, json.RawMessage(`{"run":{"pipeline_id":"pipeline-1"}}`), false)
	if err := execution.before("orbit_retry_pipeline_run", retryArgs); err == nil || !strings.Contains(err.Error(), "one call per Pipeline") {
		t.Fatalf("retry after triggering the same Pipeline returned %v", err)
	}

	waitArgs := json.RawMessage(`{"run_id":"new-run"}`)
	execution.record("orbit_wait_pipeline_run", waitArgs, nil, true)
	if reminder := execution.waitReminder(); !strings.Contains(reminder, "new-run") {
		t.Fatalf("wait error discarded the pending run: %q", reminder)
	}
}
