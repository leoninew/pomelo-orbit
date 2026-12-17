package dialoguerepo

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	_ "modernc.org/sqlite"
)

func openSQLiteDialogueDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	return database
}

func TestRepositoryListsMessagesInOrderAndDeletesConversationCascade(t *testing.T) {
	database := openSQLiteDialogueDB(t)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO project (id, name, code) VALUES ('project-1', 'Project one', 'project-one'), ('project-2', 'Project two', 'project-two')`); err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	repository := NewRepository(database)
	createdAt := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	conversations := []model.DeploymentDialogueConversation{
		{Id: "conversation-1", ProjectId: "project-1", CreatedByUserId: "user-1", Title: "早些的对话", CreatedAt: createdAt, UpdatedAt: createdAt},
		{Id: "conversation-2", ProjectId: "project-1", CreatedByUserId: "user-1", Title: "较新的对话", CreatedAt: createdAt, UpdatedAt: createdAt.Add(time.Minute)},
		{Id: "conversation-3", ProjectId: "project-2", CreatedByUserId: "user-1", Title: "另一项目", CreatedAt: createdAt, UpdatedAt: createdAt.Add(2 * time.Minute)},
	}
	for _, conversation := range conversations {
		if err := repository.CreateDeploymentDialogueConversation(ctx, conversation); err != nil {
			t.Fatalf("create conversation %s: %v", conversation.Id, err)
		}
	}
	const toolCallsJSON = `[{"name":"orbit_list_pipelines","arguments":{},"result":{"pipelines":[]}}]`
	for _, message := range []model.DeploymentDialogueMessage{
		{Id: "message-2", ConversationId: "conversation-2", Role: "assistant", Content: "回答", ToolCallsJSON: toolCallsJSON, CreatedAt: createdAt},
		{Id: "message-1", ConversationId: "conversation-2", Role: "user", Content: "问题", CreatedAt: createdAt},
	} {
		if err := repository.CreateDeploymentDialogueMessage(ctx, "project-1", message); err != nil {
			t.Fatalf("create message %s: %v", message.Id, err)
		}
	}

	items, err := repository.ListDeploymentDialogueConversations(ctx, "project-1")
	if err != nil {
		t.Fatalf("list conversations: %v", err)
	}
	if len(items) != 2 || items[0].Id != "conversation-2" || items[1].Id != "conversation-1" {
		t.Fatalf("conversations = %#v", items)
	}
	messages, err := repository.ListDeploymentDialogueMessages(ctx, "project-1", "conversation-2")
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 2 || messages[0].Id != "message-1" || messages[1].Id != "message-2" {
		t.Fatalf("messages = %#v", messages)
	}
	if messages[0].ToolCallsJSON != "" || messages[1].ToolCallsJSON != toolCallsJSON {
		t.Fatalf("tool calls round trip: user = %q, assistant = %q", messages[0].ToolCallsJSON, messages[1].ToolCallsJSON)
	}

	if err := repository.DeleteDeploymentDialogueConversation(ctx, "project-1", "conversation-2"); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM deployment_dialogue_message WHERE conversation_id = 'conversation-2'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("conversation messages = %d, want 0", count)
	}
}

func TestRepositoryIsolationErrorTranslationAndExplicitCascade(t *testing.T) {
	database := openSQLiteDialogueDB(t)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project one', 'project-one'), ('project-2', 'Project two', 'project-two')`); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

	conv := model.DeploymentDialogueConversation{
		Id: "conv-1", ProjectId: "project-1", CreatedByUserId: "user-1", Title: "Title", CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateDeploymentDialogueConversation(ctx, conv); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateDeploymentDialogueConversation(ctx, conv); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate conversation err = %v, want ErrDuplicate", err)
	}

	if err := repo.CreateDeploymentDialogueMessage(ctx, "project-2", model.DeploymentDialogueMessage{
		Id: "msg-cross", ConversationId: "conv-1", Role: "user", Content: "cross", CreatedAt: now,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project message err = %v, want ErrNotFound", err)
	}
	if err := repo.CreateDeploymentDialogueMessage(ctx, "project-1", model.DeploymentDialogueMessage{
		Id: "msg-1", ConversationId: "conv-1", Role: "user", Content: "hello", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	if err := repo.TouchDeploymentDialogueConversation(ctx, "project-2", "conv-1", now.Add(time.Minute)); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project touch err = %v, want ErrNotFound", err)
	}
	if err := repo.TouchDeploymentDialogueConversation(ctx, "project-1", "conv-1", now.Add(time.Minute)); err != nil {
		t.Fatalf("touch conversation err = %v", err)
	}

	// Disable SQLite FK cascade to simulate MySQL without FK cascade and verify explicit child deletion.
	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteDeploymentDialogueConversation(ctx, "project-2", "conv-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-project delete err = %v, want ErrNotFound", err)
	}
	var remaining int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM deployment_dialogue_message WHERE conversation_id = 'conv-1'`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("cross-project delete must preserve messages: remaining=%d err=%v", remaining, err)
	}
	if err := repo.DeleteDeploymentDialogueConversation(ctx, "project-1", "conv-1"); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM deployment_dialogue_message WHERE conversation_id = 'conv-1'`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("explicit cascade messages = %d, err = %v, want 0", remaining, err)
	}
	if err := repo.DeleteDeploymentDialogueConversation(ctx, "project-1", "conv-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("second delete err = %v, want ErrNotFound", err)
	}

	if _, err := database.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateDeploymentDialogueConversation(ctx, model.DeploymentDialogueConversation{
		Id: "conv-fk", ProjectId: "missing-project", CreatedByUserId: "user-1", Title: "Bad FK", CreatedAt: now, UpdatedAt: now,
	}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("missing project FK err = %v, want ErrMissingReference", err)
	}
}

func TestSQLiteDialogueMessageToolCallsMigrationRoundTrip(t *testing.T) {
	database := openSQLiteDialogueDB(t)
	const driver = config.DatabaseDriverSQLite
	if err := db.MigrateTo(database, driver, 62); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := database.ExecContext(ctx, `INSERT INTO project (id, name, code) VALUES ('project-1', 'Project one', 'project-one')`); err != nil {
		t.Fatal(err)
	}
	repository := NewRepository(database)
	createdAt := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	conversation := model.DeploymentDialogueConversation{
		Id: "conversation-1", ProjectId: "project-1", CreatedByUserId: "user-1", Title: "历史对话", CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	if err := repository.CreateDeploymentDialogueConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO deployment_dialogue_message (id, conversation_id, role, content, created_at)
		VALUES ('historical-message', 'conversation-1', 'assistant', '历史回答', ?)`, createdAt); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateTo(database, driver, 63); err != nil {
		t.Fatal(err)
	}
	messages, err := repository.ListDeploymentDialogueMessages(ctx, conversation.ProjectId, conversation.Id)
	if err != nil || len(messages) != 1 || messages[0].Content != "历史回答" || messages[0].ToolCallsJSON != "" {
		t.Fatalf("upgraded historical message: messages=%#v err=%v", messages, err)
	}
	if err := db.MigrateTo(database, driver, 62); err != nil {
		t.Fatal(err)
	}
	var content string
	var columns int
	err = database.QueryRowContext(ctx, `SELECT content,
		(SELECT count(*) FROM pragma_table_info('deployment_dialogue_message') WHERE name = 'tool_calls_json')
		FROM deployment_dialogue_message WHERE id = 'historical-message'`).Scan(&content, &columns)
	if err != nil || content != "历史回答" || columns != 0 {
		t.Fatalf("downgraded historical message: content=%q tool_calls_json columns=%d err=%v", content, columns, err)
	}
}
