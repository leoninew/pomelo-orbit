package dialoguerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	dialoguesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/dialogue"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.DeploymentDialogueStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *dialoguesqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *dialoguesqlc.Queries {
		return dialoguesqlc.New(dbtx)
	})
}

func (r Repository) ListDeploymentDialogueConversations(ctx context.Context, projectId string) ([]model.DeploymentDialogueConversation, error) {
	rows, err := r.q(ctx).ListDeploymentDialogueConversations(ctx, projectId)
	if err != nil {
		return nil, fmt.Errorf("list deployment dialogue conversations: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.DeploymentDialogueConversation, 0, len(rows))
	for _, row := range rows {
		items = append(items, conversationFrom(row))
	}
	return items, nil
}

func (r Repository) DeploymentDialogueConversation(ctx context.Context, projectId, id string) (model.DeploymentDialogueConversation, error) {
	row, err := r.q(ctx).DeploymentDialogueConversationById(ctx, dialoguesqlc.DeploymentDialogueConversationByIdParams{Id: id, ProjectId: projectId})
	if err != nil {
		return model.DeploymentDialogueConversation{}, fmt.Errorf("load deployment dialogue conversation %s: %w", id, sqlcommon.TranslateError(err))
	}
	return conversationFrom(row), nil
}

func (r Repository) ListDeploymentDialogueMessages(ctx context.Context, projectId, conversationId string) ([]model.DeploymentDialogueMessage, error) {
	rows, err := r.q(ctx).ListDeploymentDialogueMessages(ctx, dialoguesqlc.ListDeploymentDialogueMessagesParams{ProjectId: projectId, ConversationId: conversationId})
	if err != nil {
		return nil, fmt.Errorf("list deployment dialogue messages: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.DeploymentDialogueMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, messageFrom(row))
	}
	return items, nil
}

func (r Repository) CreateDeploymentDialogueConversation(ctx context.Context, conversation model.DeploymentDialogueConversation) error {
	if err := r.q(ctx).CreateDeploymentDialogueConversation(ctx, dialoguesqlc.CreateDeploymentDialogueConversationParams{
		Id:              conversation.Id,
		ProjectId:       conversation.ProjectId,
		CreatedByUserId: conversation.CreatedByUserId,
		Title:           conversation.Title,
		CreatedAt:       conversation.CreatedAt,
		UpdatedAt:       conversation.UpdatedAt,
	}); err != nil {
		return fmt.Errorf("create deployment dialogue conversation: %w", translateWriteError(err))
	}
	return nil
}

func (r Repository) CreateDeploymentDialogueMessage(ctx context.Context, projectId string, message model.DeploymentDialogueMessage) error {
	rowsAffected, err := r.q(ctx).CreateDeploymentDialogueMessage(ctx, dialoguesqlc.CreateDeploymentDialogueMessageParams{
		Id:             message.Id,
		ConversationId: message.ConversationId,
		Role:           message.Role,
		Content:        message.Content,
		ToolCallsJson:  sql.NullString{String: message.ToolCallsJSON, Valid: true},
		CreatedAt:      message.CreatedAt,
		ProjectId:      projectId,
	})
	if err != nil {
		return fmt.Errorf("create deployment dialogue message: %w", translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("create deployment dialogue message: %w", repository.ErrNotFound)
	}
	return nil
}

func (r Repository) TouchDeploymentDialogueConversation(ctx context.Context, projectId, id string, updatedAt time.Time) error {
	rowsAffected, err := r.q(ctx).TouchDeploymentDialogueConversation(ctx, dialoguesqlc.TouchDeploymentDialogueConversationParams{
		Id:        id,
		ProjectId: projectId,
		UpdatedAt: updatedAt,
	})
	if err != nil {
		return fmt.Errorf("touch deployment dialogue conversation %s: %w", id, translateWriteError(err))
	}
	if rowsAffected == 0 {
		return fmt.Errorf("touch deployment dialogue conversation %s: %w", id, repository.ErrNotFound)
	}
	return nil
}

func (r Repository) DeleteDeploymentDialogueConversation(ctx context.Context, projectId, id string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteDeploymentDialogueMessagesByConversation(txCtx, dialoguesqlc.DeleteDeploymentDialogueMessagesByConversationParams{
			ConversationId: id,
			ProjectId:      projectId,
		}); err != nil {
			return fmt.Errorf("delete deployment dialogue messages %s: %w", id, translateWriteError(err))
		}
		rowsAffected, err := q.DeleteDeploymentDialogueConversation(txCtx, dialoguesqlc.DeleteDeploymentDialogueConversationParams{
			Id:        id,
			ProjectId: projectId,
		})
		if err != nil {
			return fmt.Errorf("delete deployment dialogue conversation %s: %w", id, translateWriteError(err))
		}
		if rowsAffected == 0 {
			return fmt.Errorf("delete deployment dialogue conversation %s: %w", id, repository.ErrNotFound)
		}
		return nil
	})
}

func conversationFrom(row dialoguesqlc.DeploymentDialogueConversation) model.DeploymentDialogueConversation {
	return model.DeploymentDialogueConversation{
		Id:              row.Id,
		ProjectId:       row.ProjectId,
		CreatedByUserId: row.CreatedByUserId,
		Title:           row.Title,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func messageFrom(row dialoguesqlc.DeploymentDialogueMessage) model.DeploymentDialogueMessage {
	return model.DeploymentDialogueMessage{
		Id:             row.Id,
		ConversationId: row.ConversationId,
		Role:           row.Role,
		Content:        row.Content,
		ToolCallsJSON:  row.ToolCallsJson.String,
		CreatedAt:      row.CreatedAt,
	}
}

func isUniqueOrPrimaryKeyViolation(err error) bool {
	if sqlcommon.IsUniqueViolation(err) {
		return true
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

func translateWriteError(err error) error {
	if isUniqueOrPrimaryKeyViolation(err) {
		return fmt.Errorf("%w: %w", repository.ErrDuplicate, err)
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return fmt.Errorf("%w: %w", repository.ErrMissingReference, err)
	}
	return sqlcommon.TranslateError(err)
}
