package userhandler

import (
	"log/slog"
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	userdto "github.com/leoninew/pomelo-orbit/internal/application/user/dto"
	usersvc "github.com/leoninew/pomelo-orbit/internal/application/user/usecase"
	userv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/user"
)

type Handler struct {
	service       usersvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service usersvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}

func (h Handler) ListUsers(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "user:read"); !ok {
		return
	}
	page := transport.QueryInt(c.Request.URL.Query().Get("page"), 1)
	perPage := transport.QueryInt(c.Request.URL.Query().Get("per_page"), 10)
	users, err := h.service.List(c.Request.Context(), page, perPage, c.Request.URL.Query().Get("search"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*userv1.UserListResp, 0, len(users.Items))
	for _, user := range users.Items {
		items = append(items, userListResponse(user))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &userv1.UserPaginatedResp{
		Items:   items,
		Total:   clampInt32(users.Total),
		Page:    clampInt32(users.Page),
		PerPage: clampInt32(users.PerPage),
		Pages:   clampInt32(transport.PageCount(users.Total, users.PerPage)),
	})
}

func (h Handler) CreateUser(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "user:write"); !ok {
		return
	}
	var req userv1.UserCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	user, err := h.service.Create(c.Request.Context(), userCreateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, userDetailResponse(userdto.Detail{User: user}))
}

func (h Handler) GetUser(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "user:read"); !ok {
		return
	}
	detail, err := h.service.Detail(c.Request.Context(), userId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, userDetailResponse(detail))
}

func (h Handler) UpdateUser(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "user:write")
	if !ok {
		return
	}
	var req userv1.UserUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.UpdateByActor(c.Request.Context(), actor(current), userId(c), userUpdateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, userDetailResponse(detail))
}

func (h Handler) UpdateUserRoles(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "user:write")
	if !ok {
		return
	}
	var req userv1.UserRoleUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.SetRoles(c.Request.Context(), actor(current), userId(c), req.RoleIds)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, userDetailResponse(detail))
}

func (h Handler) DisableUser(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "user:write")
	if !ok {
		return
	}
	var req userv1.UserDisableReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := h.service.SetStatusByActor(c.Request.Context(), actor(current), userId(c), "disabled"); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) EnableUser(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "user:write")
	if !ok {
		return
	}
	var req userv1.UserEnableReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := h.service.SetStatusByActor(c.Request.Context(), actor(current), userId(c), "enabled"); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) DeleteUser(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "user:write")
	if !ok {
		return
	}
	if err := h.service.DeleteByActor(c.Request.Context(), actor(current), userId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func userId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("user_id"))
}

func clampInt32(value int) int32 {
	if value < 0 {
		return 0
	}
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(value)
}
