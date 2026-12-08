package dialogueusecase

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// turnExecution enforces the minimum safe order for a single user turn. It
// does not infer a desired configuration from prose; it only prevents known
// unsafe transitions after the model has selected a concrete MCP write.
type turnExecution struct {
	versionsNeedingRead  map[string]struct{}
	servicesNeedingCheck map[string]struct{}
	deployedServices     map[string]struct{}
	unwaitedDeployments  map[string]struct{}
	startedPipelines     map[string]struct{}
	retriedRuns          map[string]struct{}
	pipelineIdsByRun     map[string]string
	unwaitedPipelineRuns map[string]struct{}
}

func newTurnExecution() *turnExecution {
	return &turnExecution{
		versionsNeedingRead:  make(map[string]struct{}),
		servicesNeedingCheck: make(map[string]struct{}),
		deployedServices:     make(map[string]struct{}),
		unwaitedDeployments:  make(map[string]struct{}),
		startedPipelines:     make(map[string]struct{}),
		retriedRuns:          make(map[string]struct{}),
		pipelineIdsByRun:     make(map[string]string),
		unwaitedPipelineRuns: make(map[string]struct{}),
	}
}

func (e *turnExecution) before(name string, arguments json.RawMessage) error {
	values := toolArguments(arguments)
	switch name {
	case "orbit_deploy":
		serviceId := stringArgument(values, "service_id")
		if serviceId == "" {
			return fmt.Errorf("orbit_deploy requires service_id")
		}
		if _, exists := e.deployedServices[serviceId]; exists {
			return fmt.Errorf("orbit_deploy is limited to one call per service in a dialogue turn; reuse the existing deployment result")
		}
		if versions := slices.Sorted(maps.Keys(e.versionsNeedingRead)); len(versions) > 0 {
			return fmt.Errorf("read updated Version state with orbit_get_version before deployment: %s", strings.Join(versions, ", "))
		}
		if _, exists := e.servicesNeedingCheck[serviceId]; exists {
			return fmt.Errorf("preview the updated Service with orbit_preview_service before deployment: %s", serviceId)
		}
	case "orbit_trigger_pipeline":
		pipelineId := stringArgument(values, "pipeline_id")
		if pipelineId == "" {
			return fmt.Errorf("orbit_trigger_pipeline requires pipeline_id")
		}
		return e.reservePipelineStart(pipelineId)
	case "orbit_retry_pipeline_run":
		runId := stringArgument(values, "run_id")
		if runId == "" {
			return fmt.Errorf("orbit_retry_pipeline_run requires run_id")
		}
		if _, exists := e.retriedRuns[runId]; exists {
			return fmt.Errorf("orbit_retry_pipeline_run is limited to one call per source run in a dialogue turn: %s", runId)
		}
		pipelineId := e.pipelineIdsByRun[runId]
		if pipelineId == "" && len(e.startedPipelines) > 0 {
			return fmt.Errorf("read the source run with orbit_get_pipeline_run before retrying to check its Pipeline: %s", runId)
		}
		if pipelineId != "" {
			if err := e.reservePipelineStart(pipelineId); err != nil {
				return err
			}
		}
		e.retriedRuns[runId] = struct{}{}
	}
	return nil
}

func (e *turnExecution) reservePipelineStart(pipelineId string) error {
	if _, exists := e.startedPipelines[pipelineId]; exists {
		return fmt.Errorf("triggering or retrying is limited to one call per Pipeline in a dialogue turn: %s", pipelineId)
	}
	e.startedPipelines[pipelineId] = struct{}{}
	return nil
}

