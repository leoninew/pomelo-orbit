package orbit

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type markedTransaction struct{}

func (markedTransaction) RunInTransaction(ctx context.Context, run func(context.Context) error) error {
	return run(context.WithValue(ctx, markedTransaction{}, true))
}

type portCall struct {
	inTransaction bool
	arguments     []string
}

func (call *portCall) record(ctx context.Context, arguments ...string) {
	call.arguments = arguments
	call.inTransaction = ctx.Value(markedTransaction{}) == true
}

func (call portCall) check(t *testing.T, wantTransaction bool, arguments ...string) {
	t.Helper()
	want := append([]string{"actor", "project-1"}, arguments...)
	if call.inTransaction != wantTransaction || !slices.Equal(call.arguments, want) {
		t.Fatalf("port call = %v (transaction %t), want %v (transaction %t)", call.arguments, call.inTransaction, want, wantTransaction)
	}
}

func callToolOutput(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("%s: %+v, %v", name, result, err)
	}
	return structuredOutput(t, result)
}

func checkWriteOutput(t *testing.T, out map[string]any, operation string, ids map[string]any) {
	t.Helper()
	resourceIds, ok := out["resource_ids"].(map[string]any)
	if !ok || out["operation"] != operation || !maps.Equal(resourceIds, ids) {
		t.Fatalf("%s: unexpected write result: %#v", operation, out)
	}
}

type applicationWriteRecorder struct {
	ApplicationService
	portCall
	update applicationdto.ApplicationUpdateInput
}

func (rec *applicationWriteRecorder) UpdateApplication(ctx context.Context, actor, project, app string, update applicationdto.ApplicationUpdateInput) (model.Application, error) {
	rec.record(ctx, actor, project, app)
	rec.update = update
	return model.Application{Id: app}, nil
}

func (rec *applicationWriteRecorder) ForkVersion(ctx context.Context, actor, project, source, label string) (applicationdto.VersionView, error) {
	rec.record(ctx, actor, project, source, label)
	return applicationdto.VersionView{Version: model.Version{Id: "draft", CreatedFromVersionId: &source}}, nil
}

func (rec *applicationWriteRecorder) UnpublishVersion(ctx context.Context, actor, project, version string) (applicationdto.VersionView, error) {
	rec.record(ctx, actor, project, version)
	return applicationdto.VersionView{Version: model.Version{Id: version, Status: "unpublished"}}, nil
}

func (rec *applicationWriteRecorder) DeleteVersionComponent(ctx context.Context, actor, project, version, component string) error {
	rec.record(ctx, actor, project, version, component)
	return nil
}

func (rec *applicationWriteRecorder) ListApplications(ctx context.Context, actor, project string, page, perPage int, search, kind string) (repository.Page[model.Application], error) {
	rec.record(ctx, actor, project, search, kind)
	return repository.Page[model.Application]{
		Items:   []model.Application{{Id: "app-1", ProjectId: &project, Name: "Web", Code: "web", Kind: kind}},
		Total:   25,
		Page:    page,
		PerPage: perPage,
	}, nil
}

func (rec *applicationWriteRecorder) CreateApplication(ctx context.Context, actor string, input applicationdto.ApplicationCreateInput) (model.Application, error) {
	rec.record(ctx, actor, input.ProjectId, input.Code)
	return model.Application{Id: "app-created", ProjectId: &input.ProjectId, Name: input.Name, Code: input.Code, Kind: input.Kind}, nil
}

func (rec *applicationWriteRecorder) ListVersions(_ context.Context, _, _, _ string) ([]applicationdto.VersionView, error) {
	return []applicationdto.VersionView{{Version: model.Version{Id: "ver-init", ApplicationId: "app-created", Status: "unpublished"}}}, nil
}

func TestListApplicationsSupportsPaginationAndCreateReturnsInitialVersionId(t *testing.T) {
	app := &applicationWriteRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{
		Application:       app,
		Environment:       missingEnvironmentService{},
		TransactionRunner: markedTransaction{},
	}))

	defaultPage := callToolOutput(t, session, "orbit_list_applications", nil)
	app.check(t, false, "", "standard")
	if defaultPage["page"] != float64(1) || defaultPage["per_page"] != float64(100) || defaultPage["total"] != float64(25) || defaultPage["kind"] != "standard" {
		t.Fatalf("default list applications = %#v", defaultPage)
	}

	paged := callToolOutput(t, session, "orbit_list_applications", map[string]any{"page": 2, "per_page": 20, "search": "web", "kind": "standard"})
	app.check(t, false, "web", "standard")
	if paged["page"] != float64(2) || paged["per_page"] != float64(20) || paged["total"] != float64(25) || len(paged["applications"].([]any)) != 1 {
		t.Fatalf("paged list applications = %#v", paged)
	}

	created := callToolOutput(t, session, "orbit_create_application", map[string]any{"name": "Web", "code": "web"})
	checkWriteOutput(t, created, "create_application", map[string]any{"application_id": "app-created", "initial_version_id": "ver-init"})
}

