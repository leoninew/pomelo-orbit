package routehandler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/requestid"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routev1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/route"
)

func (h Handler) ListRoutes(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	page := transport.QueryInt(c.Request.URL.Query().Get("page"), 1)
	perPage := transport.QueryInt(c.Request.URL.Query().Get("per_page"), 10)
	items, err := h.service.ListRoutes(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), page, perPage, c.Request.URL.Query().Get("search"), c.Request.URL.Query().Get("status"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := routeResponses(items.Items)
	transport.WriteProtoJSON(c, http.StatusOK, &routev1.RoutePaginatedResp{Items: transport.Ptrs(resp), Total: int32(items.Total), Page: int32(items.Page), PerPage: int32(items.PerPage), Pages: int32(transport.PageCount(items.Total, items.PerPage))})
}

func (h Handler) CreateRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	route, err := h.service.CreateRoute(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), routeCreateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := routeResponse(route)
	transport.WriteProtoJSON(c, http.StatusCreated, &resp)
}

func (h Handler) GetRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	route, err := h.service.RouteForUser(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("route_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := routeResponse(route)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}

func (h Handler) UpdateRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	route, err := h.service.UpdateRoute(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("route_id"), routeUpdateInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := routeResponse(route)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}

func (h Handler) DeleteRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.DeleteRoute(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("route_id")); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) EnableRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteEnableReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if _, err := h.service.EnableRoute(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("route_id")); err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, &routev1.RouteEnableResp{Message: "Route enabled successfully"})
}

func (h Handler) DisableRoute(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteDisableReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if _, err := h.service.DisableRoute(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("route_id")); err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, &routev1.RouteDisableResp{Message: "Route disabled successfully"})
}

func (h Handler) CheckRouteStatus(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	result, err := h.service.CheckRouteStatus(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := routeStatusCheckResponse(result)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}

func (h Handler) PreviewRouteSync(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteSyncPreviewReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	preview, err := h.service.PreviewRouteSync(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), routedto.RouteSyncPreviewInput{
		RouteId:         req.RouteId,
		OrphanRouteName: req.OrphanRouteName,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := routeSyncPreviewResponse(preview)
	transport.WriteProtoJSON(c, http.StatusOK, &response)
}

func (h Handler) ConfirmRouteSync(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req routev1.RouteSyncConfirmReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	result, err := h.service.ConfirmRouteSync(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), routedto.RouteSyncConfirmInput{
		RouteId:         req.RouteId,
		BusinessHash:    req.BusinessHash,
		PublicationHash: req.PublicationHash,
		ForceOverwrite:  req.ForceOverwrite,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := routeSyncConfirmResponse(result)
	response.RequestId = requestid.FromGinContext(c)
	transport.WriteProtoJSON(c, http.StatusOK, &response)
}

func (h Handler) GetTraefikRouteConfig(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	config, err := h.service.TraefikRouteConfig(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := traefikConfigResponse(config)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}

func (h Handler) ListTraefikRoutes(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	items, err := h.service.ListTraefikRoutes(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := traefikRouteListResponse(items)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}
