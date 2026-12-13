package routesvc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"reflect"
	"testing"
	"time"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type countingCertificateGenerator struct {
	calls   int
	domains []string
	cert    string
	key     string
}

func (g *countingCertificateGenerator) Generate(_ context.Context, domain string) (string, string, error) {
	g.calls++
	g.domains = append(g.domains, domain)
	return g.cert, g.key, nil
}

func generateDomainCertPEM(t *testing.T, domain string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})) +
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}

func TestUnifiedCreateAndUpdateRouteHTTPSModes(t *testing.T) {
	ctx := context.Background()

	t.Run("create supports all five https modes and populates cert summary", func(t *testing.T) {
		service, _, _, facts := newRouteRuleService()
		facts.gateway.DNSApiToken = "cfat_token"
		gen := &countingCertificateGenerator{cert: "MKCERT-CERT", key: "MKCERT-KEY"}
		service.certificateGenerator = gen
		pemText := generateDomainCertPEM(t, "manual.example.com")

		cases := []struct {
			name        string
			domain      string
			mode        string
			pem         string
			wantHTTPS   bool
			wantType    string
			wantACME    string
			wantSummary bool
		}{
			{"http", "http.example.com", "", "", false, certTypeManual, acmeChallengeHTTP, false},
			{"le-http", "lehttp.example.com", httpsModeLetsEncryptHTTP, "", true, certTypeLetsEncrypt, acmeChallengeHTTP, false},
			{"le-dns", "ledns.example.com", httpsModeLetsEncryptDNS, "", true, certTypeLetsEncrypt, acmeChallengeDNS, false},
			{"mkcert", "mkcert.example.local", httpsModeMkcert, "", true, certTypeMkcert, acmeChallengeHTTP, false},
			{"manual", "manual.example.com", httpsModeManual, pemText, true, certTypeManual, acmeChallengeHTTP, true},
		}
		for _, tc := range cases {
			created, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
				Name:       tc.name,
				Protocol:   "http",
				Domain:     tc.domain,
				PathPrefix: "/",
				TargetUrl:  "http://upstream:8080",
				Enabled:    true,
				HTTPSMode:  tc.mode,
				PEMContent: tc.pem,
			})
			if err != nil {
				t.Fatalf("%s: CreateRoute error = %v", tc.name, err)
			}
			if created.HTTPSEnabled != tc.wantHTTPS || created.CertType != tc.wantType || created.AcmeChallenge != tc.wantACME {
				t.Fatalf("%s: got https=%v type=%q acme=%q", tc.name, created.HTTPSEnabled, created.CertType, created.AcmeChallenge)
			}
			if created.SyncStatus != model.RouteSyncStatusNotSynced || !created.HTTP01Available || !created.DNS01Available {
				t.Fatalf("%s: derived fields = %+v", tc.name, created)
			}
			if (created.CertSummary != nil) != tc.wantSummary {
				t.Fatalf("%s: cert summary = %+v, want %v", tc.name, created.CertSummary, tc.wantSummary)
			}
			if created.CertSummary != nil && !created.CertSummary.MatchesDomain {
				t.Fatalf("%s: expected CertSummary.MatchesDomain=true, got %+v", tc.name, created.CertSummary)
			}
		}
		if gen.calls != 1 || !reflect.DeepEqual(gen.domains, []string{"mkcert.example.local"}) {
			t.Fatalf("mkcert calls = %d domains=%v", gen.calls, gen.domains)
		}
	})

	t.Run("update retains manual and mkcert certs until domain changes or regenerate requested", func(t *testing.T) {
		service, _, _, _ := newRouteRuleService()
		gen := &countingCertificateGenerator{cert: "MKCERT-1", key: "KEY-1"}
		service.certificateGenerator = gen
		pemText := generateDomainCertPEM(t, "app.example.com")

		manualRoute, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name: "app", Protocol: "http", Domain: "app.example.com", PathPrefix: "/", TargetUrl: "http://app:8080",
			HTTPSMode: httpsModeManual, PEMContent: pemText,
		})
		if err != nil {
			t.Fatal(err)
		}
		newTarget := "http://app:9090"
		editedManual, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, manualRoute.Id, routedto.RouteUpdateInput{
			TargetUrl: &newTarget,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !editedManual.HTTPSEnabled || editedManual.CertPEM == nil || *editedManual.CertPEM != *manualRoute.CertPEM {
			t.Fatalf("manual cert lost during non-cert edit: %+v", editedManual)
		}

		mkcertRoute, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name: "localapp", Protocol: "http", Domain: "local.example.test", PathPrefix: "/", TargetUrl: "http://app:8080",
			HTTPSMode: httpsModeMkcert,
		})
		if err != nil {
			t.Fatal(err)
		}
		// Editing target without changing domain or setting regenerate_cert keeps existing cert.
		if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, mkcertRoute.Id, routedto.RouteUpdateInput{
			TargetUrl: &newTarget,
		}); err != nil {
			t.Fatal(err)
		}
		if gen.calls != 1 {
			t.Fatalf("unexpected mkcert regeneration on non-domain edit: calls=%d", gen.calls)
		}
		// Changing domain regenerates mkcert automatically.
		gen.cert, gen.key = "MKCERT-2", "KEY-2"
		newDomain := "renamed.example.test"
		updatedDomain, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, mkcertRoute.Id, routedto.RouteUpdateInput{
			Domain: &newDomain,
		})
		if err != nil {
			t.Fatal(err)
		}
		if gen.calls != 2 || updatedDomain.CertPEM == nil || *updatedDomain.CertPEM != "MKCERT-2" {
			t.Fatalf("domain change did not regenerate mkcert: calls=%d route=%+v", gen.calls, updatedDomain)
		}
		// Explicit regenerate_cert=true regenerates mkcert.
		gen.cert, gen.key = "MKCERT-3", "KEY-3"
		regen := true
		regenerated, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, mkcertRoute.Id, routedto.RouteUpdateInput{
			RegenerateCert: &regen,
		})
		if err != nil {
			t.Fatal(err)
		}
		if gen.calls != 3 || regenerated.CertPEM == nil || *regenerated.CertPEM != "MKCERT-3" {
			t.Fatalf("regenerate_cert did not regenerate mkcert: calls=%d route=%+v", gen.calls, regenerated)
		}
	})

	t.Run("validation and optimistic concurrency boundaries", func(t *testing.T) {
		service, _, _, facts := newRouteRuleService()
		facts.services["svc-1"] = model.Service{Id: "svc-1", ApplicationId: "app-1", VersionId: "ver-1", Code: "redis"}
		facts.applications["app-1"] = model.Application{Id: "app-1", Code: "app"}
		facts.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1"}
		facts.versionComps["ver-1"] = []model.VersionComponent{{
			Id: "vc-1", Name: "db", Endpoints: []model.VersionComponentEndpoint{{Protocol: "tcp", ContainerPort: 6379}},
		}}
		facts.serviceComps["svc-1"] = []model.ServiceComponent{{
			Id: "sc-1", ServiceId: "svc-1", SourceVersionComponentId: "vc-1", ComponentName: "db",
		}}

		port := 16379
		cPort := 6379
		if _, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name: "tcp-bad", Protocol: "tcp", Domain: "tcp.example.test", ListenPort: &port,
			ServiceId: "svc-1", ComponentName: "db", EndpointProtocol: "tcp", EndpointContainerPort: &cPort,
			HTTPSMode: httpsModeMkcert,
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error for TCP route with HTTPS, got %v", err)
		}

		// Invalid PEM rejected.
		if _, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name: "bad-pem", Protocol: "http", Domain: "bad.example.test", PathPrefix: "/", TargetUrl: "http://app:8080",
			HTTPSMode: httpsModeManual, PEMContent: "not-a-pem",
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error for invalid PEM, got %v", err)
		}

		// Switching HTTP->manual without PEM rejected.
		httpRoute, err := service.CreateRoute(ctx, routeTestUserId, routeTestProjectId, routedto.RouteCreateInput{
			Name: "plain", Protocol: "http", Domain: "plain.example.test", PathPrefix: "/", TargetUrl: "http://app:8080",
		})
		if err != nil {
			t.Fatal(err)
		}
		manualMode := httpsModeManual
		if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, httpRoute.Id, routedto.RouteUpdateInput{
			HTTPSMode: &manualMode,
		}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error switching to manual without PEM, got %v", err)
		}

		// Optimistic concurrency conflict when route changes during mkcert generation.
		mkcertMode := httpsModeMkcert
		facts.staleOnUpdate = true
		if _, err := service.UpdateRoute(ctx, routeTestUserId, routeTestProjectId, httpRoute.Id, routedto.RouteUpdateInput{
			HTTPSMode: &mkcertMode,
		}); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("expected conflict on stale mkcert save, got %v", err)
		}
	})

	t.Run("traefik config exposes acme availability", func(t *testing.T) {
		service, _, _, facts := newRouteRuleService()
		facts.gateway = model.GatewayConfig{
			ApplicationId:  "gw-1",
			InternalDomain: "internal.test",
			ExternalDomain: "external.test",
			AcmeProfile:    "dns",
			DNSApiToken:    "",
		}
		cfg, err := service.TraefikRouteConfig(ctx, routeTestUserId, routeTestProjectId)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.HTTP01Available || cfg.DNS01Available || cfg.ACMEChallengeHint == "" {
			t.Fatalf("unexpected ACME availability = %+v", cfg)
		}
	})
}

