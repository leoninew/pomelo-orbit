package orbit

import (
	"context"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type copyRecorder struct {
	portCall
	input servicedto.ServiceCopyInput
}

func (rec *copyRecorder) Copy(ctx context.Context, actor, projectId, serviceId string, input servicedto.ServiceCopyInput) (model.Service, error) {
	rec.record(ctx, actor, projectId, serviceId)
	rec.input = input
	return model.Service{Id: "copy", ProjectId: input.TargetProjectId, ApplicationId: "copied-app"}, nil
}

func TestCopyServiceSeparatesSourceScopeFromDestination(t *testing.T) {
	recorder := &copyRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Environment: missingEnvironmentService{}, ServiceCopy: recorder, TransactionRunner: markedTransaction{}}))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_copy_service", Arguments: map[string]any{
		"service_id": "source", "target_project_id": "other", "copy_all_versions": true, "deployment_directory": "/app/copy", "environment_target_revision": 9,
	}})
	if err != nil || result.IsError {
		t.Fatalf("copy = %+v, %v", result, err)
	}
	want := servicedto.ServiceCopyInput{TargetProjectId: "other", CopyAllVersions: true, DeploymentDirectory: "/app/copy", EnvironmentTargetRevision: 9}
	recorder.check(t, true, "source")
	if recorder.input != want {
		t.Fatalf("copy call = %+v", recorder)
	}
	output := structuredOutput(t, result)
	ids := output["resource_ids"].(map[string]any)
	if output["operation"] != "copy_service" || ids["service_id"] != "copy" || ids["project_id"] != "other" || len(output) != 3 {
		t.Fatalf("copy result = %#v", output)
	}
}

func TestCopyServiceRejectedWhenScopeFixed(t *testing.T) {
	recorder := &copyRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{
		ScopeFixed:        true,
		Environment:       missingEnvironmentService{},
		ServiceCopy:       recorder,
		TransactionRunner: markedTransaction{},
	}))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_copy_service", Arguments: map[string]any{
		"service_id": "source", "target_project_id": "other", "copy_all_versions": false, "deployment_directory": "/app/copy", "environment_target_revision": 1,
	}})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError || len(result.Content) == 0 || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, codeProjectScopeFixed) {
		t.Fatalf("expected project_scope_fixed error, got %#v", result)
	}
	if recorder.arguments != nil {
		t.Fatalf("ServiceCopy.Copy must not be called when ScopeFixed=true: %v", recorder.arguments)
	}
}

type statusCheckRecorder struct{ portCall }

func (rec *statusCheckRecorder) PreviewServiceStatusCheck(ctx context.Context, actor, project string) (deploymentdto.ServiceStatusCheckPreview, error) {
	rec.record(ctx, actor, project)
	return deploymentdto.ServiceStatusCheckPreview{Token: "reviewed", Items: []deploymentdto.ServiceStatusCheckItem{{ServiceId: "svc", ServiceCode: "api", RecordedStatus: "stopped", ObservedStatus: "running"}}}, nil
}

func (rec *statusCheckRecorder) ConfirmServiceStatusCheck(ctx context.Context, actor, project, token, service string) (string, error) {
	rec.record(ctx, actor, project, token, service)
	return "running", nil
}

func TestServiceStatusObservationAndConfirmation(t *testing.T) {
	recorder := &statusCheckRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Gateway: missingGatewayService{}, ServiceStatusCheck: recorder, TransactionRunner: markedTransaction{}}))
	preview := callToolOutput(t, session, "orbit_preview_service_status_check", nil)
	recorder.check(t, false)
	items := preview["items"].([]any)
	if preview["token"] != "reviewed" || len(items) != 1 {
		t.Fatalf("preview = %v", preview)
	}
	item := items[0].(map[string]any)
	if item["service_code"] != "api" || item["recorded_status"] != "stopped" || item["observed_status"] != "running" {
		t.Fatalf("observation = %v", item)
	}
	confirmed := callToolOutput(t, session, "orbit_confirm_service_status_check", map[string]any{"token": preview["token"], "service_id": item["service_id"]})
	recorder.check(t, true, "reviewed", "svc")
	checkWriteOutput(t, confirmed, "confirm_service_status_check", map[string]any{"service_id": "svc"})
	if confirmed["status"] != "running" {
		t.Fatalf("confirmation = %v", confirmed)
	}
}