func (e *turnExecution) record(name string, arguments, result json.RawMessage, isError bool) {
	if isError {
		return
	}
	values := toolArguments(arguments)
	switch {
	case name == "orbit_get_version":
		delete(e.versionsNeedingRead, stringArgument(values, "version_id"))
	case isVersionComponentWrite(name):
		if versionId := stringArgument(values, "version_id"); versionId != "" {
			e.versionsNeedingRead[versionId] = struct{}{}
		}
	case isServiceWrite(name):
		if serviceId := stringArgument(values, "service_id"); serviceId != "" {
			e.servicesNeedingCheck[serviceId] = struct{}{}
		}
	case name == "orbit_create_service" || name == "orbit_copy_service":
		if serviceId := resultResourceId(result, "service_id"); serviceId != "" {
			e.servicesNeedingCheck[serviceId] = struct{}{}
		}
	case name == "orbit_preview_service":
		delete(e.servicesNeedingCheck, stringArgument(values, "service_id"))
	case name == "orbit_deploy":
		serviceId := stringArgument(values, "service_id")
		if serviceId != "" {
			e.deployedServices[serviceId] = struct{}{}
		}
		if deploymentId := resultResourceId(result, "deployment_id"); deploymentId != "" {
			e.unwaitedDeployments[deploymentId] = struct{}{}
		}
	case name == "orbit_wait_deployment":
		delete(e.unwaitedDeployments, stringArgument(values, "deployment_id"))
	case name == "orbit_get_pipeline_run":
		var payload struct {
			Run struct {
				PipelineId string `json:"pipeline_id"`
			} `json:"run"`
		}
		if json.Unmarshal(result, &payload) == nil && payload.Run.PipelineId != "" {
			e.pipelineIdsByRun[stringArgument(values, "run_id")] = payload.Run.PipelineId
		}
	case name == "orbit_trigger_pipeline" || name == "orbit_retry_pipeline_run":
		pipelineId := resultResourceId(result, "pipeline_id")
		if pipelineId != "" {
			e.startedPipelines[pipelineId] = struct{}{}
			if name == "orbit_retry_pipeline_run" {
				e.pipelineIdsByRun[stringArgument(values, "run_id")] = pipelineId
			}
		}
		if runId := resultResourceId(result, "run_id"); runId != "" {
			e.pipelineIdsByRun[runId] = pipelineId
			e.unwaitedPipelineRuns[runId] = struct{}{}
		}
	case name == "orbit_wait_pipeline_run":
		delete(e.unwaitedPipelineRuns, stringArgument(values, "run_id"))
	}
}

func isVersionComponentWrite(name string) bool {
	return name == "orbit_create_version_component" || name == "orbit_delete_version_component" || strings.HasPrefix(name, "orbit_update_version_component_")
}

func isServiceWrite(name string) bool {
	return name == "orbit_update_service_component_overlay" || name == "orbit_update_service_env" || name == "orbit_update_service_basic"
}

func (e *turnExecution) waitReminder() string {
	var reminders []string
	if runIds := slices.Sorted(maps.Keys(e.unwaitedPipelineRuns)); len(runIds) > 0 {
		reminders = append(reminders, "Call orbit_wait_pipeline_run for each Pipeline Run you started before giving the final answer: "+strings.Join(runIds, ", ")+". Report each run_id and its observed status. If the wait times out, report the current status and the timeout.")
	}
	if deploymentIds := slices.Sorted(maps.Keys(e.unwaitedDeployments)); len(deploymentIds) > 0 {
		reminders = append(reminders, "You started Deployment "+strings.Join(deploymentIds, ", ")+". Call orbit_wait_deployment for each before giving the final answer, then report each terminal status.")
	}
	return strings.Join(reminders, "\n")
}

func toolArguments(arguments json.RawMessage) map[string]any {
	values := map[string]any{}
	_ = json.Unmarshal(arguments, &values)
	return values
}

func stringArgument(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return strings.TrimSpace(value)
}

func resultResourceId(result json.RawMessage, key string) string {
	var payload struct {
		ResourceIds map[string]string `json:"resource_ids"`
	}
	if json.Unmarshal(result, &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.ResourceIds[key])
}
