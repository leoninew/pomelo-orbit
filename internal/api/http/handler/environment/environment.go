package environmenthandler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/environment"
)

func (h Handler) GetProjectEnvironment(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.EnvironmentForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func (h Handler) UpdateProjectEnvironment(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req environmentv1.ProjectEnvironmentUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.service.UpdateEnvironmentForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), environmentdto.UpdateEnvironmentInput{
		Platform:      req.Platform,
		WorkspaceRoot: req.WorkspaceRoot,
	})
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func (h Handler) CreateEnvironmentAccess(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req environmentv1.EnvironmentAccessCreateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.service.CreateAccessForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), createAccessInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusCreated, EnvironmentResponse(item))
}

func (h Handler) UpdateEnvironmentAccess(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	var req environmentv1.EnvironmentAccessUpdateReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.service.UpdateAccessForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), strings.TrimSpace(c.Param("access_id")), updateAccessInput(&req))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func (h Handler) DeleteEnvironmentAccess(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.DeleteAccessForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), strings.TrimSpace(c.Param("access_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func (h Handler) ActivateEnvironmentAccess(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.ActivateAccessForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), strings.TrimSpace(c.Param("access_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func (h Handler) PrepareEnvironmentAccessSSHCommand(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	command, err := h.service.PrepareSSHAccessForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), strings.TrimSpace(c.Param("access_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, &environmentv1.EnvironmentAccessSSHCommandResp{
		Environment:  EnvironmentResponse(command.Environment),
		Access:       AccessResponse(command.Access),
		PublicKey:    command.PublicKey,
		KeyCreatedAt: transport.FormatTime(command.KeyCreatedAt),
		SourceHost:   command.SourceHost,
	})
}

func (h Handler) ProbeEnvironmentAccess(c *gin.Context) {
	current, ok := h.authenticator.CurrentUser(c)
	if !ok {
		return
	}
	item, err := h.service.ProbeForUser(c.Request.Context(), current.Id, strings.TrimSpace(c.Query("project_id")), strings.TrimSpace(c.Param("access_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	transport.WriteProtoJSON(c, http.StatusOK, EnvironmentResponse(item))
}

func createAccessInput(req *environmentv1.EnvironmentAccessCreateReq) environmentdto.CreateAccessInput {
	input := environmentdto.CreateAccessInput{
		Name:       req.Name,
		TargetType: req.TargetType,
		Activate:   req.Activate,
	}
	if req.Ssh != nil {
		input.SSH = sshAccessInput(req.Ssh)
	}
	return input
}

func updateAccessInput(req *environmentv1.EnvironmentAccessUpdateReq) environmentdto.UpdateAccessInput {
	input := environmentdto.UpdateAccessInput{
		Name:       req.Name,
		BindToNode: req.BindToNode,
	}
	if req.Ssh != nil {
		input.SSH = sshAccessInput(req.Ssh)
	}
	return input
}

func sshAccessInput(req *environmentv1.EnvironmentSSHAccessReq) *environmentdto.SSHAccessInput {
	return &environmentdto.SSHAccessInput{
		Host:               req.Host,
		Port:               int(req.Port),
		Username:           req.Username,
		HostIdentityPolicy: req.HostIdentityPolicy,
	}
}

func EnvironmentResponse(item environmentdto.View) *environmentv1.EnvironmentResp {
	accesses := make([]*environmentv1.EnvironmentAccessResp, 0, len(item.Accesses))
	for _, access := range item.Accesses {
		accesses = append(accesses, AccessResponse(access))
	}
	return &environmentv1.EnvironmentResp{
		Id:                   item.Id,
		ProjectId:            item.ProjectId,
		Code:                 item.Code,
		Platform:             item.Platform,
		WorkspaceRoot:        item.WorkspaceRoot,
		TargetRevision:       item.TargetRevision,
		GatewayApplicationId: item.GatewayApplicationId,
		CurrentNodeId:        item.CurrentNodeId,
		LocalDisplay: &environmentv1.EnvironmentLocalDisplayResp{
			NodeId:   item.LocalDisplay.NodeId,
			Platform: item.LocalDisplay.Platform,
			Host:     item.LocalDisplay.Host,
			Username: item.LocalDisplay.Username,
		},
		ActiveAccessId: item.ActiveAccessId,
		Accesses:       accesses,
		CreatedAt:      transport.FormatTime(item.CreatedAt),
		UpdatedAt:      transport.FormatTime(item.UpdatedAt),
	}
}

func AccessResponse(access environmentdto.AccessView) *environmentv1.EnvironmentAccessResp {
	resp := &environmentv1.EnvironmentAccessResp{
		Id:                  access.Id,
		EnvironmentId:       access.EnvironmentId,
		Name:                access.Name,
		TargetType:          access.TargetType,
		LocalNodeId:         access.LocalNodeId,
		TargetMayBeShared:   access.TargetMayBeShared,
		IsActiveOnNode:      access.IsActiveOnNode,
		CanActivateOnNode:   access.CanActivateOnNode,
		NeedsLocalClaim:     access.NeedsLocalClaim,
		Revision:            access.Revision,
		LastProbeRevision:   access.LastProbeRevision,
		LastProbeStatus:     access.LastProbeStatus,
		LastProbeAt:         transport.FormatOptionalTime(access.LastProbeAt),
		LastProbeDiagnostic: access.LastProbeDiagnostic,
		CreatedAt:           transport.FormatTime(access.CreatedAt),
		UpdatedAt:           transport.FormatTime(access.UpdatedAt),
	}
	if access.SSH != nil {
		resp.Ssh = &environmentv1.EnvironmentSSHAccessResp{
			Host:               access.SSH.Host,
			Port:               int32(access.SSH.Port),
			Username:           access.SSH.Username,
			HasCredential:      access.SSH.HasCredential,
			HostKeyFingerprint: access.SSH.HostKeyFingerprint,
			HostIdentityPolicy: access.SSH.HostIdentityPolicy,
		}
	}
	return resp
}
