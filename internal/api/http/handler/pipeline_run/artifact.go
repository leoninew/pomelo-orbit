package pipelinerunhandler

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/pipeline_run"
)

func artifactListInputFromQuery(query url.Values) pipelinerundto.ArtifactListInput {
	return pipelinerundto.ArtifactListInput{
		ProjectId:          query.Get("project_id"),
		StorageType:        query.Get("storage_type"),
		ArtifactRegistryId: query.Get("artifact_registry_id"),
		RepositoryId:       query.Get("repository_id"),
		PipelineId:         query.Get("pipeline_id"),
		ImageName:          query.Get("image_name"),
		Search:             query.Get("search"),
		Page:               transport.QueryInt(query.Get("page"), 1),
		PerPage:            transport.QueryInt(query.Get("per_page"), 20),
	}
}

func (h Handler) ListArtifacts(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	items, err := h.service.ListArtifacts(c.Request.Context(), current.Id, artifactListInputFromQuery(c.Request.URL.Query()))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := make([]pipelinerunv1.ArtifactResp, 0, len(items.Items))
	for _, item := range items.Items {
		resp = append(resp, artifactResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &pipelinerunv1.ArtifactPaginatedResp{
		Items:   transport.Ptrs(resp),
		Total:   int32(items.Total),
		Page:    int32(items.Page),
		PerPage: int32(items.PerPage),
		Pages:   int32(transport.PageCount(items.Total, items.PerPage)),
	})
}

func (h Handler) GetArtifact(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.ArtifactForUser(c.Request.Context(), current.Id, c.Request.URL.Query().Get("project_id"), c.Param("artifact_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := artifactResponse(item)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}
