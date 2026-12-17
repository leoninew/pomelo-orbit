package applicationhandler

import (
	"log/slog"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	applicationsvc "github.com/leoninew/pomelo-orbit/internal/application/application/usecase"
)

type Handler struct {
	service       applicationsvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service applicationsvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}
