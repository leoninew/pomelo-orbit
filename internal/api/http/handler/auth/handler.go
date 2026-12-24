package authhandler

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	authdto "github.com/leoninew/pomelo-orbit/internal/application/auth/dto"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	authv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/auth"
)

type TurnstileVerifier interface {
	Verify(ctx context.Context, token string, remoteIP string) error
}

type Handler struct {
	logger            *slog.Logger
	turnstile         config.TurnstileConfig
	googleConfig      config.GoogleConfig
	mcpHTTPEnabled    bool
	google            authsvc.GoogleService
	service           authsvc.Service
	authenticator     security.Authenticator
	turnstileVerifier TurnstileVerifier
}

func New(logger *slog.Logger, turnstile config.TurnstileConfig, googleConfig config.GoogleConfig, mcpHTTPEnabled bool, service authsvc.Service, google authsvc.GoogleService, authenticator security.Authenticator, verifier TurnstileVerifier) Handler {
	return Handler{logger: logger, turnstile: turnstile, googleConfig: googleConfig, mcpHTTPEnabled: mcpHTTPEnabled, google: google, service: service, authenticator: authenticator, turnstileVerifier: verifier}
}

func (h Handler) GetCSRFToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	token, err := h.service.NewCSRFToken()
	if err != nil {
		transport.WriteError(c, apperror.Wrap(apperror.KindInternal, "", err))
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, csrfTokenResponse(token))
}

func (h Handler) GetTurnstileConfig(c *gin.Context) {
	transport.WriteProtoJSON(c, http.StatusOK, turnstileConfigResponse(h.turnstile.Enabled, h.turnstile.SiteKey))
}

func (h Handler) GetMCPHTTPConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := h.authenticator.CurrentUser(c); !ok {
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, mcpHTTPConfigResponse(h.mcpHTTPEnabled))
}

func (h Handler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req authv1.LoginReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	ip := clientIP(c)
	input := loginInput(&req, ip, c.Request.UserAgent())
	if err := authsvc.ValidateLoginInput(input); err != nil {
		transport.WriteError(c, err)
		return
	}
	if err := h.service.VerifyCSRFToken(input.CSRFToken); err != nil {
		transport.WriteError(c, err)
		return
	}
	if h.turnstile.Enabled {
		turnstileToken := strings.TrimSpace(req.TurnstileToken)
		if turnstileToken == "" {
			transport.WriteError(c, authsvc.ErrMissingLoginFields)
			return
		}
		if h.turnstileVerifier == nil {
			transport.WriteError(c, apperror.New(apperror.KindUnavailable, "Turnstile verification is unavailable"))
			return
		}
		if err := h.turnstileVerifier.Verify(c.Request.Context(), turnstileToken, ip); err != nil {
			if h.logger != nil {
				h.logger.Warn("turnstile verification failed", "error", err)
			}
			transport.WriteStatusError(c, http.StatusBadRequest, "Invalid verification")
			return
		}
	}
	token, err := h.service.Login(c.Request.Context(), input)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, tokenResponse(token))
}

func (h Handler) Logout(c *gin.Context) {
	var req authv1.LogoutReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) GetMe(c *gin.Context) {
	authenticated, ok := h.authenticator.AuthenticatedUser(c)
	if !ok {
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, userInfoResponse(authenticated.User, authenticated.Roles, authenticated.Permissions))
}

func (h Handler) ChangePassword(c *gin.Context) {
	user, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req authv1.PasswordChangeReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), changePasswordInput(user, &req)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) ListLoginHistory(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "login:read"); !ok {
		return
	}
	page := transport.QueryInt(c.Request.URL.Query().Get("page"), 1)
	perPage := transport.QueryInt(c.Request.URL.Query().Get("per_page"), 10)
	history, err := h.service.ListLoginHistory(c.Request.Context(), page, perPage, c.Request.URL.Query().Get("search"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*authv1.LoginHistoryResp, 0, len(history.Items))
	for _, item := range history.Items {
		items = append(items, loginHistoryResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &authv1.LoginHistoryPaginatedResp{
		Items:   items,
		Total:   transport.ClampInt32(history.Total),
		Page:    transport.ClampInt32(history.Page),
		PerPage: transport.ClampInt32(history.PerPage),
		Pages:   transport.ClampInt32(transport.PageCount(history.Total, history.PerPage)),
	})
}

func (h Handler) ListMCPAccessTokens(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	items, err := h.service.ListMCPAccessTokens(c.Request.Context(), current.Id)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := make([]*authv1.MCPAccessTokenResp, 0, len(items))
	for _, item := range items {
		response = append(response, mcpAccessTokenResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &authv1.MCPAccessTokenListResp{Items: response})
}

func (h Handler) CreateMCPAccessToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req authv1.MCPAccessTokenCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	created, err := h.service.CreateMCPAccessToken(c.Request.Context(), current.Id, authdto.MCPAccessTokenCreateInput{Name: req.Name, ExpiresInDays: req.ExpiresInDays})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, mcpAccessTokenResponse(created))
}

func (h Handler) RevokeMCPAccessToken(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.RevokeMCPAccessToken(c.Request.Context(), current.Id, strings.TrimSpace(c.Param("token_id"))); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) GoogleOAuth(c *gin.Context) {
	login, err := h.google.Begin(c.Query("redirect"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	h.googleSessionCookie(c, login.Session, int(authsvc.GoogleSessionTtl.Seconds()))
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, login.URL)
}

func (h Handler) GoogleCallback(c *gin.Context) {
	session, _ := c.Cookie(googleSessionCookieName)
	h.googleSessionCookie(c, "", -1)
	c.Header("Cache-Control", "no-store")
	var req authv1.GoogleCallbackReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	result, err := h.google.Complete(c.Request.Context(), authdto.GoogleCallbackInput{Code: req.Code, State: req.State, Session: session, IP: clientIP(c), UserAgent: c.Request.UserAgent()})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, &authv1.GoogleCallbackResp{AccessToken: result.Token, TokenType: "bearer", Redirect: result.Redirect})
}

const googleSessionCookieName = "pomelo_orbit_google_session"

func (h Handler) googleSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(googleSessionCookieName, value, maxAge, "/api/auth/google/callback", "", strings.HasPrefix(h.googleConfig.RedirectUri, "https://"), true)
}

func clientIP(c *gin.Context) string {
	if forwarded := strings.TrimSpace(c.GetHeader("X-Forwarded-For")); forwarded != "" {
		for _, part := range strings.Split(forwarded, ",") {
			if candidate := strings.TrimSpace(part); candidate != "" {
				return candidate
			}
		}
	}
	if realIP := strings.TrimSpace(c.GetHeader("X-Real-IP")); realIP != "" {
		return realIP
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(c.Request.RemoteAddr)
	}
	return host
}
