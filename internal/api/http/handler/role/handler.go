package rolehandler

import (
	"log/slog"
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	rolesvc "github.com/leoninew/pomelo-orbit/internal/application/role/usecase"
	rolev1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/role"
)

type Handler struct {
	service       rolesvc.Service
	authenticator security.Authenticator
}

func New(_ *slog.Logger, service rolesvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}

func (h Handler) ListRoles(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "role:read"); !ok {
		return
	}
	page := transport.QueryInt(c.Query("page"), 1)
	perPage := transport.QueryInt(c.Query("per_page"), 10)
	roles, err := h.service.List(c.Request.Context(), page, perPage, c.Query("search"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*rolev1.RoleResp, 0, len(roles.Items))
	for _, role := range roles.Items {
		items = append(items, roleDetailResponse(role))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &rolev1.RolePaginatedResp{
		Items:   items,
		Total:   clampInt32(roles.Total),
		Page:    clampInt32(roles.Page),
		PerPage: clampInt32(roles.PerPage),
		Pages:   clampInt32(transport.PageCount(roles.Total, roles.PerPage)),
	})
}

func (h Handler) ListPermissions(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "role:read"); !ok {
		return
	}
	permissions, err := h.service.ListPermissions(c.Request.Context())
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*rolev1.PermissionResp, 0, len(permissions))
	for _, permission := range permissions {
		items = append(items, permissionResponse(permission))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &rolev1.PermissionListResp{Items: items})
}

func (h Handler) GetRole(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "role:read"); !ok {
		return
	}
	detail, err := h.service.Detail(c.Request.Context(), roleId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, roleDetailResponse(detail))
}

func (h Handler) CreateRole(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "role:write"); !ok {
		return
	}
	var req rolev1.RoleCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.Create(c.Request.Context(), roleCreateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, roleDetailResponse(detail))
}

func (h Handler) UpdateRole(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "role:write")
	if !ok {
		return
	}
	var req rolev1.RoleUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.UpdateByActor(c.Request.Context(), actor(current), roleId(c), roleUpdateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, roleDetailResponse(detail))
}

func (h Handler) DeleteRole(c *gin.Context) {
	if _, ok := h.authenticator.RequirePermission(c, "role:write"); !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), roleId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func roleId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("role_id"))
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
