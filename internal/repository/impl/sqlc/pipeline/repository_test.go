package pipelinerepo

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestLockApplicationPipelineReportsDeletedRow(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('pipeline-1', 'project-1', 'application', 'Build')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database)
	if err := store.LockApplicationPipeline(context.Background(), "project-1", "pipeline-1"); err != nil {
		t.Fatalf("lock existing application pipeline: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM pipeline WHERE id = 'pipeline-1'`); err != nil {
		t.Fatal(err)
	}
	if err := store.LockApplicationPipeline(context.Background(), "project-1", "pipeline-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("lock deleted application pipeline: got %v, want ErrNotFound", err)
	}
}

func TestListPipelinesBindsNamedFilterAndPaginationParameters(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	createdAt := time.Now().UTC()
	if _, err := database.Exec(`
		INSERT INTO pipeline (
			id, project_id, kind, name, description, variable_declarations, version, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "pipeline-1", nil, "template", "Build image", "", "[]", 1, createdAt, createdAt); err != nil {
		t.Fatal(err)
	}

	result, err := NewRepository(database).ListPipelines(context.Background(), "project-1", "template", 1, 20, "image")
	if err != nil {
		t.Fatalf("list pipelines: %v", err)
	}
	if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != "pipeline-1" {
		t.Fatalf("pipelines=%+v", result)
	}
}

func TestListPipelinesScopesGlobalTemplatesAndApplicationPipelines(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	createdAt := time.Now().UTC()
	for _, values := range [][]any{
		{"template-1", nil, "template", "Shared build", "", "[]"},
		{"application-1", "project-1", "application", "Project one build", "", "[]"},
		{"application-2", "project-2", "application", "Project two build", "", "[]"},
	} {
		if _, err := database.Exec(`
			INSERT INTO pipeline (id, project_id, kind, name, description, variable_declarations, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)
		`, values[0], values[1], values[2], values[3], values[4], values[5], createdAt, createdAt); err != nil {
			t.Fatal(err)
		}
	}

	store := NewRepository(database)
	for _, projectId := range []string{"project-1", "project-2"} {
		result, err := store.ListPipelines(context.Background(), projectId, "template", 1, 20, "")
		if err != nil {
			t.Fatalf("list global templates for %s: %v", projectId, err)
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != "template-1" || result.Items[0].ProjectId != nil {
			t.Fatalf("global templates for %s = %+v", projectId, result)
		}
	}

	for _, testCase := range []struct {
		projectId  string
		pipelineId string
	}{
		{projectId: "project-1", pipelineId: "application-1"},
		{projectId: "project-2", pipelineId: "application-2"},
	} {
		result, err := store.ListPipelines(context.Background(), testCase.projectId, "application", 1, 20, "")
		if err != nil {
			t.Fatalf("list application pipelines for %s: %v", testCase.projectId, err)
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != testCase.pipelineId {
			t.Fatalf("application pipelines for %s = %+v", testCase.projectId, result)
		}
	}
}

func TestListPipelineStageTemplatesScopesGlobally(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`INSERT INTO pipeline (id, project_id, kind, name) VALUES ('application-1', 'project-1', 'application', 'Build')`); err != nil {
		t.Fatal(err)
	}
	createdAt := time.Now().UTC()
	if _, err := database.Exec(`
		INSERT INTO pipeline_stage_template (
			id, name, image, script, description, version, artifacts, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "stage-template", "Shared build", "docker:27", "docker build .", "", 1, "[]", createdAt, createdAt); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
		INSERT INTO pipeline_stage_node (
			id, pipeline_id, name, image, script, description, artifacts, depends_on, sort_order, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "stage-application", "application-1", "Private build", "docker:27", "docker build .", "", "[]", "[]", 0, createdAt, createdAt); err != nil {
		t.Fatal(err)
	}

	store := NewRepository(database)
	result, err := store.ListPipelineStageTemplates(context.Background(), 1, 20, "")
	if err != nil {
		t.Fatalf("list global stage templates: %v", err)
	}
	if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != "stage-template" {
		t.Fatalf("global stage templates = %+v", result)
	}

	stage, err := store.PipelineStageTemplate(context.Background(), "stage-template")
	if err != nil {
		t.Fatalf("load global stage template: %v", err)
	}
	if stage.Id != "stage-template" || stage.Version != 1 {
		t.Fatalf("global stage template = %+v", stage)
	}
}

func TestPipelineStageNodesUnifiedForTemplateAndApplicationPipelines(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	store := NewRepository(database)
	ctx := context.Background()
	projectId := "project-1"
	srcId := "tmpl-stage-1"
	srcName := "Build"
	srcVer := 2
	srcDesc := "Build template"

	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: "tmpl-pipe", Kind: model.PipelineKindTemplate,
		Name: "Template Pipe", VariableDeclarations: "[]", Version: 1,
	}, []model.PipelineStageNode{{
		Id: "tmpl-node-1", PipelineId: "tmpl-pipe",
		SourceTemplateStageId: &srcId, SourceTemplateStageName: &srcName,
		SourceTemplateStageVersion: &srcVer, SourceTemplateStageDescription: &srcDesc,
		Name: "build", Image: "golang:1.24", Script: "go test ./...",
		Artifacts: "[]", DependsOn: "[]", SortOrder: 1,
	}}); err != nil {
		t.Fatalf("create template pipeline with nodes: %v", err)
	}

	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: "app-pipe", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "App Pipe", VariableDeclarations: "[]", Version: 1,
	}, []model.PipelineStageNode{{
		Id: "app-node-1", PipelineId: "app-pipe",
		Name: "compile", Image: "golang:1.24", Script: "go build ./...",
		Artifacts: "[]", DependsOn: "[]", SortOrder: 1,
	}}); err != nil {
		t.Fatalf("create application pipeline with nodes: %v", err)
	}

	tmplNodes, err := store.PipelineStageNodes(ctx, "project-2", "tmpl-pipe")
	if err != nil {
		t.Fatalf("load template pipeline nodes: %v", err)
	}
	if len(tmplNodes) != 1 || tmplNodes[0].Id != "tmpl-node-1" || tmplNodes[0].SourceTemplateStageVersion == nil || *tmplNodes[0].SourceTemplateStageVersion != 2 {
		t.Fatalf("template nodes = %+v", tmplNodes)
	}

	appNodes, err := store.PipelineStageNodes(ctx, "project-1", "app-pipe")
	if err != nil {
		t.Fatalf("load application pipeline nodes: %v", err)
	}
	if len(appNodes) != 1 || appNodes[0].Id != "app-node-1" || appNodes[0].SourceTemplateStageId != nil {
		t.Fatalf("application nodes = %+v", appNodes)
	}

	crossProjectNodes, err := store.PipelineStageNodes(ctx, "project-2", "app-pipe")
	if err != nil {
		t.Fatalf("load cross-project application pipeline nodes: %v", err)
	}
	if len(crossProjectNodes) != 0 {
		t.Fatalf("expected 0 cross-project nodes, got %+v", crossProjectNodes)
	}

	if err := store.UpdatePipelineWithStageNodes(ctx, "project-2", model.Pipeline{
		Id: "tmpl-pipe", Kind: model.PipelineKindTemplate,
		Name: "Template Pipe", VariableDeclarations: "[]", Version: 2,
	}, []model.PipelineStageNode{{
		Id: "tmpl-node-2", PipelineId: "tmpl-pipe",
		SourceTemplateStageId: &srcId, SourceTemplateStageName: &srcName,
		SourceTemplateStageVersion: &srcVer, SourceTemplateStageDescription: &srcDesc,
		Name: "lint", Image: "golang:1.24", Script: "golangci-lint run",
		Artifacts: "[]", DependsOn: "[]", SortOrder: 1,
	}}); err != nil {
		t.Fatalf("update template pipeline with nodes: %v", err)
	}

	updatedTmplNodes, err := store.PipelineStageNodes(ctx, "project-1", "tmpl-pipe")
	if err != nil {
		t.Fatalf("reload template pipeline nodes: %v", err)
	}
	if len(updatedTmplNodes) != 1 || updatedTmplNodes[0].Id != "tmpl-node-2" {
		t.Fatalf("updated template nodes = %+v", updatedTmplNodes)
	}
}

