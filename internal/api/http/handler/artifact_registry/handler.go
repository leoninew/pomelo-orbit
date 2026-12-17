package artifactregistryhandler

import (
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	artifactregistrysvc "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/usecase"
	artifactregistryv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/artifact_registry"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type Handler struct {
	service       artifactregistrysvc.Service
	authenticator security.Authenticator
}

func New(service artifactregistrysvc.Service, authenticator security.Authenticator) Handler {
	return Handler{service: service, authenticator: authenticator}
}

func (h Handler) List(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	page, perPage := transport.QueryInt(c.Query("page"), 1), transport.QueryInt(c.Query("per_page"), 20)
	result, err := h.service.List(c.Request.Context(), current.Id, projectId(c), page, perPage, c.Query("search"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*artifactregistryv1.ArtifactRegistryResp, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, response(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &artifactregistryv1.ArtifactRegistryPaginatedResp{
		Items:   items,
		Total:   clampInt32(result.Total),
		Page:    clampInt32(result.Page),
		PerPage: clampInt32(result.PerPage),
		Pages:   clampInt32(transport.PageCount(result.Total, result.PerPage)),
	})
}

func (h Handler) Get(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.Get(c.Request.Context(), current.Id, projectId(c), registryId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, response(item))
}

func (h Handler) Create(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req artifactregistryv1.ArtifactRegistryCreateReq
	if transport.DecodeJSON(c, &req) != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.service.Create(c.Request.Context(), current.Id, projectId(c), artifactregistrydto.CreateInput{
		Name: req.Name, Host: req.Host, Namespace: req.Namespace, CredentialId: req.CredentialId,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, response(item))
}

func (h Handler) Update(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req artifactregistryv1.ArtifactRegistryUpdateReq
	if transport.DecodeJSON(c, &req) != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.service.Update(c.Request.Context(), current.Id, projectId(c), registryId(c), artifactregistrydto.UpdateInput{
		Name: req.Name, Host: req.Host, Namespace: req.Namespace, CredentialId: req.CredentialId,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, response(item))
}

func (h Handler) Delete(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), current.Id, projectId(c), registryId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func projectId(c *gin.Context) string {
	return strings.TrimSpace(c.Query("project_id"))
}

func registryId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("registry_id"))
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

func response(item model.ArtifactRegistry) *artifactregistryv1.ArtifactRegistryResp {
	return &artifactregistryv1.ArtifactRegistryResp{
		Id: item.Id, Name: item.Name, Host: item.Host, Namespace: item.Namespace,
		CredentialId: item.CredentialId, CredentialName: item.CredentialName,
	}
}
