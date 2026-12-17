package security

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	authdto "github.com/leoninew/pomelo-orbit/internal/application/auth/dto"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type CurrentUserContext struct {
	User        model.User
	Permissions []string
}

type Authenticator struct {
	logger  *slog.Logger
	service authsvc.Service
}

func New(logger *slog.Logger, service authsvc.Service) Authenticator {
	return Authenticator{logger: logger, service: service}
}

func (a Authenticator) CurrentUser(c *gin.Context) (model.User, bool) {
	token, ok := extractBearerToken(c.GetHeader("Authorization"))
	if !ok {
		transport.WriteStatusError(c, http.StatusUnauthorized, "Not authenticated")
		return model.User{}, false
	}
	user, err := a.service.AuthenticateUser(c.Request.Context(), token)
	if err != nil {
		a.writeAuthError(c, err)
		return model.User{}, false
	}
	return user, true
}

func (a Authenticator) AuthenticatedUser(c *gin.Context) (authdto.AuthenticatedUser, bool) {
	return a.authenticate(c)
}

func (a Authenticator) RequirePermission(c *gin.Context, permission string) (CurrentUserContext, bool) {
	authenticated, ok := a.authenticate(c)
	if !ok {
		return CurrentUserContext{}, false
	}
	if HasPermission(authenticated.Permissions, permission) {
		return CurrentUserContext{User: authenticated.User, Permissions: authenticated.Permissions}, true
	}
	transport.WriteStatusError(c, http.StatusForbidden, "Permission denied")
	return CurrentUserContext{}, false
}

func (a Authenticator) authenticate(c *gin.Context) (authdto.AuthenticatedUser, bool) {
	token, ok := extractBearerToken(c.GetHeader("Authorization"))
	if !ok {
		transport.WriteStatusError(c, http.StatusUnauthorized, "Not authenticated")
		return authdto.AuthenticatedUser{}, false
	}
	authenticated, err := a.service.Authenticate(c.Request.Context(), token)
	if err != nil {
		a.writeAuthError(c, err)
		return authdto.AuthenticatedUser{}, false
	}
	return authenticated, true
}

func (a Authenticator) writeAuthError(c *gin.Context, err error) {
	if apperror.IsKind(err, apperror.KindUnauthorized) {
		transport.WriteStatusError(c, http.StatusUnauthorized, "Invalid token")
		return
	}
	if a.logger != nil {
		a.logger.Error("load current user failed", "error", err)
	}
	transport.WriteError(c, apperror.Wrap(apperror.KindUnavailable, "", err))
}

func extractBearerToken(header string) (string, bool) {
	header = strings.TrimSpace(header)
	scheme, rest, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(rest)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

func HasPermission(permissions []string, permission string) bool {
	for _, item := range permissions {
		if item == permission {
			return true
		}
	}
	return false
}
