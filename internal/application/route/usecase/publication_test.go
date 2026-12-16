package routesvc

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRouteSyncBoundsGatewayLockWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, publisher, _, _ := newRouteRuleService()
		service.syncTimeouts.GatewayLock = 50 * time.Millisecond
		blocked := &deadlineLockPublisher{RouteConfigPublisher: publisher}
		service.routePublisher = blocked
		started := time.Now()
		_, err := service.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, routedto.RouteSyncConfirmInput{RouteId: "route-1", BusinessHash: "business", PublicationHash: "publication"})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected timeout while waiting for Gateway lock, got %v", err)
		}
		if blocked.deadline.IsZero() || blocked.deadline.After(started.Add(service.syncTimeouts.GatewayLock+time.Millisecond)) {
			t.Fatalf("Gateway lock did not receive its stage deadline: %s", blocked.deadline)
		}
	})
}

func TestRouteSyncPreservesSafeConfigurationFailureReason(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("api")
	route := facts.routes["api"]
	preview := selectedPreview(t, service, route.Id)
	message := "Traefik API queries failed or timed out before the Route configuration could be confirmed"
	publisher.failures = map[string]error{route.Id: apperror.WrapWithCode(apperror.KindUnavailable, "route_sync_configuration_unavailable", message, errors.New("private diagnostic"))}
	result := confirmPreview(t, service, preview)
	if result.Code != "route_sync_incomplete" || result.Result.Code != "route_sync_configuration_unavailable" || result.Result.Error != message {
		t.Fatalf("configuration failure was replaced by a generic publication message: %+v", result)
	}
}

func TestRouteSyncMapsItemTimeoutReason(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("a")
	a := facts.routes["a"]
	preview := selectedPreview(t, service, a.Id)
	publisher.failures = map[string]error{a.Id: errors.Join(context.DeadlineExceeded, errors.New("private SFTP diagnostic"))}
	result := confirmPreview(t, service, preview)
	if result.Code != "route_sync_incomplete" || result.Result.Code != "route_sync_publish_timeout" || result.Result.Error != "The Route file publication step timed out." {
		t.Fatalf("item timeout did not retain its safe cause: %+v", result)
	}
	if !reflect.DeepEqual(publisher.attempts, []string{a.Id}) {
		t.Fatalf("attempts = %v", publisher.attempts)
	}
}

func TestTargetChangeInvalidatesFirstPublicationPreview(t *testing.T) {
	s, publisher, _, facts := newRouteRuleService("first")
	route := facts.routes["first"]
	preview := selectedPreview(t, s, route.Id)
	publisher.dependencies = "new-target-revision"
	_, err := s.ConfirmRouteSync(context.Background(), routeTestUserId, routeTestProjectId, confirmInput(preview))
	if err == nil || apperror.Classify(err).Code != routeSyncPreviewExpiredCode || len(publisher.published) != 0 {
		t.Fatalf("err=%v published=%v", err, publisher.published)
	}
}

type deadlineLockPublisher struct {
	routeport.RouteConfigPublisher
	deadline time.Time
}

func (publisher *deadlineLockPublisher) LockGateway(ctx context.Context, _ string) (func(), error) {
	publisher.deadline, _ = ctx.Deadline()
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRouteRuntimeChangeDoesNotInvalidatePublicationList(t *testing.T) {
	service, publisher, client, facts := newRouteRuleService("runtime")
	route := facts.routes["runtime"]
	preview := selectedPreview(t, service, route.Id)
	client.err = errors.New("runtime query is unavailable")
	result := confirmPreview(t, service, preview)
	if result.Code != "route_sync_completed" || len(publisher.published) != 1 || client.queries != 0 {
		t.Fatalf("result=%+v", result)
	}
}

func TestRouteLetsEncryptRequiresDNSTokenBeforeSavingChallenge(t *testing.T) {
	service, publisher, _, facts := newRouteRuleService("dns-route")
	ctx := context.Background()
	route := facts.routes["dns-route"]
	dnsMode := httpsModeLetsEncryptDNS
	if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, route.Id, routedto.RouteUpdateInput{HTTPSMode: &dnsMode}); err == nil || !strings.Contains(err.Error(), "Gateway DNS API token") {
		t.Fatalf("missing DNS token error = %v", err)
	}
	stored, err := service.route.Route(ctx, routeTestProjectId, route.Id)
	if err != nil || stored.HTTPSEnabled || stored.CertType != certTypeManual || facts.updates != 0 {
		t.Fatalf("route changed after token refusal: %+v, err=%v", stored, err)
	}
	gateway, err := service.gateway.GatewayConfigByProject(ctx, routeTestProjectId)
	if err != nil {
		t.Fatal(err)
	}
	gateway.DNSApiToken = "cfat_test_token"
	facts.gateway = gateway
	enabled, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, route.Id, routedto.RouteUpdateInput{HTTPSMode: &dnsMode})
	if err != nil {
		t.Fatal(err)
	}
	if enabled.AcmeChallenge != acmeChallengeDNS || !enabled.HTTPSEnabled || enabled.CertType != certTypeLetsEncrypt {
		t.Fatalf("DNS route = %+v", enabled)
	}
	if len(publisher.published) != 0 {
		t.Fatalf("expected no snapshot publication after certificate change, got %+v", publisher.published)
	}
	httpMode := httpsModeLetsEncryptHTTP
	switched, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, route.Id, routedto.RouteUpdateInput{HTTPSMode: &httpMode})
	if err != nil || switched.AcmeChallenge != acmeChallengeHTTP {
		t.Fatalf("switch Let's Encrypt challenge = %+v, err=%v", switched, err)
	}
}

