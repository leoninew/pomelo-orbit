package routesvc

import (
	"strings"
	"testing"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRouteValidationSeparatesIdentityFromCustomTargetUrl(t *testing.T) {
	if !validRouteCode("a"+strings.Repeat("b", 31)) || !validRouteCode("api1") || validRouteCode("1-api") || validRouteCode("123") || validRouteCode(strings.Repeat("a", 33)) || validRouteCode("bad_name") || validRouteCode("bad.name") || validRouteCode("bad-") {
		t.Fatal("route code DNS label validation is inconsistent")
	}
	validTargets := []string{
		"http://host",
		"https://host",
		"http://host:8080",
		"https://api.example.test:443",
	}
	for _, target := range validTargets {
		if !validRouteIdentity("api-route", "api.example.test", "/") || !routeTargetUrlPattern.MatchString(target) {
			t.Errorf("expected target URL to be valid: %s", target)
		}
	}

	invalidTargets := []string{
		"host:8080",
		"http://",
		"http://host/path",
		"ftp://host",
		"http://host:",
	}
	for _, target := range invalidTargets {
		if routeTargetUrlPattern.MatchString(target) {
			t.Errorf("expected target URL to be invalid: %s", target)
		}
	}
}

func TestRouteStripPrefixValidationAndSyncPreview(t *testing.T) {
	service, _, _, facts := newRouteRuleService()
	ctx := t.Context()

	// Creating HTTP route with non-root path_prefix and strip_prefix=true succeeds.
	created, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
		Name:        "api",
		Protocol:    "http",
		Domain:      "api.example.test",
		PathPrefix:  "/v1",
		StripPrefix: true,
		TargetUrl:   "http://app:8080",
		Enabled:     true,
	})
	if err != nil {
		t.Fatalf("CreateRoute(strip_prefix=true) error = %v", err)
	}
	if !created.StripPrefix {
		t.Fatalf("created route StripPrefix = false, want true")
	}
	preview, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: created.Id})
	if err != nil {
		t.Fatalf("PreviewRouteSync() error = %v", err)
	}
	if preview.Item.Rule == nil || !strings.Contains(preview.Item.Rule.Match, "[stripPrefix]") {
		t.Fatalf("preview rule = %+v, want [stripPrefix] indicator", preview.Item.Rule)
	}

	// Root path_prefix ("/" or empty normalized to "/") rejects strip_prefix=true.
	for _, prefix := range []string{"", "/", "   /   "} {
		_, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name:        "root-strip",
			Protocol:    "http",
			Domain:      "root.example.test",
			PathPrefix:  prefix,
			StripPrefix: true,
			TargetUrl:   "http://app:8080",
		})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("CreateRoute(prefix=%q, strip_prefix=true) err = %v, want KindValidation", prefix, err)
		}
	}

	// TCP route rejects strip_prefix=true even without path_prefix.
	facts.services["svc-1"] = model.Service{Id: "svc-1", ProjectId: routeTestProjectId, ApplicationId: "app-1", VersionId: "ver-1", Code: "redis"}
	facts.applications["app-1"] = model.Application{Id: "app-1", Code: "cache"}
	facts.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1"}
	facts.versionComps["ver-1"] = []model.VersionComponent{{Id: "vc-1", Name: "redis", Endpoints: []model.VersionComponentEndpoint{{Protocol: "tcp", ContainerPort: 6379}}}}
	facts.serviceComps["svc-1"] = []model.ServiceComponent{{SourceVersionComponentId: "vc-1", ServiceId: "svc-1", ComponentName: "redis"}}
	port := 16379
	cPort := 6379
	_, err = service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
		Name:                  "redis",
		Protocol:              "tcp",
		Domain:                "redis.example.test",
		StripPrefix:           true,
		ListenPort:            &port,
		ServiceId:             "svc-1",
		ComponentName:         "redis",
		EndpointProtocol:      "tcp",
		EndpointContainerPort: &cPort,
	})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("CreateRoute(tcp, strip_prefix=true) err = %v, want KindValidation", err)
	}

	// Updating path_prefix to "/" while strip_prefix remains true is rejected; explicitly setting false succeeds.
	rootPrefix := "/"
	if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, created.Id, routedto.RouteUpdateInput{
		PathPrefix: &rootPrefix,
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("UpdateRoute(path_prefix=/) without clearing strip_prefix err = %v, want KindValidation", err)
	}

	// Switching protocol to tcp while strip_prefix remains true is rejected; explicitly setting strip_prefix=false succeeds.
	tcpProto, svcId, comp, epProto := "tcp", "svc-1", "redis", "tcp"
	if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, created.Id, routedto.RouteUpdateInput{
		Protocol:              &tcpProto,
		ListenPort:            &port,
		ServiceId:             &svcId,
		ComponentName:         &comp,
		EndpointProtocol:      &epProto,
		EndpointContainerPort: &cPort,
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("UpdateRoute(protocol=tcp) without clearing strip_prefix err = %v, want KindValidation", err)
	}

	disableStrip := false
	updatedRoot, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, created.Id, routedto.RouteUpdateInput{
		PathPrefix:  &rootPrefix,
		StripPrefix: &disableStrip,
	})
	if err != nil || updatedRoot.StripPrefix || updatedRoot.PathPrefix != "/" {
		t.Fatalf("UpdateRoute(path_prefix=/, strip_prefix=false) = %+v err=%v", updatedRoot, err)
	}
}
