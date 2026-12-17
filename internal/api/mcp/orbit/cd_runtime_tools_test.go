package orbit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestDeploymentOutputSanitizesOptionsJSON(t *testing.T) {
	join := true
	rawBytes, err := json.Marshal(deploymentdto.DeployOptionsJSON{
		ForceRecreate:      true,
		PullPolicy:         "always",
		JoinTraefikNetwork: &join,
		GatewayConfig: &model.GatewayConfig{
			InternalDomain: "internal.test",
			ExternalDomain: "example.com",
			DNSApiToken:    "cf-super-secret-token",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)
	out := deploymentOutput(model.Deployment{Id: "dep-1", OptionsJSON: &raw})
	encoded, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "cf-super-secret-token") {
		t.Fatalf("deploymentOutput leaked DNSApiToken: %s", encoded)
	}
	sanitizedPtr, ok := out["options_json"].(*string)
	if !ok || sanitizedPtr == nil {
		t.Fatalf("options_json = %#v, want *string", out["options_json"])
	}
	var parsed deploymentdto.DeployOptionsJSON
	if err := json.Unmarshal([]byte(*sanitizedPtr), &parsed); err != nil {
		t.Fatalf("unmarshal sanitized options_json: %v", err)
	}
	if !parsed.ForceRecreate || parsed.PullPolicy != "always" || parsed.GatewayConfig == nil || parsed.GatewayConfig.InternalDomain != "internal.test" || parsed.GatewayConfig.DNSApiToken != "" {
		t.Fatalf("unexpected sanitized options: %+v", parsed)
	}

	corrupt := `{"gateway_config":{"DNSApiToken":"cf-corrupt-secret"`
	corruptOut := deploymentOutput(model.Deployment{Id: "dep-2", OptionsJSON: &corrupt})
	corruptPtr, ok := corruptOut["options_json"].(*string)
	if !ok || corruptPtr == nil || *corruptPtr != "" {
		t.Fatalf("corrupt options_json = %#v, want empty string", corruptOut["options_json"])
	}

	nilOut := deploymentOutput(model.Deployment{Id: "dep-3"})
	if nilPtr, ok := nilOut["options_json"].(*string); !ok || nilPtr != nil {
		t.Fatalf("nil options_json = %#v, want nil *string", nilOut["options_json"])
	}
}

func TestVerifyDeploymentRedactsSecretsAndPreservesSummary(t *testing.T) {
	rawOpts := `{"force_recreate":true,"gateway_config":{"InternalDomain":"internal.test","DNSApiToken":"cf-opt-secret"}}`
	dep := model.Deployment{Id: "dep-1", Status: "ran_to_completion", OptionsJSON: &rawOpts}
	type structuredPreview struct {
		ComposeYAML string            `json:"compose_yaml"`
		Files       map[string]string `json:"files"`
	}
	for _, tc := range []struct {
		name      string
		depValue  any
		wantToken bool
	}{
		{"value model.Deployment", dep, false},
		{"pointer *model.Deployment", &dep, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &runtimeAndDeploymentRecorder{
				verifyResult: deploymentdto.DeploymentVerificationResult{
					Conclusion:  "consistent",
					Differences: []string{},
					Summary:     map[string]any{"containers_running": 1},
					Evidence: map[string]any{
						"deployment":      tc.depValue,
						"preview_compose": "environment:\n  CF_DNS_API_TOKEN: \"cf-compose-secret\"\n  OTHER: ok\n",
						"structured_preview": structuredPreview{
							ComposeYAML: "environment:\n  CF_DNS_API_TOKEN: \"cf-struct-yaml-secret\"\n",
							Files:       map[string]string{"traefik.env": "CF_DNS_API_TOKEN=cf-struct-file-secret"},
						},
						"gateway_config": model.GatewayConfig{
							InternalDomain: "internal.test",
							DNSApiToken:    "cf-struct-gateway-secret",
						},
						"service_env": []model.ServiceEnv{
							{Key: "CF_DNS_API_TOKEN", Value: "cf-service-env-secret"},
							{Key: "APP_ENV", Value: "prod"},
						},
						"compose_config": "environment:\n  - CF_DNS_API_TOKEN=cf-config-secret\n",
						"inspections": map[string]any{
							"cid-1": map[string]any{
								"Config": map[string]any{
									"Env": []any{"CF_DNS_API_TOKEN=cf-inspect-secret", "APP_ENV=prod"},
								},
								"ExtraEnv":         []string{"CF_DNS_API_TOKEN=cf-slice-secret"},
								"CF_DNS_API_TOKEN": "cf-map-secret",
							},
						},
					},
				},
			}
			session := connectInMemory(t, newScopedServer(t, Dependencies{Deployment: rec, Gateway: missingGatewayService{}}))

			summaryOut := callToolOutput(t, session, "orbit_verify_deployment", map[string]any{"application_id": "app-1", "deployment_id": "dep-1"})
			if summaryOut["conclusion"] != "consistent" || summaryOut["containers_running"] != float64(1) {
				t.Fatalf("summary output = %#v", summaryOut)
			}
			if _, hasEvidence := summaryOut["evidence"]; hasEvidence {
				t.Fatalf("detail=false must not include evidence: %#v", summaryOut)
			}

			detailOut := callToolOutput(t, session, "orbit_verify_deployment", map[string]any{"application_id": "app-1", "deployment_id": "dep-1", "detail": true})
			encoded, err := json.Marshal(detailOut)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{
				"cf-opt-secret",
				"cf-compose-secret",
				"cf-struct-yaml-secret",
				"cf-struct-file-secret",
				"cf-struct-gateway-secret",
				"cf-service-env-secret",
				"cf-config-secret",
				"cf-inspect-secret",
				"cf-slice-secret",
				"cf-map-secret",
			} {
				if strings.Contains(string(encoded), secret) {
					t.Fatalf("orbit_verify_deployment detail=true leaked secret %q: %s", secret, encoded)
				}
			}
			evidence := detailOut["evidence"].(map[string]any)
			depOut, ok := evidence["deployment"].(map[string]any)
			if !ok || depOut["id"] != "dep-1" {
				t.Fatalf("evidence.deployment was not mapped via deploymentOutput: %#v", evidence["deployment"])
			}
			if !strings.Contains(evidence["preview_compose"].(string), "CF_DNS_API_TOKEN: [REDACTED]") {
				t.Fatalf("preview_compose not redacted: %q", evidence["preview_compose"])
			}
			if !strings.Contains(evidence["compose_config"].(string), "CF_DNS_API_TOKEN=[REDACTED]") {
				t.Fatalf("compose_config not redacted: %q", evidence["compose_config"])
			}
		})
	}
}