func TestRepositoryTranslatesDuplicateAndForeignKeyErrors(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(database)
	ctx := context.Background()
	projectId := "project-1"

	if err := store.CreatePipeline(ctx, model.Pipeline{
		Id: "pipeline-1", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Build", VariableDeclarations: "[]", Version: 1,
	}); err != nil {
		t.Fatalf("create first pipeline: %v", err)
	}
	if err := store.CreatePipeline(ctx, model.Pipeline{
		Id: "pipeline-2", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Build", VariableDeclarations: "[]", Version: 1,
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate CreatePipeline error = %v, want ErrDuplicate", err)
	}

	if err := store.CreatePipeline(ctx, model.Pipeline{
		Id: "pipeline-2", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Deploy", VariableDeclarations: "[]", Version: 1,
	}); err != nil {
		t.Fatalf("create second pipeline: %v", err)
	}
	if err := store.UpdatePipeline(ctx, projectId, model.Pipeline{
		Id: "pipeline-2", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Build", VariableDeclarations: "[]", Version: 2,
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate UpdatePipeline error = %v, want ErrDuplicate", err)
	}

	missingRegistryArtifacts := `[{"name":"image","collector":"docker_image","reference":"app:latest","registry_id":"missing-registry","image_name":"org/app"}]`
	pipelineId := "pipeline-missing-fk"
	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: pipelineId, ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Archive build", VariableDeclarations: "[]", Version: 1,
	}, []model.PipelineStageNode{{
		Id: "stage-missing-fk", PipelineId: pipelineId, Name: "build", Image: "docker:27", Script: "echo ok",
		Artifacts: missingRegistryArtifacts, DependsOn: "[]", SortOrder: 0,
	}}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("missing archive registry error = %v, want ErrMissingReference", err)
	}

	if err := store.CreatePipelineStageTemplate(ctx, model.PipelineStageTemplate{
		Id: "template-stage-1", Name: "Template build", Image: "docker:27", Script: "echo ok", Version: 1, Artifacts: "[]",
	}); err != nil {
		t.Fatalf("create stage template: %v", err)
	}
	if err := store.CreatePipelineStageTemplate(ctx, model.PipelineStageTemplate{
		Id: "template-stage-dup", Name: "Template build", Image: "docker:27", Script: "echo ok", Version: 1, Artifacts: "[]",
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate CreatePipelineStageTemplate error = %v, want ErrDuplicate", err)
	}

	if _, err := database.Exec(`
		CREATE TABLE test_pipeline_ref (
			pipeline_id TEXT NOT NULL REFERENCES pipeline(id)
		);
		CREATE TABLE test_stage_template_ref (
			template_id TEXT NOT NULL REFERENCES pipeline_stage_template(id)
		);
		INSERT INTO test_pipeline_ref (pipeline_id) VALUES ('pipeline-1');
		INSERT INTO test_stage_template_ref (template_id) VALUES ('template-stage-1');
	`); err != nil {
		t.Fatal(err)
	}
	if err := store.DeletePipeline(ctx, projectId, "pipeline-1"); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("referenced DeletePipeline error = %v, want ErrReferenced", err)
	}
	if err := store.DeletePipelineStageTemplate(ctx, "template-stage-1"); !errors.Is(err, repository.ErrReferenced) {
		t.Fatalf("referenced DeletePipelineStageTemplate error = %v, want ErrReferenced", err)
	}
}

