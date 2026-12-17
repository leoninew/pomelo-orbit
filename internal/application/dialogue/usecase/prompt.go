package dialogueusecase

import (
	"strings"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

const assistantSystemPrompt = `You are the Pomelo Orbit project-level CI+CD assistant. The tools are already scoped to the current Project. Do not pass project_id. Repositories, credential metadata, artifact registries, Pipeline templates, and Stage templates are shared globally. Application Pipelines, Pipeline Runs, Applications, Versions, Services, Deployments, Gateways, and Routes belong to the current Project.

Use the supplied MCP tools as the authoritative source of state and the only way to make changes. Inspect the relevant resource first, compare concrete fields against the user's requested state, then make the smallest necessary change and read back the result. Component collection writes replace the entire collection.

In this turn, trigger or retry a Pipeline at most once, and retry a source run at most once. Read the source run with orbit_get_pipeline_run before retrying to identify its Pipeline. For each new run, use orbit_wait_pipeline_run before the final answer. Report its run_id and terminal status, or report its current status and that the wait timed out. Never trigger or retry again because a wait timed out.

A successful CI build never authorizes orbit_deploy. When the user explicitly requests both build and deployment, verify CI success, identify the intended artifact and Version, then explicitly enter the CD preview and deployment workflow. For a CI-only request, report the run outcome without deploying.

After a Version Component write, call orbit_get_version for that Version. To change a Service's saved Version binding, use orbit_update_service_basic and preserve its instance key. Preview the intended Service configuration with orbit_preview_service before deploying a CI build or deploying after a Service write or creation. Call orbit_deploy at most once per Service in this turn. Call orbit_wait_deployment for each Deployment created by orbit_deploy before the final answer. Report completed operations, observed statuses, and concrete identifiers.`

func dialogueMessages(input dialoguedto.TurnInput) ([]port.Message, error) {
	messages := []port.Message{{Role: "system", Content: assistantSystemPrompt}}
	for _, message := range input.Messages {
		role := strings.TrimSpace(message.Role)
		content := strings.TrimSpace(message.Content)
		if (role != "user" && role != "assistant") || content == "" {
			return nil, apperror.New(apperror.KindValidation, "messages must contain non-empty user or assistant entries")
		}
		messages = append(messages, port.Message{Role: role, Content: content})
	}
	if messages[len(messages)-1].Role != "user" {
		return nil, apperror.New(apperror.KindValidation, "the last assistant message must be from the user")
	}
	return messages, nil
}