func TestApplicationAndVersionToolsInMemberScope(t *testing.T) {
	app := &applicationWriteRecorder{}
	deployment := &deploymentListRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{
		Application: app, Deployment: deployment, Environment: missingEnvironmentService{}, TransactionRunner: markedTransaction{},
	}))
	empty, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_update_application", Arguments: map[string]any{"application_id": "app"}})
	if err != nil || !empty.IsError || !strings.HasPrefix(empty.Content[0].(*mcp.TextContent).Text, "validation_failed:") || app.arguments != nil {
		t.Fatalf("empty update: result=%+v, err=%v, calls=%v", empty, err, app.arguments)
	}
	updated := callToolOutput(t, session, "orbit_update_application", map[string]any{"application_id": "app", "name": "New name"})
	app.check(t, true, "app")
	if app.update.Name == nil || *app.update.Name != "New name" || app.update.Code != nil {
		t.Fatalf("partial update = %+v", app.update)
	}
	checkWriteOutput(t, updated, "update_application", map[string]any{"application_id": "app"})
	preview := callToolOutput(t, session, "orbit_preview_version", map[string]any{"version_id": "source", "join_traefik_network": false})
	deployment.check(t, false, "source")
	if deployment.preview.JoinTraefikNetwork == nil || *deployment.preview.JoinTraefikNetwork || preview["preview"] != "compose" || preview["version_id"] != "source" {
		t.Fatalf("version preview input=%+v output=%v", deployment.preview, preview)
	}
	forked := callToolOutput(t, session, "orbit_fork_version", map[string]any{"version_id": "source", "label": "next"})
	app.check(t, true, "source", "next")
	checkWriteOutput(t, forked, "fork_version", map[string]any{"source_version_id": "source", "version_id": "draft"})
	unpublished := callToolOutput(t, session, "orbit_unpublish_version", map[string]any{"version_id": "published"})
	app.check(t, true, "published")
	checkWriteOutput(t, unpublished, "unpublish_version", map[string]any{"version_id": "published"})
	if unpublished["version"].(map[string]any)["status"] != "unpublished" {
		t.Fatalf("unpublish = %v", unpublished)
	}
	ids := map[string]any{"version_id": "draft", "component_id": "api"}
	deleted := callToolOutput(t, session, "orbit_delete_version_component", ids)
	app.check(t, true, "draft", "api")
	checkWriteOutput(t, deleted, "delete_version_component", ids)
}

type deploymentListRecorder struct {
	DeploymentService
	portCall
	list    deploymentdto.DeploymentListInput
	preview deploymentdto.PreviewComposeInput
}

func (rec *deploymentListRecorder) PreviewVersion(ctx context.Context, actor, project, version string, input deploymentdto.PreviewComposeInput) (string, error) {
	rec.record(ctx, actor, project, version)
	rec.preview = input
	return "compose", nil
}

func (rec *deploymentListRecorder) ListDeployments(ctx context.Context, actor string, input deploymentdto.DeploymentListInput) (repository.Page[model.Deployment], error) {
	rec.record(ctx, actor, input.ProjectId)
	rec.list = input
	return repository.Page[model.Deployment]{Items: []model.Deployment{{Id: "deployment"}}, Total: 16, Page: 2, PerPage: 10}, nil
}

func (rec *deploymentListRecorder) CancelDeployment(ctx context.Context, actor, project, deployment string) (model.Deployment, error) {
	rec.record(ctx, actor, project, deployment)
	return model.Deployment{Id: deployment, Status: "canceled"}, nil
}

type serviceListRecorder struct {
	ServiceService
	portCall
	list servicedto.ServiceListInput
}

type deployCommandRecorder struct {
	DeploymentService
	portCall
	input   deploymentdto.DeployServiceInput
	preview deploymentdto.PreviewComposeInput
}

func (rec *deployCommandRecorder) PreviewService(ctx context.Context, actor, project, service string, input deploymentdto.PreviewComposeInput) (string, error) {
	rec.record(ctx, actor, project, service)
	rec.preview = input
	return "service-compose", nil
}

