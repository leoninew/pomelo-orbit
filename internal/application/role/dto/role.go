package dto

import "github.com/leoninew/pomelo-orbit/internal/model"

type Actor struct {
	UserId      string
	Permissions []string
}

type SaveInput struct {
	Code            string
	Name            string
	Description     *string
	PermissionCodes []string
}

type Detail struct {
	Role            model.Role
	PermissionCodes []string
}

type Permission struct {
	Id          string
	Code        string
	Name        string
	Description *string
}