func TestTraefikViewsCopyPortDataAndMapRequestFailures(t *testing.T) {
	service, _, client, _ := newRouteRuleService()
	ctx := context.Background()
	client.routers = []routeport.TraefikRouter{{
		Name:        "api@docker",
		Protocol:    "http",
		Provider:    "docker",
		Status:      "enabled",
		Rule:        "Host(`api.lvh.me`)",
		Service:     "api-service",
		Entrypoints: []string{"websecure"},
		TLS:         true,
		TLSConfig:   `{"certResolver":"letsencrypt"}`,
	}}
	routes, err := service.ListTraefikRoutes(ctx, routeTestUserId, routeTestProjectId)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0].Name != "api@docker" || routes[0].Protocol != "http" || routes[0].Provider != "docker" || routes[0].Status != "enabled" || routes[0].Rule != "Host(`api.lvh.me`)" || routes[0].Service != "api-service" || len(routes[0].Entrypoints) != 1 || routes[0].Entrypoints[0] != "websecure" || !routes[0].TLS || routes[0].TLSConfig != `{"certResolver":"letsencrypt"}` {
		t.Fatalf("unexpected traefik routes: %+v", routes)
	}
	client.routers[0].Name = "mutated@docker"
	client.routers[0].Entrypoints[0] = "web"
	if routes[0].Name != "api@docker" || routes[0].Entrypoints[0] != "websecure" {
		t.Fatalf("expected application view to be independent from the port data, got %+v", routes)
	}
	routes[0].Entrypoints[0] = "mutated-response"
	if client.routers[0].Entrypoints[0] != "web" {
		t.Fatalf("expected port data to be independent from the application view, got %+v", client.routers)
	}
	client.err = errors.New("connection refused")
	client.unavailableMessage = "Traefik REST API is unavailable on the remote host at http://127.0.0.1:8080."
	if _, err := service.ListTraefikRoutes(ctx, routeTestUserId, routeTestProjectId); err == nil || !apperror.IsKind(err, apperror.KindUnavailable) || apperror.Classify(err).Message != client.unavailableMessage {
		t.Fatalf("expected Traefik unavailable error with access context, got %v", err)
	}
	client.unavailableMessage = ""
	if _, err := service.ListTraefikRoutes(ctx, routeTestUserId, routeTestProjectId); err == nil || !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("expected non-request Traefik error to remain internal, got %v", err)
	}
}

func TestSelectedSyncDoesNotCarryAnotherRoutesUnsyncedEdit(t *testing.T) {
	s, publisher, _, facts := newRouteRuleService("a", "b")
	a := facts.routes["a"]
	b := facts.routes["b"]
	preview := selectedPreview(t, s, a.Id)
	target := "http://new-b:8080"
	b.TargetUrl = target
	facts.routes[b.Id] = b
	result := confirmPreview(t, s, preview)
	if result.Code != "route_sync_completed" || len(publisher.published) != 1 || publisher.published[0].Id != a.Id {
		t.Fatalf("result=%+v published=%+v", result, publisher.published)
	}
	for _, route := range publisher.inspected {
		if route.Id != a.Id || route.Name != a.Name {
			t.Fatalf("selected synchronization inspected another Route or omitted its business code: %+v", route)
		}
	}
}

