package dnshandler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	dnssvc "github.com/leoninew/pomelo-orbit/internal/application/dns/usecase"
	dnsv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/dns"
)

type Handler struct {
	service       dnssvc.Service
	authenticator security.Authenticator
}

func New(service dnssvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}

func (h Handler) GetConfig(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	status, err := h.service.GetConfig(c.Request.Context(), current.Id, transport.ProjectId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, dnsConfigResponse(status))
}

func (h Handler) UpdateConfig(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req dnsv1.DNSConfigUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	status, err := h.service.UpdateToken(c.Request.Context(), current.Id, transport.ProjectId(c), req.ApiToken)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, dnsConfigResponse(status))
}

func (h Handler) ClearConfig(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	status, err := h.service.ClearToken(c.Request.Context(), current.Id, transport.ProjectId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, dnsConfigResponse(status))
}

func (h Handler) ListZones(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	items, err := h.service.ListZones(c.Request.Context(), current.Id, transport.ProjectId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := &dnsv1.ZoneListResp{Items: make([]*dnsv1.ZoneResp, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, &dnsv1.ZoneResp{
			Id:        item.Id,
			Name:      item.Name,
			Status:    item.Status,
			AccountId: item.AccountId,
			UpdatedAt: transport.FormatTime(item.UpdatedAt),
		})
	}
	transport.WriteProtoJSON(c, http.StatusOK, resp)
}

func (h Handler) ListManagedDomains(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	items, err := h.service.ListManagedDomains(c.Request.Context(), current.Id, transport.ProjectId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := &dnsv1.ManagedDomainListResp{Items: make([]*dnsv1.ManagedDomainResp, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, managedDomainResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, resp)
}

func (h Handler) UpdateManagedDomain(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req dnsv1.ManagedDomainUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.Enabled == nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "enabled is required")
		return
	}
	item, err := h.service.SetDomainEnabled(c.Request.Context(), current.Id, transport.ProjectId(c), zoneId(c), *req.Enabled)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, managedDomainResponse(item))
}

func (h Handler) ListRecords(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	page := transport.QueryInt(c.Query("page"), 1)
	perPage := transport.QueryInt(c.Query("per_page"), 20)
	items, err := h.service.ListRecords(c.Request.Context(), current.Id, transport.ProjectId(c), zoneId(c), recordTypes(c.Query("type")), c.Query("search"), page, perPage)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := &dnsv1.RecordPaginatedResp{
		Items:   make([]*dnsv1.RecordResp, 0, len(items.Items)),
		Total:   transport.ClampInt32(items.Total),
		Page:    transport.ClampInt32(items.Page),
		PerPage: transport.ClampInt32(items.PerPage),
		Pages:   transport.ClampInt32(transport.PageCount(items.Total, items.PerPage)),
	}
	for _, item := range items.Items {
		resp.Items = append(resp.Items, recordResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, resp)
}

func (h Handler) CreateRecord(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req dnsv1.RecordCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.Proxied == nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "proxied is required")
		return
	}
	item, err := h.service.CreateRecord(c.Request.Context(), current.Id, transport.ProjectId(c), zoneId(c), dnsdto.CreateRecordInput{
		Name: req.Name,
		Type: req.Type,
		UpdateRecordInput: dnsdto.UpdateRecordInput{
			Content: req.Content,
			TTL:     int(req.Ttl),
			Proxied: *req.Proxied,
		},
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, recordResponse(item))
}

func (h Handler) UpdateRecord(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req dnsv1.RecordUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if req.Proxied == nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "proxied is required")
		return
	}
	item, err := h.service.UpdateRecord(c.Request.Context(), current.Id, transport.ProjectId(c), zoneId(c), recordId(c), dnsdto.UpdateRecordInput{
		Content: req.Content,
		TTL:     int(req.Ttl),
		Proxied: *req.Proxied,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, recordResponse(item))
}

func (h Handler) DeleteRecord(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.DeleteRecord(c.Request.Context(), current.Id, transport.ProjectId(c), zoneId(c), recordId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func zoneId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("zone_id"))
}

func recordId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("record_id"))
}

func recordTypes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		values = append(values, strings.TrimSpace(part))
	}
	return values
}

func dnsConfigResponse(status dnsdto.ConfigStatus) *dnsv1.DNSConfigResp {
	return &dnsv1.DNSConfigResp{
		Provider:         status.Provider,
		Configured:       status.Configured,
		GatewayUsesDns01: status.GatewayUsesDNS01,
		UpdatedAt:        transport.FormatTime(status.UpdatedAt),
		ApiToken:         status.ApiToken,
	}
}

func managedDomainResponse(item dnsdto.ManagedDomain) *dnsv1.ManagedDomainResp {
	return &dnsv1.ManagedDomainResp{
		Id:        item.Id,
		Name:      item.Name,
		Status:    item.Status,
		AccountId: item.AccountId,
		UpdatedAt: transport.FormatTime(item.UpdatedAt),
		Enabled:   item.Enabled,
		Available: item.Available,
	}
}

func recordResponse(item dnsdto.Record) *dnsv1.RecordResp {
	return &dnsv1.RecordResp{
		Id:        item.Id,
		Name:      item.Name,
		Type:      item.Type,
		Content:   item.Content,
		Ttl:       transport.ClampInt32(item.TTL),
		Proxied:   item.Proxied,
		Proxiable: item.Proxiable,
	}
}
