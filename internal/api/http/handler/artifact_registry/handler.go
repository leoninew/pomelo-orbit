package artifactregistryhandler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	artifactregistrysvc "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/usecase"
	artifactregistryv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/artifact_registry"
	pipelinerunv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/pipeline_run"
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
	result, err := h.service.List(c.Request.Context(), current.Id, transport.ProjectId(c), page, perPage, c.Query("search"))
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
		Total:   transport.ClampInt32(result.Total),
		Page:    transport.ClampInt32(result.Page),
		PerPage: transport.ClampInt32(result.PerPage),
		Pages:   transport.ClampInt32(transport.PageCount(result.Total, result.PerPage)),
	})
}

func (h Handler) Get(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.Get(c.Request.Context(), current.Id, transport.ProjectId(c), registryId(c))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, response(item))
}

func (h Handler) ListArtifacts(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	query := c.Request.URL.Query()
	result, err := h.service.ListArtifacts(c.Request.Context(), current.Id, transport.ProjectId(c), registryId(c), artifactregistrydto.ArtifactListInput{
		RepositoryId: query.Get("repository_id"),
		PipelineId:   query.Get("pipeline_id"),
		ImageName:    query.Get("image_name"),
		Search:       query.Get("search"),
		Page:         transport.QueryInt(query.Get("page"), 1),
		PerPage:      transport.QueryInt(query.Get("per_page"), 20),
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	items := make([]*pipelinerunv1.ArtifactResp, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, artifactResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &pipelinerunv1.ArtifactPaginatedResp{
		Items:   items,
		Total:   transport.ClampInt32(result.Total),
		Page:    transport.ClampInt32(result.Page),
		PerPage: transport.ClampInt32(result.PerPage),
		Pages:   transport.ClampInt32(transport.PageCount(result.Total, result.PerPage)),
	})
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
	item, err := h.service.Create(c.Request.Context(), current.Id, transport.ProjectId(c), artifactregistrydto.CreateInput{
		Name:             req.Name,
		Host:             req.Host,
		Namespace:        req.Namespace,
		PushCredentialId: req.PushCredentialId,
		PullCredentialId: req.PullCredentialId,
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
	item, err := h.service.Update(c.Request.Context(), current.Id, transport.ProjectId(c), registryId(c), artifactregistrydto.UpdateInput{
		Name:             req.Name,
		Host:             req.Host,
		Namespace:        req.Namespace,
		PushCredentialId: req.PushCredentialId,
		PullCredentialId: req.PullCredentialId,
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
	if err := h.service.Delete(c.Request.Context(), current.Id, transport.ProjectId(c), registryId(c)); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func registryId(c *gin.Context) string {
	return strings.TrimSpace(c.Param("registry_id"))
}

func response(item model.ArtifactRegistry) *artifactregistryv1.ArtifactRegistryResp {
	return &artifactregistryv1.ArtifactRegistryResp{
		Id:                 item.Id,
		Name:               item.Name,
		Host:               item.Host,
		Namespace:          item.Namespace,
		PushCredentialId:   item.PushCredentialId,
		PushCredentialName: item.PushCredentialName,
		PullCredentialId:   item.PullCredentialId,
		PullCredentialName: item.PullCredentialName,
	}
}

func artifactResponse(item model.RegistryArtifact) *pipelinerunv1.ArtifactResp {
	return &pipelinerunv1.ArtifactResp{
		Id:                    item.Id,
		ProjectId:             item.ProjectId,
		StorageType:           item.StorageType,
		ArtifactRegistryId:    item.ArtifactRegistryId,
		ArtifactRegistryName:  item.ArtifactRegistryName,
		RegistryHost:          item.RegistryHost,
		RegistryNamespace:     item.RegistryNamespace,
		ImageName:             item.ImageName,
		Tag:                   item.Tag,
		ImageRef:              item.ImageRef,
		RemoteDigest:          item.RemoteDigest,
		LocalImageSha256:      item.LocalImageSha256,
		Name:                  item.Name,
		PipelineRunId:         item.PipelineRunId,
		PipelineRunExists:     item.PipelineRunExists,
		RepositoryId:          item.RepositoryId,
		RepositoryName:        item.RepositoryName,
		PipelineId:            item.PipelineId,
		PipelineName:          item.PipelineName,
		PipelineStageId:       item.PipelineStageId,
		StageName:             item.StageName,
		SourceCommitSha:       item.SourceCommitSha,
		ApplicationId:         item.ApplicationId,
		ApplicationName:       item.ApplicationName,
		SourceVersionId:       item.SourceVersionId,
		SourceVersionLabel:    item.SourceVersionLabel,
		GeneratedVersionId:    item.GeneratedVersionId,
		GeneratedVersionLabel: item.GeneratedVersionLabel,
		VersionComponentId:    item.VersionComponentId,
		VersionComponentName:  item.VersionComponentName,
		CreatedAt:             transport.FormatTime(item.CreatedAt),
	}
}
