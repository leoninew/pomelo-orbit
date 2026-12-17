package deploymenthandler

import (
	"log/slog"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	deploymentsvc "github.com/leoninew/pomelo-orbit/internal/application/deployment/usecase"
)

type Handler struct {
	service       deploymentsvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service deploymentsvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}