func TestPreviewExternalFileChangedAndConfirmForceOverwriteAndBaseline(t *testing.T) {
	ctx := context.Background()
	service, publisher, _, facts := newRouteRuleService("api", "pending-route")
	api := facts.routes["api"]
	pending := facts.routes["pending-route"]

	publisher.publications = map[string]routeport.Publication{
		api.Id:     {Route: api, Phase: "confirmed", Fingerprint: "fp-expected", ActualFingerprint: "fp-external"},
		pending.Id: {Route: pending, Phase: "pending", Fingerprint: "fp-expected", ActualFingerprint: "fp-external"},
	}

	previewChanged, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: api.Id})
	if err != nil {
		t.Fatal(err)
	}
	if !previewChanged.Item.ExternalFileChanged {
		t.Fatalf("expected external_file_changed=true, got %+v", previewChanged.Item)
	}

	previewPending, err := service.PreviewRouteSync(ctx, routeTestUserId, routeTestProjectId, routedto.RouteSyncPreviewInput{RouteId: pending.Id})
	if err != nil {
		t.Fatal(err)
	}
	if previewPending.Item.ExternalFileChanged {
		t.Fatalf("expected external_file_changed=false for pending publication, got %+v", previewPending.Item)
	}

	for _, preview := range []routedto.RouteSyncPreview{previewChanged, previewPending} {
		input := confirmInput(preview)
		input.ForceOverwrite = true
		result, err := service.ConfirmRouteSync(ctx, routeTestUserId, routeTestProjectId, input)
		if err != nil || result.Code != "route_sync_completed" {
			t.Fatalf("confirm failed: result=%+v err=%v", result, err)
		}
	}
	if !reflect.DeepEqual(publisher.forceOverwrite, []bool{true, true}) {
		t.Fatalf("forceOverwrite passthrough = %v", publisher.forceOverwrite)
	}
	if facts.baselineUpdates != 2 {
		t.Fatalf("baselineUpdates = %d, want 2", facts.baselineUpdates)
	}
	for _, id := range []string{api.Id, pending.Id} {
		if model.RouteSyncStatus(facts.routes[id]) != model.RouteSyncStatusSynced || facts.routes[id].SyncedAt == nil {
			t.Fatalf("route %s baseline not synced: %+v", id, facts.routes[id])
		}
	}
}
