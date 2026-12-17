package projecthandler

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/requestid"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	handoverdto "github.com/leoninew/pomelo-orbit/internal/application/project_handover/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

var maxHandoverDocumentBytes int64 = 64 << 20

func (h Handler) ExportHandover(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if h.handover == nil {
		transport.WriteError(c, apperror.New(apperror.KindInternal, "Project handover service is not configured"))
		return
	}
	projectId := strings.TrimSpace(c.Param("project_id"))
	project, document, err := h.handover.ExportDocument(c.Request.Context(), current.Id, projectId)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Header("Content-Type", "application/vnd.pomelo-orbit.project-handover+json")
	c.Header("Content-Disposition", "attachment; filename="+strconv.Quote(project.Code+".orbit-project-handover.json"))
	c.Data(http.StatusOK, "application/vnd.pomelo-orbit.project-handover+json", document)
}

func (h Handler) ImportHandover(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	if h.handover == nil {
		transport.WriteError(c, apperror.New(apperror.KindInternal, "Project handover service is not configured"))
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxHandoverDocumentBytes)
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writePayloadTooLarge(c)
			return
		}
		transport.WriteStatusError(c, http.StatusBadRequest, "handover file is required")
		return
	}
	defer func() { _ = file.Close() }()
	targetProjectId := strings.TrimSpace(c.Param("project_id"))
	mode := handoverdto.ImportMode(strings.TrimSpace(c.PostForm("mode")))
	if targetProjectId == "" && mode == handoverdto.ImportModeReplace {
		transport.WriteError(c, apperror.New(apperror.KindValidation, "Replace import mode requires a target project"))
		return
	}
	if targetProjectId != "" && mode == handoverdto.ImportModeNew {
		transport.WriteError(c, apperror.New(apperror.KindValidation, "New import mode must not target an existing project"))
		return
	}
	document, err := io.ReadAll(io.LimitReader(file, maxHandoverDocumentBytes+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writePayloadTooLarge(c)
			return
		}
		transport.WriteStatusError(c, http.StatusBadRequest, "failed to read handover file")
		return
	}
	if int64(len(document)) > maxHandoverDocumentBytes {
		writePayloadTooLarge(c)
		return
	}
	project, err := h.handover.ImportDocument(
		c.Request.Context(),
		current.Id,
		handoverdto.ImportInput{
			Mode:                mode,
			Name:                c.PostForm("name"),
			Code:                c.PostForm("code"),
			TargetProjectId:     targetProjectId,
			DecryptionKey:       c.PostForm("decryption_key"),
			OverrideEnvironment: c.PostForm("override_environment") == "true",
		},
		document,
	)
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	resp := projectResponse(project)
	transport.WriteProtoJSON(c, http.StatusOK, &resp)
}

func writePayloadTooLarge(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, transport.ErrorResp{
		Code:      "payload_too_large",
		Error:     "handover file is too large",
		RequestId: requestid.FromGinContext(c),
	})
}