func TestPreviewRevisionRejectsEditedRouteWithoutBlockingUnchangedRoute(t *testing.T) {
	s, publisher, _, facts := newRouteRuleService("a", "b")
	ctx := context.Background()
	a, b := facts.routes["a"], facts.routes["b"]
	previewA := selectedPreview(t, s, a.Id)
	previewB := selectedPreview(t, s, b.Id)
	b.TargetUrl = "http://unreviewed-b:8080"
	facts.routes[b.Id] = b

	if _, err := s.ConfirmRouteSync(ctx, routeTestUserId, routeTestProjectId, confirmInput(previewB)); err == nil || apperror.Classify(err).Code != routeSyncPreviewExpiredCode {
		t.Fatalf("edited Route confirm err=%v, want %s", err, routeSyncPreviewExpiredCode)
	}
	resultA, err := s.ConfirmRouteSync(ctx, routeTestUserId, routeTestProjectId, confirmInput(previewA))
	if err != nil || resultA.Code != "route_sync_completed" {
		t.Fatalf("unchanged Route result=%+v err=%v", resultA, err)
	}
	if !reflect.DeepEqual(publisher.attempts, []string{a.Id}) {
		t.Fatalf("attempts=%v", publisher.attempts)
	}
}

func TestRouteViewsIgnoreMissingGatewayButPropagateGatewayErrors(t *testing.T) {
	ctx := context.Background()
	service, _, _, facts := newRouteRuleService("api")

	facts.gatewayMissing = true
	if listed, err := service.ListRoutes(ctx, routeTestUserId, routeTestProjectId, 1, 10, "", ""); err != nil || len(listed.Items) != 1 || listed.Items[0].HTTP01Available || listed.Items[0].DNS01Available {
		t.Fatalf("ListRoutes without gateway = %+v err=%v", listed, err)
	}
	if detail, err := service.RouteForUser(ctx, routeTestUserId, routeTestProjectId, "api"); err != nil || detail.HTTP01Available {
		t.Fatalf("RouteForUser without gateway = %+v err=%v", detail, err)
	}
	if _, err := service.DisableRoute(ctx, routeTestUserId, routeTestProjectId, "api"); err != nil {
		t.Fatalf("DisableRoute without gateway err=%v", err)
	}
	if _, err := service.EnableRoute(ctx, routeTestUserId, routeTestProjectId, "api"); err != nil {
		t.Fatalf("EnableRoute without gateway err=%v", err)
	}

	facts.gatewayMissing = false
	facts.gatewayErr = errors.New("database unavailable")
	if _, err := service.ListRoutes(ctx, routeTestUserId, routeTestProjectId, 1, 10, "", ""); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("ListRoutes gateway DB err = %v, want internal", err)
	}
	if _, err := service.RouteForUser(ctx, routeTestUserId, routeTestProjectId, "api"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("RouteForUser gateway DB err = %v, want internal", err)
	}
	if _, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
		Name: "new-api", Protocol: routeProtocolHTTP, Domain: "new.example.com", PathPrefix: "/", TargetUrl: "http://app:8080",
	}); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("CreateRoute gateway DB err = %v, want internal", err)
	}
	newTarget := "http://app:9090"
	if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, "api", routedto.RouteUpdateInput{TargetUrl: &newTarget}); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("UpdateRoute gateway DB err = %v, want internal", err)
	}
	if _, err := service.DisableRoute(ctx, routeTestUserId, routeTestProjectId, "api"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("DisableRoute gateway DB err = %v, want internal", err)
	}
	if _, err := service.EnableRoute(ctx, routeTestUserId, routeTestProjectId, "api"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("EnableRoute gateway DB err = %v, want internal", err)
	}
}

func TestLetsEncryptRouteLoadsGatewayOnceAndSyncChecksMembershipOnce(t *testing.T) {
	ctx := context.Background()
	service, _, _, facts := newRouteRuleService()
	facts.gateway.DNSApiToken = "cfat_token"

	created, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
		Name: "le-api", Protocol: routeProtocolHTTP, Domain: "le.example.com", PathPrefix: "/",
		TargetUrl: "http://app:8080", Enabled: true, HTTPSMode: httpsModeLetsEncryptHTTP,
	})
	if err != nil {
		t.Fatalf("CreateRoute err=%v", err)
	}
	if facts.gatewayReads != 1 {
		t.Fatalf("CreateRoute gateway reads = %d, want 1", facts.gatewayReads)
	}

	facts.gatewayReads = 0
	dnsMode := httpsModeLetsEncryptDNS
	if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, created.Id, routedto.RouteUpdateInput{HTTPSMode: &dnsMode}); err != nil {
		t.Fatalf("UpdateRoute err=%v", err)
	}
	if facts.gatewayReads != 1 {
		t.Fatalf("UpdateRoute gateway reads = %d, want 1", facts.gatewayReads)
	}

	facts.membershipChecks = 0
	preview, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: created.Id})
	if err != nil {
		t.Fatalf("PreviewRouteSync err=%v", err)
	}
	if facts.membershipChecks != 1 {
		t.Fatalf("PreviewRouteSync membership checks = %d, want 1", facts.membershipChecks)
	}

	facts.membershipChecks = 0
	if _, err := service.ConfirmRouteSync(ctx, routeTestUserId, routeTestProjectId, confirmInput(preview)); err != nil {
		t.Fatalf("ConfirmRouteSync err=%v", err)
	}
	if facts.membershipChecks != 1 {
		t.Fatalf("ConfirmRouteSync membership checks = %d, want 1", facts.membershipChecks)
	}

	if _, err := service.PreviewRouteSync(ctx, routeTestUserId, "", routedto.RouteSyncPreviewInput{RouteId: created.Id}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("PreviewRouteSync empty projectId err = %v, want validation", err)
	}
	if _, err := service.ConfirmRouteSync(ctx, routeTestUserId, "", confirmInput(preview)); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("ConfirmRouteSync empty projectId err = %v, want validation", err)
	}
}

