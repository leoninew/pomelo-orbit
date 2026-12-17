package credentialhandler

import (
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	credentialdto "github.com/leoninew/pomelo-orbit/internal/application/credential/dto"
	credentialv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/credential"
)

func (h Handler) ListCredentials(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	page := transport.QueryInt(c.Query("page"), 1)
	perPage := transport.QueryInt(c.Query("per_page"), 20)
	items, err := h.service.ListCredentials(c.Request.Context(), current.Id, projectId(c), page, perPage, c.Query("search"), strings.TrimSpace(c.Query("type")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := make([]*credentialv1.CredentialResp, 0, len(items.Items))
	for _, item := range items.Items {
		resp = append(resp, credentialResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &credentialv1.CredentialPaginatedResp{
		Items:   resp,
		Total:   clampInt32(items.Total),
		Page:    clampInt32(items.Page),
		PerPage: clampInt32(items.PerPage),
		Pages:   clampInt32(transport.PageCount(items.Total, items.PerPage)),
	})
}

func (h Handler) CreateCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req credentialv1.CredentialCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	created, err := h.service.CreateCredential(c.Request.Context(), current.Id, credentialdto.CredentialCreateInput{
		ProjectId: projectId(c),
		Name:      req.Name,
		Type:      req.Type,
		Subtype:   req.Subtype,
		Data:      req.Data,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, credentialResponse(created))
}

func (h Handler) ImportCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req credentialv1.CredentialImportReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	created, err := h.service.ImportCredential(c.Request.Context(), current.Id, credentialdto.CredentialImportInput{
		ProjectId: projectId(c),
		Version:   req.Version,
		Name:      req.Name,
		Type:      req.Type,
		Subtype:   req.Subtype,
		Data:      req.Data,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, credentialResponse(created))
}

func (h Handler) GetCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	credential, err := h.service.CredentialDetailForUser(c.Request.Context(), current.Id, projectId(c), credentialId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, credentialDetailResponse(credential))
}

func (h Handler) UpdateCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req credentialv1.CredentialUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	updated, err := h.service.UpdateCredential(c.Request.Context(), current.Id, projectId(c), credentialId(c), credentialdto.CredentialUpdateInput{
		Name: req.Name,
		Data: req.Data,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, credentialResponse(updated))
}

func (h Handler) DeleteCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.DeleteCredential(c.Request.Context(), current.Id, projectId(c), credentialId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Handler) ExportCredential(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	exported, err := h.service.ExportCredential(c.Request.Context(), current.Id, projectId(c), credentialId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, &credentialv1.CredentialExportResp{
		Version: exported.Version,
		Name:    exported.Name,
		Type:    exported.Type,
		Subtype: exported.Subtype,
		Data:    exported.Data,
	})
}

func projectId(c *gin.Context) string {
	return strings.TrimSpace(c.Query("project_id"))
}

func credentialId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("credential_id"))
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
