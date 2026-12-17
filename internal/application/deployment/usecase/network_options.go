package deploymentsvc

import (
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func setPlanJoinTraefikNetwork(plan *model.EffectiveServicePlan, requested *bool) {
	join := requested == nil || *requested
	if isGatewayCarrier(*plan) {
		join = true
	}
	plan.JoinTraefikNetwork = &join
}

func deploymentJoinTraefikNetwork(plan model.EffectiveServicePlan) *bool {
	join := plan.JoinsTraefikNetwork()
	return &join
}
