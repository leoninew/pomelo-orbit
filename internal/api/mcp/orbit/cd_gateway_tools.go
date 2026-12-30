package orbit

import (
	"context"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerGatewayTools(reg toolRegistry) {
	addReadTool(reg, "orbit_list_gateways", "List Gateway metadata in the selected Project through Orbit.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		gateways, err := c.deps.Gateway.ListGateways(ctx, c.actorUserId(), projectId, 1, 10000, "")
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(gateways.Items))
		for _, gateway := range gateways.Items {
			items = append(items, gatewayOutput(gateway))
		}
		return map[string]any{"gateways": items}, nil
	})

	addWriteTool(reg, "orbit_provision_gateway", "Prepare the selected Project's existing managed Gateway and return its stopped Service. Deploy it explicitly with orbit_deploy.", func(ctx context.Context, _ struct{}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		result, err := c.deps.Gateway.ProvisionGateway(ctx, c.actorUserId(), gatewaydto.ProvisionGatewayInput{ProjectId: projectId})
		if err != nil {
			return nil, err
		}
		return provisionGatewayOutput(result), nil
	})

	addReadTool(reg, "orbit_get_gateway", "Read one Gateway and its Application metadata through Orbit.", func(ctx context.Context, input struct {
		GatewayId string `json:"gateway_id"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		gateway, err := c.deps.Gateway.GatewayForUser(ctx, c.actorUserId(), projectId, input.GatewayId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"gateway": gatewayOutput(gateway)}, nil
	})

	addWriteTool(reg, "orbit_update_gateway", "Update an Orbit-managed Gateway configuration through Orbit.", func(ctx context.Context, input struct {
		GatewayId               string  `json:"gateway_id"`
		Name                    *string `json:"name,omitempty"`
		RestApiUrl              *string `json:"rest_api_url,omitempty"`
		RestApiHostUrl          *string `json:"rest_api_host_url,omitempty"`
		RestReadyTimeoutSeconds *int    `json:"rest_ready_timeout_seconds,omitempty"`
		InternalDomain          *string `json:"internal_domain,omitempty"`
		ExternalDomain          *string `json:"external_domain,omitempty"`
		DefaultEntrypoint       *string `json:"default_entrypoint,omitempty"`
		TLSMode                 *string `json:"tls_mode,omitempty"`
		AcmeProfile             *string `json:"acme_profile,omitempty"`
		AcmeEmail               *string `json:"acme_email,omitempty"`
	}) (map[string]any, error) {
		projectId, _, err := c.requireReadyGateway(ctx)
		if err != nil {
			return nil, err
		}
		if input.Name == nil && input.RestApiUrl == nil && input.RestApiHostUrl == nil && input.RestReadyTimeoutSeconds == nil && input.InternalDomain == nil && input.ExternalDomain == nil && input.DefaultEntrypoint == nil && input.TLSMode == nil && input.AcmeProfile == nil && input.AcmeEmail == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Gateway field must be supplied")
		}
		gateway, err := c.deps.Gateway.UpdateGateway(ctx, c.actorUserId(), projectId, input.GatewayId, gatewaydto.GatewayUpdateInput{Name: input.Name, RestApiUrl: input.RestApiUrl, RestApiHostUrl: input.RestApiHostUrl, RestReadyTimeoutSeconds: input.RestReadyTimeoutSeconds, InternalDomain: input.InternalDomain, ExternalDomain: input.ExternalDomain, DefaultEntrypoint: input.DefaultEntrypoint, TLSMode: input.TLSMode, AcmeProfile: input.AcmeProfile, AcmeEmail: input.AcmeEmail})
		if err != nil {
			return nil, err
		}
		return writeResult("update_gateway", map[string]string{"gateway_id": input.GatewayId, "application_id": input.GatewayId}, map[string]any{"gateway": gatewayOutput(gateway)}), nil
	})
}
