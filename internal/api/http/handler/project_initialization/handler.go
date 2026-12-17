package projectinitializationhandler

import (
	"log/slog"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	projectinitializationsvc "github.com/leoninew/pomelo-orbit/internal/application/project_initialization/usecase"
)

type Handler struct {
	service       projectinitializationsvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service projectinitializationsvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}
