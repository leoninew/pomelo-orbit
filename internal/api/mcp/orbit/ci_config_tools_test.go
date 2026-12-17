package orbit

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	pipelinedto "github.com/leoninew/pomelo-orbit/internal/application/pipeline/dto"
	repositorydto "github.com/leoninew/pomelo-orbit/internal/application/repository/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func ciConfigSession(t *testing.T, deps Dependencies, readOnly bool) *mcp.ClientSession {
	t.Helper()
	deps.ActorUserId = "actor"
	deps.Project = &readyProjectService{}
	server, err := NewServer(deps, SessionOptions{Toolsets: []Toolset{ToolsetCIConfig}, ReadOnly: readOnly})
	if err != nil {
		t.Fatal(err)
	}
	return connectInMemory(t, server)
}

type ciCredentialRecorder struct {
	portCall
	credential model.Credential
}

func (rec *ciCredentialRecorder) ListCredentials(ctx context.Context, actor, project string, page, perPage int, search, credentialType string) (repository.Page[model.Credential], error) {
	rec.record(ctx, actor, project, fmt.Sprint(page), fmt.Sprint(perPage), search, credentialType)
	return repository.Page[model.Credential]{Items: []model.Credential{rec.credential}, Total: 22, Page: page, PerPage: perPage}, nil
}

func (rec *ciCredentialRecorder) CredentialForUser(ctx context.Context, actor, project, id string) (model.Credential, error) {
	rec.record(ctx, actor, project, id)
	return rec.credential, nil
}

func TestCIConfigReadOnlyCredentialMetadataWithoutEnvironment(t *testing.T) {
	rec := &ciCredentialRecorder{credential: model.Credential{Id: "cred", Name: "build", Type: "git", Subtype: "ssh", EncryptedData: "private-body", Revision: 7}}
	session := ciConfigSession(t, Dependencies{SelectedProjectId: "project-1", Credential: rec}, true)
	want := map[string]any{"id": "cred", "name": "build", "type": "git", "subtype": "ssh", "revision": float64(7), "created_at": "", "updated_at": ""}
	callMetadata := func(name string, args map[string]any) map[string]any {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError || len(result.Content) != 1 {
			t.Fatalf("%s: expected one metadata result, err = %v", name, err)
		}
		structured := structuredOutput(t, result)
		text, ok := result.Content[0].(*mcp.TextContent)
		var textOutput map[string]any
		if !ok || json.Unmarshal([]byte(text.Text), &textOutput) != nil || !reflect.DeepEqual(textOutput, structured) {
			t.Fatalf("%s text response differs from its metadata envelope", name)
		}
		return structured
	}
	out := callMetadata("orbit_list_credentials", map[string]any{"page": 2, "per_page": 10, "search": "build", "type": "git"})
	rec.check(t, false, "2", "10", "build", "git")
	items := out["credentials"].([]any)
	if len(out) != 4 || out["total"] != float64(22) || out["page"] != float64(2) || out["per_page"] != float64(10) || len(items) != 1 || !maps.Equal(items[0].(map[string]any), want) {
		t.Fatal("list response does not match the paginated credential metadata contract")
	}
	out = callMetadata("orbit_get_credential", map[string]any{"credential_id": "cred"})
	rec.check(t, false, "cred")
	if len(out) != 1 || !maps.Equal(out["credential"].(map[string]any), want) {
		t.Fatal("get response does not match the credential metadata contract")
	}
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_create_repository"}); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("read-only write: %v", err)
	}
}

func TestCIConfigRequiresSelectedProjectMembership(t *testing.T) {
	for _, tc := range []struct{ project, message string }{{"", codeProjectNotSelected}, {"other-project", "not a member"}} {
		session := ciConfigSession(t, Dependencies{SelectedProjectId: tc.project}, false)
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "orbit_get_credential", Arguments: map[string]any{"credential_id": "cred"}})
		if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, tc.message) {
			t.Fatalf("project %q: %+v, %v", tc.project, result, err)
		}
	}
}

type ciPipelineRecorder struct {
	PipelineService
	portCall
	update pipelinedto.PipelineStageNodeUpdateInput
	apply  pipelinedto.PipelineStageTemplateApplyUpdateInput
}

func (rec *ciPipelineRecorder) UpdatePipelineStageNode(ctx context.Context, actor, project, pipeline, stage string, update pipelinedto.PipelineStageNodeUpdateInput) (pipelinedto.PipelineDetail, error) {
	rec.record(ctx, actor, project, pipeline, stage)
	rec.update = update
	return pipelinedto.PipelineDetail{Pipeline: model.Pipeline{Id: pipeline}}, nil
}

func (rec *ciPipelineRecorder) PipelineStageTemplateUpdatePreview(ctx context.Context, actor, project, pipeline, stage string) (pipelinedto.PipelineStageTemplateUpdatePreview, error) {
	rec.record(ctx, actor, project, pipeline, stage)
	return pipelinedto.PipelineStageTemplateUpdatePreview{Available: true, ExpectedSourceTemplateVersion: 3, TargetTemplateVersion: 5}, nil
}