func TestRuntimeAndDeploymentToolsContract(t *testing.T) {
	rec := &runtimeAndDeploymentRecorder{
		target: deploymentdto.RuntimeTarget{
			ProjectId:        "project-1",
			ApplicationId:    "app-1",
			ServiceId:        "svc-1",
			ServiceCode:      "api",
			WorkingDirectory: "/srv/orbit/api",
			ComposeProject:   "orbit-api",
		},
	}
	session := connectInMemory(t, newScopedServer(t, Dependencies{Deployment: rec, Gateway: missingGatewayService{}}))

	doctor := callToolOutput(t, session, "orbit_runtime_doctor", map[string]any{"service_id": "svc-1"})
	if doctor["docker"] != "ok" || doctor["project_id"] != "project-1" {
		t.Fatalf("doctor = %#v", doctor)
	}

	cfg := callToolOutput(t, session, "orbit_runtime_compose_config", map[string]any{"service_id": "svc-1"})
	if cfg["config"] != "services:\n  api: {}\n" {
		t.Fatalf("compose_config = %#v", cfg)
	}

	psConcise := callToolOutput(t, session, "orbit_runtime_compose_ps", map[string]any{"service_id": "svc-1"})
	if _, hasRaw := psConcise["raw"]; hasRaw {
		t.Fatalf("compose_ps detail=false must omit raw: %#v", psConcise)
	}
	psDetail := callToolOutput(t, session, "orbit_runtime_compose_ps", map[string]any{"service_id": "svc-1", "detail": true})
	if psDetail["raw"] == nil || len(psDetail["containers"].([]any)) != 1 {
		t.Fatalf("compose_ps detail=true = %#v", psDetail)
	}

	logs := callToolOutput(t, session, "orbit_runtime_compose_logs", map[string]any{"service_id": "svc-1"})
	if rec.composeLogsTail != 200 || logs["logs"] != "line-1" {
		t.Fatalf("compose_logs tail=%d out=%#v", rec.composeLogsTail, logs)
	}

	inspect := callToolOutput(t, session, "orbit_runtime_container_inspect", map[string]any{"service_id": "svc-1", "container_id": "cid-1"})
	if inspect["inspect"].(map[string]any)["id"] != "cid-1" {
		t.Fatalf("container_inspect = %#v", inspect)
	}

	netInspect := callToolOutput(t, session, "orbit_runtime_network_inspect", map[string]any{"service_id": "svc-1", "network_name": "orbit-net"})
	if netInspect["inspect"].(map[string]any)["network"] != "orbit-net" {
		t.Fatalf("network_inspect = %#v", netInspect)
	}

	probe := callToolOutput(t, session, "orbit_runtime_http_probe", map[string]any{"service_id": "svc-1", "component_name": "api", "port": 8080})
	if rec.probePath != "/" || probe["output"] != "200 OK" {
		t.Fatalf("http_probe path=%q out=%#v", rec.probePath, probe)
	}

	waitDefault := callToolOutput(t, session, "orbit_wait_deployment", map[string]any{"deployment_id": "dep-1"})
	if rec.waitTimeout != nil || waitDefault["status"] != "ran_to_completion" {
		t.Fatalf("wait default timeout=%v out=%#v", rec.waitTimeout, waitDefault)
	}
	waitCustom := callToolOutput(t, session, "orbit_wait_deployment", map[string]any{"deployment_id": "dep-1", "timeout_seconds": 45})
	if rec.waitTimeout == nil || *rec.waitTimeout != 45*time.Second || waitCustom["timed_out"] != false {
		t.Fatalf("wait custom timeout=%v out=%#v", rec.waitTimeout, waitCustom)
	}

	statusOut := callToolOutput(t, session, "orbit_deployment_status", map[string]any{"deployment_id": "dep-1"})
	if statusOut["deployment"].(map[string]any)["id"] != "dep-1" {
		t.Fatalf("deployment_status = %#v", statusOut)
	}
	depLogs := callToolOutput(t, session, "orbit_deployment_logs", map[string]any{"deployment_id": "dep-1", "offset": 10})
	if depLogs["logs"].(map[string]any)["logs"] != "deploy-log" {
		t.Fatalf("deployment_logs = %#v", depLogs)
	}
	stopped := callToolOutput(t, session, "orbit_stop", map[string]any{"application_id": "app-1", "service_id": "svc-1", "remove_volumes": true})
	checkWriteOutput(t, stopped, "stop_application", map[string]any{"application_id": "app-1", "service_id": "svc-1", "deployment_id": "dep-stop"})
	restarted := callToolOutput(t, session, "orbit_restart", map[string]any{"application_id": "app-1", "service_id": "svc-1"})
	checkWriteOutput(t, restarted, "restart_application", map[string]any{"application_id": "app-1", "service_id": "svc-1", "deployment_id": "dep-restart"})

	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "orbit_wait_deployment" {
			if !strings.Contains(tool.Description, "1 to 1800") {
				t.Fatalf("orbit_wait_deployment description missing bounds: %q", tool.Description)
			}
			return
		}
	}
	t.Fatal("orbit_wait_deployment not found")
}

