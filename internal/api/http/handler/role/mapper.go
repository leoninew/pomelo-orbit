package rolehandler

import (
	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	roledto "github.com/leoninew/pomelo-orbit/internal/application/role/dto"
	rolev1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/role"
)

func actor(current security.CurrentUserContext) roledto.Actor {
	return roledto.Actor{UserId: current.User.Id, Permissions: current.Permissions}
}

func roleCreateInput(req *rolev1.RoleCreateReq) roledto.SaveInput {
	return roledto.SaveInput{Code: req.Code, Name: req.Name, Description: req.Description, PermissionCodes: req.PermissionCodes}
}

func roleUpdateInput(req *rolev1.RoleUpdateReq) roledto.SaveInput {
	return roledto.SaveInput{Code: req.Code, Name: req.Name, Description: req.Description, PermissionCodes: req.PermissionCodes}
}

func roleDetailResponse(detail roledto.Detail) *rolev1.RoleResp {
	permissionCodes := detail.PermissionCodes
	if permissionCodes == nil {
		permissionCodes = []string{}
	}
	return &rolev1.RoleResp{
		Id:              detail.Role.Id,
		Code:            detail.Role.Code,
		Name:            detail.Role.Name,
		Description:     detail.Role.Description,
		CreatedAt:       transport.FormatTime(detail.Role.CreatedAt),
		UpdatedAt:       transport.FormatTime(detail.Role.UpdatedAt),
		PermissionCodes: permissionCodes,
	}
}

func permissionResponse(permission roledto.Permission) *rolev1.PermissionResp {
	return &rolev1.PermissionResp{
		Id:          permission.Id,
		Code:        permission.Code,
		Name:        permission.Name,
		Description: permission.Description,
	}
}