func (rec *ciPipelineRecorder) ApplyPipelineStageTemplateUpdate(ctx context.Context, actor, project, pipeline, stage string, input pipelinedto.PipelineStageTemplateApplyUpdateInput) (pipelinedto.PipelineDetail, error) {
	rec.record(ctx, actor, project, pipeline, stage)
	rec.apply = input
	return pipelinedto.PipelineDetail{Pipeline: model.Pipeline{Id: pipeline}}, nil
}

func TestCIConfigStagePreviewAndTransactionalUpdates(t *testing.T) {
	rec := &ciPipelineRecorder{}
	session := ciConfigSession(t, Dependencies{SelectedProjectId: "project-1", TransactionRunner: markedTransaction{}, Pipeline: rec}, false)
	ids := map[string]any{"pipeline_id": "pipeline", "stage_id": "stage"}
	preview := callToolOutput(t, session, "orbit_preview_pipeline_stage_template_update", ids)["preview"].(map[string]any)
	rec.check(t, false, "pipeline", "stage")
	args := maps.Clone(ids)
	args["expected_source_template_stage_version"] = preview["expected_source_template_stage_version"]
	args["target_template_stage_version"] = preview["target_template_stage_version"]
	out := callToolOutput(t, session, "orbit_apply_pipeline_stage_template_update", args)
	rec.check(t, true, "pipeline", "stage")
	checkWriteOutput(t, out, "apply_pipeline_stage_template_update", ids)
	if rec.apply.ExpectedSourceTemplateStageVersion != 3 || rec.apply.TargetTemplateStageVersion != 5 {
		t.Fatalf("apply from preview: %+v", rec.apply)
	}
	args = maps.Clone(ids)
	args["depends_on"] = []string{}
	args["archive_bindings"] = []map[string]any{{"artifact_name": "image", "registry_id": "registry", "image_name": "service"}}
	out = callToolOutput(t, session, "orbit_update_pipeline_stage_node", args)
	rec.check(t, true, "pipeline", "stage")
	checkWriteOutput(t, out, "update_pipeline_stage_node", ids)
	if rec.update.Name != nil || rec.update.DependsOn == nil || len(*rec.update.DependsOn) != 0 || rec.update.ArchiveBindings == nil || len(*rec.update.ArchiveBindings) != 1 || (*rec.update.ArchiveBindings)[0] != (pipelinedto.ArchiveBinding{ArtifactName: "image", RegistryId: "registry", ImageName: "service"}) {
		t.Fatalf("node update: %+v", rec.update)
	}
}

func TestCIConfigRejectsEmptyUpdates(t *testing.T) {
	session := ciConfigSession(t, Dependencies{SelectedProjectId: "project-1", TransactionRunner: markedTransaction{}}, false)
	for tool, ids := range map[string]map[string]any{
		"orbit_update_repository":          {"repository_id": "repo"},
		"orbit_update_artifact_registry":   {"registry_id": "registry"},
		"orbit_update_pipeline_stage":      {"stage_id": "stage"},
		"orbit_update_pipeline":            {"pipeline_id": "pipeline"},
		"orbit_update_pipeline_stage_node": {"pipeline_id": "pipeline", "stage_id": "stage"},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: ids})
		if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "at least one") {
			t.Fatalf("%s: %+v, %v", tool, result, err)
		}
	}
}

type ciRepositoryRecorder struct {
	RepositoryService
	portCall
}

func (rec *ciRepositoryRecorder) CreateRepository(ctx context.Context, actor string, input repositorydto.RepositoryCreateInput) (repositorydto.RepositoryDetail, error) {
	rec.record(ctx, actor, input.ProjectId, input.Code)
	return repositorydto.RepositoryDetail{Repository: model.Repository{Id: "repo-1", Name: input.Name, Code: input.Code}}, nil
}

func (rec *ciRepositoryRecorder) UpdateRepository(ctx context.Context, actor, project, id string, _ repositorydto.RepositoryUpdateInput) (repositorydto.RepositoryDetail, error) {
	rec.record(ctx, actor, project, id)
	return repositorydto.RepositoryDetail{Repository: model.Repository{Id: id}}, nil
}

func (rec *ciRepositoryRecorder) DeleteRepository(ctx context.Context, actor, project, id string) error {
	rec.record(ctx, actor, project, id)
	return nil
}

func TestRepositoryCreateAndUpdateRunOutsideSQLTransaction(t *testing.T) {
	rec := &ciRepositoryRecorder{}
	session := ciConfigSession(t, Dependencies{SelectedProjectId: "project-1", TransactionRunner: markedTransaction{}, Repository: rec}, false)

	created := callToolOutput(t, session, "orbit_create_repository", map[string]any{
		"name": "Demo", "code": "demo", "repository_url": "https://example.test/demo.git",
	})
	rec.check(t, false, "demo")
	checkWriteOutput(t, created, "create_repository", map[string]any{"repository_id": "repo-1"})

	updated := callToolOutput(t, session, "orbit_update_repository", map[string]any{
		"repository_id": "repo-1", "name": "Demo Updated",
	})
	rec.check(t, false, "repo-1")
	checkWriteOutput(t, updated, "update_repository", map[string]any{"repository_id": "repo-1"})

	deleted := callToolOutput(t, session, "orbit_delete_repository", map[string]any{"repository_id": "repo-1"})
	rec.check(t, true, "repo-1")
	checkWriteOutput(t, deleted, "delete_repository", map[string]any{"repository_id": "repo-1"})
}
