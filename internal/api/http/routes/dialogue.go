package routes

import (
	"github.com/gin-gonic/gin"

	dialoguehandler "github.com/leoninew/pomelo-orbit/internal/api/http/handler/dialogue"
)

func (r Router) registerDialogue(engine *gin.Engine) {
	handler := dialoguehandler.New(r.logger, r.deps.DialogueService, r.deps.Authenticator)
	engine.GET("/api/assistant/conversation", handler.ListConversations)
	engine.GET("/api/assistant/conversation/:conversation_id", handler.Conversation)
	engine.DELETE("/api/assistant/conversation/:conversation_id", handler.DeleteConversation)
	engine.POST("/api/assistant/turn/stream", handler.StreamTurn)
}