type runtimeAndDeploymentRecorder struct {
	DeploymentService
	target          deploymentdto.RuntimeTarget
	verifyResult    deploymentdto.DeploymentVerificationResult
	composeLogsTail int
	probePath       string
	waitTimeout     *time.Duration
}

func (r *runtimeAndDeploymentRecorder) ResolveRuntimeTarget(_ context.Context, _, _, _ string, _ bool) (deploymentdto.RuntimeTarget, error) {
	return r.target, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeDoctor(_ context.Context, _ *deploymentdto.RuntimeTarget) (map[string]any, error) {
	return map[string]any{"docker": "ok"}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeComposeConfig(_ context.Context, target deploymentdto.RuntimeTarget) (deploymentdto.RuntimeTextResult, error) {
	return deploymentdto.RuntimeTextResult{Target: target, Text: "services:\n  api: {}\n"}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeComposePS(_ context.Context, target deploymentdto.RuntimeTarget) (deploymentdto.RuntimeComposePSResult, error) {
	return deploymentdto.RuntimeComposePSResult{
		Target:     target,
		Containers: []deploymentdto.RuntimeContainer{{Id: "cid-1", Name: "api-1", Service: "api", State: "running"}},
		Raw:        []map[string]any{{"ID": "cid-1"}},
	}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeComposeLogs(_ context.Context, target deploymentdto.RuntimeTarget, tail int, _ string, _ []string) (deploymentdto.RuntimeTextResult, error) {
	r.composeLogsTail = tail
	return deploymentdto.RuntimeTextResult{Target: target, Text: "line-1"}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeContainerInspect(_ context.Context, target deploymentdto.RuntimeTarget, containerId string) (deploymentdto.RuntimeInspectResult, error) {
	return deploymentdto.RuntimeInspectResult{Target: target, Data: map[string]any{"id": containerId}}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeNetworkInspect(_ context.Context, target deploymentdto.RuntimeTarget, networkName string) (deploymentdto.RuntimeInspectResult, error) {
	return deploymentdto.RuntimeInspectResult{Target: target, Data: map[string]any{"network": networkName}}, nil
}

func (r *runtimeAndDeploymentRecorder) RuntimeHTTPProbe(_ context.Context, target deploymentdto.RuntimeTarget, _ string, _ int, path string) (deploymentdto.RuntimeTextResult, error) {
	r.probePath = path
	return deploymentdto.RuntimeTextResult{Target: target, Text: "200 OK"}, nil
}

func (r *runtimeAndDeploymentRecorder) VerifyDeployment(_ context.Context, _, _, _, _ string, _ deploymentdto.DeploymentVerificationInput) (deploymentdto.DeploymentVerificationResult, error) {
	return r.verifyResult, nil
}

func (r *runtimeAndDeploymentRecorder) WaitDeployment(_ context.Context, _, _, deploymentId string, timeout *time.Duration) (deploymentdto.DeploymentWaitResult, error) {
	r.waitTimeout = timeout
	return deploymentdto.DeploymentWaitResult{Deployment: model.Deployment{Id: deploymentId, Status: "ran_to_completion"}}, nil
}

func (r *runtimeAndDeploymentRecorder) DeploymentForUser(_ context.Context, _, _, deploymentId string) (model.Deployment, error) {
	return model.Deployment{Id: deploymentId, Status: "ran_to_completion"}, nil
}

func (r *runtimeAndDeploymentRecorder) DeploymentLog(_ context.Context, _, _, _ string, offset int) (deploymentdto.DeploymentLog, error) {
	return deploymentdto.DeploymentLog{Logs: "deploy-log", Offset: offset + 10, IsComplete: true, Status: "ran_to_completion"}, nil
}

func (r *runtimeAndDeploymentRecorder) StopApplication(_ context.Context, _, _, _ string, _ deploymentdto.ServiceTargetInput) (string, error) {
	return "dep-stop", nil
}

func (r *runtimeAndDeploymentRecorder) RestartApplication(_ context.Context, _, _, _ string, _ deploymentdto.ServiceTargetInput) (string, error) {
	return "dep-restart", nil
}
