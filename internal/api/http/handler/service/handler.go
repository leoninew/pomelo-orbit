package servicehandler

import (
	"log/slog"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	servicesvc "github.com/leoninew/pomelo-orbit/internal/application/service/usecase"
)

type Handler struct {
	service       servicesvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service servicesvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}