func TestListPipelinesAndStageTemplatesUseTrimmedSearchPattern(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	store := NewRepository(database)
	ctx := context.Background()
	projectId := "project-1"

	for _, name := range []string{"Build API", "Deploy Web"} {
		if err := store.CreatePipeline(ctx, model.Pipeline{
			Id: "id-" + name, ProjectId: &projectId, Kind: model.PipelineKindApplication,
			Name: name, VariableDeclarations: "[]", Version: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Docker Build", "Go Test"} {
		if err := store.CreatePipelineStageTemplate(ctx, model.PipelineStageTemplate{
			Id: "stage-" + name, Name: name, Image: "alpine", Script: "echo ok", Version: 1, Artifacts: "[]",
		}); err != nil {
			t.Fatal(err)
		}
	}

	allPipelines, err := store.ListPipelines(ctx, projectId, model.PipelineKindApplication, 1, 20, "   ")
	if err != nil {
		t.Fatalf("list pipelines with blank search: %v", err)
	}
	if allPipelines.Total != 2 {
		t.Fatalf("blank search pipeline total = %d, want 2", allPipelines.Total)
	}
	trimmedPipelines, err := store.ListPipelines(ctx, projectId, model.PipelineKindApplication, 1, 20, "  Build  ")
	if err != nil {
		t.Fatalf("list pipelines with padded search: %v", err)
	}
	if trimmedPipelines.Total != 1 || trimmedPipelines.Items[0].Name != "Build API" {
		t.Fatalf("padded search pipelines = %+v", trimmedPipelines)
	}

	allStages, err := store.ListPipelineStageTemplates(ctx, 1, 20, "   ")
	if err != nil {
		t.Fatalf("list stage templates with blank search: %v", err)
	}
	if allStages.Total != 2 {
		t.Fatalf("blank search stage total = %d, want 2", allStages.Total)
	}
	trimmedStages, err := store.ListPipelineStageTemplates(ctx, 1, 20, "  Docker  ")
	if err != nil {
		t.Fatalf("list stage templates with padded search: %v", err)
	}
	if trimmedStages.Total != 1 || trimmedStages.Items[0].Name != "Docker Build" {
		t.Fatalf("padded search stages = %+v", trimmedStages)
	}
}

func TestUpdateApplicationPipelineWithStageNodesIfVersionRollsBackAtomically(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	store := NewRepository(database)
	ctx := context.Background()
	projectId := "project-tx"
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-tx', 'TX', 'tx')`); err != nil {
		t.Fatal(err)
	}
	pipeline := model.Pipeline{
		Id: "pipe-tx", ProjectId: &projectId, Kind: model.PipelineKindApplication,
		Name: "Original", VariableDeclarations: "[]", Version: 1,
	}
	initialNode := model.PipelineStageNode{
		Id: "stage-old", PipelineId: pipeline.Id,
		Name: "Old", Image: "alpine", Script: "echo old", Artifacts: "[]", DependsOn: "[]",
	}
	if err := store.CreatePipelineWithStageNodes(ctx, pipeline, []model.PipelineStageNode{initialNode}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `
		CREATE TRIGGER fail_stage_insert BEFORE INSERT ON pipeline_stage_node
		BEGIN SELECT RAISE(ABORT, 'forced stage insert failure'); END;
	`); err != nil {
		t.Fatal(err)
	}
	updated := pipeline
	updated.Name = "Renamed"
	updated.Version = 2
	err := store.UpdateApplicationPipelineWithStageNodesIfVersion(ctx, projectId, updated, []model.PipelineStageNode{{
		Id: "stage-new", PipelineId: pipeline.Id,
		Name: "New", Image: "alpine", Script: "echo new", Artifacts: "[]", DependsOn: "[]",
	}}, 1)
	if err == nil {
		t.Fatal("expected UpdateApplicationPipelineWithStageNodesIfVersion to fail on trigger")
	}
	gotPipeline, err := store.Pipeline(ctx, projectId, pipeline.Id)
	if err != nil {
		t.Fatal(err)
	}
	if gotPipeline.Name != "Original" || gotPipeline.Version != 1 {
		t.Fatalf("pipeline header was not rolled back: %+v", gotPipeline)
	}
	gotNodes, err := store.PipelineStageNodes(ctx, projectId, pipeline.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotNodes) != 1 || gotNodes[0].Id != "stage-old" {
		t.Fatalf("pipeline stage nodes were not rolled back: %+v", gotNodes)
	}
}

func TestPipelineBatchReadsHandleEmptyDuplicatesPartialAndScope(t *testing.T) {
	database := openRepositoryTestDatabase(t)
	store := NewRepository(database)
	ctx := context.Background()
	project1, project2 := "project-1", "project-2"

	// Empty inputs short-circuit without SQL errors.
	if got, err := store.PipelineStageTemplatesByIds(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty PipelineStageTemplatesByIds = (%+v, %v)", got, err)
	}
	if got, err := store.PipelineStageNodesByPipelineIds(ctx, project1, []string{}); err != nil || len(got) != 0 {
		t.Fatalf("empty PipelineStageNodesByPipelineIds = (%+v, %v)", got, err)
	}
	if got, err := store.PipelineSnapshotsByVersions(ctx, project1, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty PipelineSnapshotsByVersions = (%+v, %v)", got, err)
	}

	// Seed templates, pipelines, nodes, and snapshots.
	for _, tpl := range []model.PipelineStageTemplate{
		{Id: "tpl-a", Name: "Build A", Image: "alpine", Script: "echo a", Version: 2, Artifacts: "[]"},
		{Id: "tpl-b", Name: "Build B", Image: "alpine", Script: "echo b", Version: 3, Artifacts: "[]"},
	} {
		if err := store.CreatePipelineStageTemplate(ctx, tpl); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: "pipe-tmpl", Kind: model.PipelineKindTemplate, Name: "Template", VariableDeclarations: "[]", Version: 2,
	}, []model.PipelineStageNode{
		{Id: "tn-2", PipelineId: "pipe-tmpl", Name: "second", Image: "alpine", Script: "echo 2", Artifacts: "[]", DependsOn: "[]", SortOrder: 2},
		{Id: "tn-1", PipelineId: "pipe-tmpl", Name: "first", Image: "alpine", Script: "echo 1", Artifacts: "[]", DependsOn: "[]", SortOrder: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: "pipe-p1", ProjectId: &project1, Kind: model.PipelineKindApplication, Name: "App 1", VariableDeclarations: "[]", Version: 1,
	}, []model.PipelineStageNode{
		{Id: "an-1", PipelineId: "pipe-p1", Name: "build", Image: "alpine", Script: "echo p1", Artifacts: "[]", DependsOn: "[]", SortOrder: 0},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePipelineWithStageNodes(ctx, model.Pipeline{
		Id: "pipe-p2", ProjectId: &project2, Kind: model.PipelineKindApplication, Name: "App 2", VariableDeclarations: "[]", Version: 1,
	}, []model.PipelineStageNode{
		{Id: "an-2", PipelineId: "pipe-p2", Name: "build", Image: "alpine", Script: "echo p2", Artifacts: "[]", DependsOn: "[]", SortOrder: 0},
	}); err != nil {
		t.Fatal(err)
	}
	for _, snap := range []model.PipelineSnapshot{
		{Id: "snap-t-1", PipelineId: "pipe-tmpl", PipelineName: "Template", PipelineVersion: 1, SourcePipelineId: "pipe-tmpl", SourceTemplateName: "Template", SourceTemplateVersion: 1, RepositoryId: "", RepositoryName: "", StagesSnapshot: "[]", VariablesSnapshot: "[]"},
		{Id: "snap-t-2", PipelineId: "pipe-tmpl", PipelineName: "Template", PipelineVersion: 2, SourcePipelineId: "pipe-tmpl", SourceTemplateName: "Template", SourceTemplateVersion: 2, RepositoryId: "", RepositoryName: "", StagesSnapshot: "[]", VariablesSnapshot: "[]"},
		{Id: "snap-p2-1", ProjectId: &project2, PipelineId: "pipe-p2", PipelineName: "App 2", PipelineVersion: 1, SourcePipelineId: "pipe-tmpl", SourceTemplateName: "Template", SourceTemplateVersion: 1, RepositoryId: "r", RepositoryName: "R", StagesSnapshot: "[]", VariablesSnapshot: "[]"},
	} {
		if err := store.CreatePipelineSnapshot(ctx, snap); err != nil {
			t.Fatal(err)
		}
	}

	// Templates: duplicate IDs + partial hit.
	templates, err := store.PipelineStageTemplatesByIds(ctx, []string{"tpl-a", "tpl-a", "missing", "tpl-b"})
	if err != nil || len(templates) != 2 || templates["tpl-a"].Version != 2 || templates["tpl-b"].Version != 3 {
		t.Fatalf("PipelineStageTemplatesByIds = (%+v, %v)", templates, err)
	}

	// Nodes: duplicate IDs + partial hit + project isolation + sort_order ordering.
	nodesByPipe, err := store.PipelineStageNodesByPipelineIds(ctx, project1, []string{"pipe-tmpl", "pipe-p1", "pipe-p1", "pipe-p2", "missing"})
	if err != nil {
		t.Fatalf("PipelineStageNodesByPipelineIds: %v", err)
	}
	if len(nodesByPipe) != 2 || len(nodesByPipe["pipe-p2"]) != 0 {
		t.Fatalf("expected only pipe-tmpl and pipe-p1 nodes for project-1, got %+v", nodesByPipe)
	}
	if len(nodesByPipe["pipe-tmpl"]) != 2 || nodesByPipe["pipe-tmpl"][0].Id != "tn-1" || nodesByPipe["pipe-tmpl"][1].Id != "tn-2" {
		t.Fatalf("template nodes order = %+v", nodesByPipe["pipe-tmpl"])
	}

	// Snapshots: duplicate keys + partial hit + exact (pipeline_id, version) filtering + project isolation.
	k1 := repository.PipelineSnapshotVersionKey{PipelineId: "pipe-tmpl", PipelineVersion: 1}
	k2 := repository.PipelineSnapshotVersionKey{PipelineId: "pipe-tmpl", PipelineVersion: 2}
	kMissing := repository.PipelineSnapshotVersionKey{PipelineId: "pipe-tmpl", PipelineVersion: 9}
	kOtherProject := repository.PipelineSnapshotVersionKey{PipelineId: "pipe-p2", PipelineVersion: 1}
	snaps, err := store.PipelineSnapshotsByVersions(ctx, project1, []repository.PipelineSnapshotVersionKey{k1, k1, kMissing, kOtherProject})
	if err != nil {
		t.Fatalf("PipelineSnapshotsByVersions: %v", err)
	}
	if len(snaps) != 1 || snaps[k1].Id != "snap-t-1" {
		t.Fatalf("PipelineSnapshotsByVersions = %+v, want only snap-t-1", snaps)
	}
	if _, exists := snaps[k2]; exists {
		t.Fatalf("unrequested snapshot version 2 should not be included: %+v", snaps)
	}
}

func openRepositoryTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	// Keep list assertions independent of bundled seed templates in this isolated database.
	if _, err := database.Exec(`DELETE FROM pipeline_stage_node; DELETE FROM pipeline_stage_template; DELETE FROM pipeline; INSERT INTO project (id, name, code) VALUES ('project-1', 'Project 1', 'project-1'), ('project-2', 'Project 2', 'project-2')`); err != nil {
		t.Fatal(err)
	}
	return database
}