func (rec *deployCommandRecorder) DeployService(ctx context.Context, actor, project, service string, input deploymentdto.DeployServiceInput) (deploymentdto.DeployServiceResult, error) {
	rec.record(ctx, actor, project, service)
	rec.input = input
	return deploymentdto.DeployServiceResult{}, apperror.New(apperror.KindConflict, "Environment changed")
}

func TestDeployDispatchLeavesTransactionToApplication(t *testing.T) {
	recorder := &deployCommandRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Gateway: missingGatewayService{}, Deployment: recorder, TransactionRunner: markedTransaction{}}))
	preview := callToolOutput(t, session, "orbit_preview_service", map[string]any{"service_id": "service", "join_traefik_network": false})
	recorder.check(t, false, "service")
	if recorder.preview.JoinTraefikNetwork == nil || *recorder.preview.JoinTraefikNetwork || preview["preview"] != "service-compose" {
		t.Fatalf("service preview input=%+v output=%v", recorder.preview, preview)
	}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_deploy", Arguments: map[string]any{
		"service_id": "service", "deployment_directory": "/srv/app", "environment_target_revision": 5, "join_traefik_network": false,
	}})
	if err != nil || !result.IsError || result.Content[0].(*mcp.TextContent).Text != "conflict: Environment changed" || result.StructuredContent != nil {
		t.Fatalf("rejected deployment = %+v, %v", result, err)
	}
	recorder.check(t, false, "service")
	if recorder.input.DeploymentDirectory != "/srv/app" || recorder.input.EnvironmentTargetRevision != 5 || recorder.input.JoinTraefikNetwork == nil || *recorder.input.JoinTraefikNetwork {
		t.Fatalf("deployment input = %+v", recorder.input)
	}
}

func (rec *serviceListRecorder) ListServices(ctx context.Context, actor string, input servicedto.ServiceListInput) (repository.Page[servicedto.ServiceView], error) {
	rec.record(ctx, actor, input.ProjectId)
	rec.list = input
	return repository.Page[servicedto.ServiceView]{Items: []servicedto.ServiceView{{Service: model.Service{Id: "service"}}}, Total: 16, Page: 2, PerPage: 10}, nil
}

func (rec *serviceListRecorder) DeleteService(ctx context.Context, actor, project, service string) error {
	rec.record(ctx, actor, project, service)
	return nil
}

func TestServiceAndDeploymentToolsWithoutGateway(t *testing.T) {
	service := &serviceListRecorder{}
	deployment := &deploymentListRecorder{}
	session := connectInMemory(t, newScopedServer(t, Dependencies{
		Gateway: missingGatewayService{}, Service: service, Deployment: deployment, TransactionRunner: markedTransaction{},
	}))
	args := map[string]any{"application_id": "app", "status": "running", "search": "api", "page": 2, "per_page": 10}
	services := callToolOutput(t, session, "orbit_list_services", args)
	service.check(t, false)
	if service.list != (servicedto.ServiceListInput{ProjectId: "project-1", ApplicationId: "app", Status: "running", Search: "api", Page: 2, PerPage: 10}) {
		t.Fatalf("service filters = %+v", service.list)
	}
	args["date_from"], args["date_to"] = "2026-12-01", "2026-12-07"
	deployments := callToolOutput(t, session, "orbit_list_deployments", args)
	deployment.check(t, false)
	if deployment.list != (deploymentdto.DeploymentListInput{ProjectId: "project-1", ApplicationId: "app", Status: "running", Search: "api", DateFrom: "2026-12-01", DateTo: "2026-12-07", Page: 2, PerPage: 10}) {
		t.Fatalf("deployment filters = %+v", deployment.list)
	}
	for _, page := range []struct {
		out map[string]any
		key string
		id  string
	}{{services, "services", "service"}, {deployments, "deployments", "deployment"}} {
		items := page.out[page.key].([]any)
		if page.out["page"] != float64(2) || page.out["per_page"] != float64(10) || page.out["total"] != float64(16) || len(items) != 1 || items[0].(map[string]any)["id"] != page.id {
			t.Fatalf("%s page = %v", page.key, page.out)
		}
	}
	ids := map[string]any{"deployment_id": "deployment"}
	canceled := callToolOutput(t, session, "orbit_cancel_deployment", ids)
	deployment.check(t, true, "deployment")
	checkWriteOutput(t, canceled, "cancel_deployment", ids)
	if canceled["deployment"].(map[string]any)["status"] != "canceled" {
		t.Fatalf("cancel = %v", canceled)
	}
	ids = map[string]any{"service_id": "service"}
	deleted := callToolOutput(t, session, "orbit_delete_service", ids)
	service.check(t, true, "service")
	checkWriteOutput(t, deleted, "delete_service", ids)
}
