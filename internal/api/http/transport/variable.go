package transport

import (
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	commonv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/common"
)

func VariableResponses(items []variableview.View) []*commonv1.VariableResp {
	result := make([]*commonv1.VariableResp, 0, len(items))
	for _, item := range items {
		var binding *commonv1.VariableStageBindingResp
		if item.StageBinding != nil {
			binding = &commonv1.VariableStageBindingResp{
				StageId:   item.StageBinding.StageId,
				StageName: item.StageBinding.StageName,
			}
		}
		result = append(result, &commonv1.VariableResp{
			Name:                  item.Name,
			Kind:                  string(item.Kind),
			Scope:                 item.Scope,
			StageBinding:          binding,
			Configuration:         VariableConfigurationResponse(item.Configuration),
			GlobalConfiguration:   VariableConfigurationResponse(item.GlobalConfiguration),
			StageOverride:         VariableConfigurationResponse(item.StageOverride),
			TemplateConfiguration: VariableConfigurationResponse(item.TemplateConfiguration),
			Editable:              item.Editable,
		})
	}
	return result
}

func VariableConfigurationResponse(item *variableview.Configuration) *commonv1.VariableConfigurationResp {
	if item == nil {
		return nil
	}
	return &commonv1.VariableConfigurationResp{
		Description: item.Description,
		Default:     ProtoValue(item.Default),
		Value:       ProtoValue(item.Value),
		Secret:      item.Secret,
		Editable:    item.Editable,
	}
}