func TestPrepareSyncRouteValidatesTCPRouteThroughSharedValidateRoute(t *testing.T) {
	ctx := context.Background()
	service, _, _, facts := newRouteRuleService()
	projectId := routeTestProjectId
	listenPort := 16379
	cPort := 6379
	svcId, compName, epProto := "svc-1", "db", "tcp"
	facts.routes["bad-tcp"] = model.Route{
		Id: "bad-tcp", ProjectId: &projectId, Name: "bad-tcp", Protocol: routeProtocolTCP,
		Domain: "tcp.example.test", PathPrefix: "/unexpected", ListenPort: &listenPort,
		ServiceId: &svcId, ComponentName: &compName, EndpointProtocol: &epProto, EndpointContainerPort: &cPort,
		Enabled: true, CertType: certTypeManual, AcmeChallenge: acmeChallengeHTTP,
	}

	_, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: "bad-tcp"})
	if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "TCP route cannot declare HTTP or certificate fields") {
		t.Fatalf("TCP sync validation err = %v, want shared validateRoute rejection", err)
	}
}

func TestComponentPortConflictUsesListServicesByProject(t *testing.T) {
	ctx := context.Background()
	service, _, _, facts := newRouteRuleService()
	conflictPort := 16380
	facts.applications["app-1"] = model.Application{Id: "app-1", Code: "redis"}
	facts.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1"}
	facts.versionComps["ver-1"] = []model.VersionComponent{{
		Id: "vc-1", Name: "cache", Endpoints: []model.VersionComponentEndpoint{
			{Protocol: "tcp", ContainerPort: 6379, Mode: "local", ListenPort: &conflictPort},
			{Protocol: "udp", ContainerPort: 6380, Mode: "host", ListenPort: &conflictPort},
		},
	}}
	facts.services["svc-stopped"] = model.Service{Id: "svc-stopped", ProjectId: routeTestProjectId, ApplicationId: "app-1", VersionId: "ver-1", Code: "redis-stopped", Status: status.ServiceStatusStopped}
	facts.serviceComps["svc-stopped"] = []model.ServiceComponent{{Id: "sc-stopped", ServiceId: "svc-stopped", SourceVersionComponentId: "vc-1", ComponentName: "cache"}}

	conflict, err := service.componentPortConflict(ctx, routeTestProjectId, conflictPort)
	if err != nil || conflict != "" {
		t.Fatalf("stopped service conflict = %q err=%v, want none", conflict, err)
	}
	if facts.listServicesByProjectCalls != 1 {
		t.Fatalf("ListServicesByProject calls = %d, want 1", facts.listServicesByProjectCalls)
	}

	facts.services["svc-running"] = model.Service{Id: "svc-running", ProjectId: routeTestProjectId, ApplicationId: "app-1", VersionId: "ver-1", Code: "redis-main", Status: status.ServiceStatusRunning}
	facts.serviceComps["svc-running"] = []model.ServiceComponent{{Id: "sc-running", ServiceId: "svc-running", SourceVersionComponentId: "vc-1", ComponentName: "cache"}}

	facts.listServicesByProjectCalls = 0
	conflict, err = service.componentPortConflict(ctx, routeTestProjectId, conflictPort)
	if err != nil || conflict != "redis/redis-main/cache/tcp6379" {
		t.Fatalf("running service conflict = %q err=%v", conflict, err)
	}
	if facts.listServicesByProjectCalls != 1 {
		t.Fatalf("ListServicesByProject calls = %d, want 1", facts.listServicesByProjectCalls)
	}
}
