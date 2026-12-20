package repositoryhandler

import (
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	commonv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/common"
)

func variableDeclarationRequestMaps(items []*commonv1.VariableDeclarationReq) []map[string]any {
	resp := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		resp = append(resp, variableDeclarationRequestMap(item))
	}
	return resp
}

func variableDeclarationRequestMap(item *commonv1.VariableDeclarationReq) map[string]any {
	return map[string]any{
		"name":        item.Name,
		"description": item.Description,
		"default":     transport.NativeValue(item.Default),
		"value":       transport.NativeValue(item.Value),
		"secret":      item.Secret,
	}
}
