package routehandler

import (
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	routev1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/route"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRouteResponseIncludesTargetServiceCode(t *testing.T) {
	serviceId, serviceCode := "service-1", "api-main"
	view := model.RouteView{Route: model.Route{Id: "route-1", ServiceId: &serviceId}, ServiceCode: &serviceCode}
	response := routeResponse(view)
	encoded, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(&response)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["service_id"] != serviceId || payload["service_code"] != serviceCode {
		t.Fatalf("route response = %s", encoded)
	}
	view.ServiceCode = nil
	response = routeResponse(view)
	if response.ServiceCode != nil || response.GetServiceId() != serviceId {
		t.Fatalf("deleted service response = %+v", &response)
	}
}

func TestRouteSyncPreviewResponseKeepsRulePartsSeparate(t *testing.T) {
	response := routeSyncPreviewResponse(routedto.RouteSyncPreview{Item: routedto.RouteSyncPlanItem{
		Action: "publish", RouteId: "a", RouteName: "api",
		BusinessHash: "item-business", PublicationHash: "item-publication",
		Rule: &routedto.RouteSyncRule{Protocol: "https", Match: "Host(`api.example.test`)", Target: "http://api:8080"},
	}})
	if response.Item == nil || response.Item.Rule == nil || response.Item.Action != "publish" || response.Item.RouteId != "a" ||
		response.Item.Rule.Protocol != "https" || response.Item.Rule.Match != "Host(`api.example.test`)" || response.Item.Rule.Target != "http://api:8080" ||
		response.Item.BusinessHash != "item-business" || response.Item.PublicationHash != "item-publication" {
		t.Fatalf("preview response = %+v", response.Item)
	}
}

func TestTraefikRouteListResponseMapsPortView(t *testing.T) {
	entrypoints := []string{"websecure"}
	response := traefikRouteListResponse([]routeport.TraefikRouter{{
		Name:        "api@docker",
		Provider:    "docker",
		Status:      "enabled",
		Rule:        "Host(`api.example.test`)",
		Service:     "api-service",
		Entrypoints: entrypoints,
		TLS:         true,
	}})

	if response.Total != 1 || len(response.Items) != 1 {
		t.Fatalf("unexpected route list response: %+v", &response)
	}
	router := response.Items[0]
	if router.Name != "api@docker" || router.Provider != "docker" || router.Status != "enabled" || router.Rule != "Host(`api.example.test`)" || router.Service != "api-service" || len(router.Entrypoints) != 1 || router.Entrypoints[0] != "websecure" || !router.Tls {
		t.Fatalf("unexpected router response: %+v", router)
	}

	entrypoints[0] = "web"
	if router.Entrypoints[0] != "websecure" {
		t.Fatalf("expected generated proto response to be independent from application view, got %+v", router)
	}
}

func TestRouteMappersCoverUnifiedFieldsAndStatusCheck(t *testing.T) {
	httpsMode := "manual"
	pemContent := "PEM"
	regen := true
	stripPrefix := false
	createInput := routeCreateInput(&routev1.RouteCreateReq{
		Name: "api", Protocol: "http", Domain: "api.example.com", PathPrefix: "/v1", StripPrefix: true, TargetUrl: "http://app:8080",
		HttpsMode: &httpsMode, PemContent: &pemContent,
	})
	if !createInput.StripPrefix || createInput.HTTPSMode != httpsMode || createInput.PEMContent != pemContent {
		t.Fatalf("routeCreateInput = %+v", createInput)
	}
	updateInput := routeUpdateInput(&routev1.RouteUpdateReq{
		HttpsMode: &httpsMode, PemContent: &pemContent, RegenerateCert: &regen, StripPrefix: &stripPrefix,
	})
	if updateInput.StripPrefix == nil || *updateInput.StripPrefix || updateInput.HTTPSMode == nil || *updateInput.HTTPSMode != httpsMode || updateInput.PEMContent == nil || *updateInput.PEMContent != pemContent || updateInput.RegenerateCert == nil || !*updateInput.RegenerateCert {
		t.Fatalf("routeUpdateInput = %+v", updateInput)
	}

	syncedAt := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	resp := routeResponse(model.RouteView{
		Route:      model.Route{Id: "r-1", StripPrefix: true, SyncedAt: &syncedAt},
		SyncStatus: model.RouteSyncStatusSynced,
		CertSummary: &model.RouteCertificateSummary{
			Subject: "CN=api.example.com", DNSNames: []string{"api.example.com"}, Issuer: "CN=CA",
			NotBefore: syncedAt.Add(-time.Hour), NotAfter: syncedAt.Add(time.Hour), MatchesDomain: true,
		},
	})
	if !resp.StripPrefix || resp.SyncStatus != model.RouteSyncStatusSynced || resp.GetSyncedAt() == "" || resp.CertSummary == nil || !resp.CertSummary.MatchesDomain {
		t.Fatalf("routeResponse = %+v", &resp)
	}

	cfg := traefikConfigResponse(routedto.TraefikConfigView{
		DashboardDomain: "traefik.internal.test", HTTP01Available: true, DNS01Available: false, ACMEChallengeHint: "need token",
	})
	if !cfg.Http01Available || cfg.Dns01Available || cfg.AcmeChallengeHint != "need token" {
		t.Fatalf("traefikConfigResponse = %+v", &cfg)
	}

	preview := routeSyncPreviewResponse(routedto.RouteSyncPreview{
		Item: routedto.RouteSyncPlanItem{RouteId: "r-1", ExternalFileChanged: true},
	})
	if preview.Item == nil || !preview.Item.ExternalFileChanged {
		t.Fatalf("preview response = %+v", preview.Item)
	}
	confirm := routeSyncConfirmResponse(routedto.RouteSyncConfirmResult{
		Code:   "route_sync_incomplete",
		Result: routedto.RouteSyncResult{RouteId: "r-1", RouteName: "api", Code: "route_sync_file_modified_externally"},
	})
	if confirm.Code != "route_sync_incomplete" || confirm.Result == nil || confirm.Result.RouteId != "r-1" {
		t.Fatalf("confirm response = %+v", &confirm)
	}

	status := routeStatusCheckResponse(routedto.RouteStatusCheckResult{
		CheckedAt: syncedAt,
		Items: []routedto.RouteStatusCheckItem{{
			RouteId: "r-1", RouteName: "api", Protocol: "https", RecordedEnabled: true,
			SyncStatus: "synced", RuntimeStatus: "drifted", ExpectedRule: "[https] Host(`api.example.com`) -> http://app:8080",
			ObservedRule: "[http] Host(`api.example.com`) -> http://app:8080", Differences: []string{"TLS disabled"},
		}},
	})
	if status.CheckedAt == "" || len(status.Items) != 1 || status.Items[0].RuntimeStatus != "drifted" || len(status.Items[0].Differences) != 1 {
		t.Fatalf("status check response = %+v", &status)
	}
}
