package pipelinerunhandler

import (
	"net/http"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"

	"github.com/gin-gonic/gin"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/pipeline_run"
)

func (h Handler) TriggerPipeline(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req pipelinerunv1.PipelineRunTriggerReq
	if transport.DecodeJSON(c, &req) != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.TriggerPipeline(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("pipeline_id"), req.RepositoryRef)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := pipelineRunResponse(detail)
	transport.WriteProtoJSON(c, http.StatusCreated, response)
}
func (h Handler) ListPipelineRuns(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	page, perPage := transport.QueryInt(c.Query("page"), 1), transport.QueryInt(c.Query("per_page"), 20)
	items, err := h.service.ListPipelineRuns(c.Request.Context(), current.Id, pipelinerundto.PipelineRunListInput{
		ProjectId:    c.Query("project_id"),
		RepositoryId: c.Query("repository_id"),
		PipelineId:   c.Query("pipeline_id"),
		DateFrom:     c.Query("date_from"),
		DateTo:       c.Query("date_to"),
		Search:       c.Query("search"),
		Page:         page,
		PerPage:      perPage,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := make([]*pipelinerunv1.PipelineRunResp, 0, len(items.Items))
	for _, item := range items.Items {
		response = append(response, pipelineRunResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &pipelinerunv1.PipelineRunPaginatedResp{Items: response, Total: int32(items.Total), Page: int32(items.Page), PerPage: int32(items.PerPage), Pages: int32(transport.PageCount(items.Total, items.PerPage))})
}
func (h Handler) GetPipelineRun(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	detail, err := h.service.PipelineRunForUser(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("run_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := pipelineRunResponse(detail)
	transport.WriteProtoJSON(c, http.StatusOK, response)
}
func (h Handler) DeletePipelineRun(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if err := h.service.DeletePipelineRun(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("run_id")); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h Handler) ListPipelineRunOutputs(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	result, err := h.service.ListPipelineRunOutputs(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("run_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	outputs := make([]*pipelinerunv1.PipelineRunOutputResp, 0, len(result.Outputs))
	for _, item := range result.Outputs {
		outputs = append(outputs, pipelineRunOutputResponse(item))
	}
	artifacts := make([]*pipelinerunv1.ArtifactResp, 0, len(result.Artifacts))
	for _, item := range result.Artifacts {
		artifacts = append(artifacts, artifactResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &pipelinerunv1.PipelineRunOutputsResp{
		Outputs:   outputs,
		Artifacts: artifacts,
	})
}
func (h Handler) CancelPipelineRun(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req pipelinerunv1.PipelineRunCancelReq
	if transport.DecodeJSON(c, &req) != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.CancelPipelineRun(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("run_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := pipelineRunResponse(detail)
	transport.WriteProtoJSON(c, http.StatusOK, response)
}
func (h Handler) RetryPipelineRun(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req pipelinerunv1.PipelineRunRetryReq
	if transport.DecodeJSON(c, &req) != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	detail, err := h.service.RetryPipelineRun(c.Request.Context(), current.Id, c.Query("project_id"), c.Param("run_id"))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	response := pipelineRunResponse(detail)
	transport.WriteProtoJSON(c, http.StatusCreated, response)
}
