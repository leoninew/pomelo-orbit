package model

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestRouteConfigHashAndSyncStatus(t *testing.T) {
	cert1, key1 := "CERT-1", "KEY-1"
	route := Route{
		Id:            "route-1",
		Name:          "api",
		Protocol:      "http",
		Domain:        "api.example.com",
		PathPrefix:    "/",
		TargetUrl:     "http://upstream:8080",
		Enabled:       true,
		HTTPSEnabled:  true,
		CertPEM:       &cert1,
		CertKey:       &key1,
		CertType:      "manual",
		AcmeChallenge: "http",
	}

	if got := RouteSyncStatus(route); got != RouteSyncStatusNotSynced {
		t.Fatalf("empty baseline sync status = %q, want %q", got, RouteSyncStatusNotSynced)
	}

	baseHash := RouteConfigHash(route)
	route.SyncedConfigHash = baseHash
	if got := RouteSyncStatus(route); got != RouteSyncStatusSynced {
		t.Fatalf("matching baseline sync status = %q, want %q", got, RouteSyncStatusSynced)
	}

	// Non-published display/metadata fields must not invalidate the baseline.
	metaChanged := route
	metaChanged.UpdatedAt = time.Now().UTC()
	metaChanged.HTTP01Available = true
	metaChanged.TargetAddress = "container-ip"
	metaChanged.TargetPort = 8080
	if RouteConfigHash(metaChanged) != baseHash {
		t.Fatal("non-config metadata changed RouteConfigHash")
	}

	// Managed routes hash managed identity fields rather than derived TargetUrl.
	svcId, comp, proto, cPort := "svc-1", "web", "http", 8080
	managed := Route{
		Name: "m", Protocol: "http", Domain: "m.example.com", PathPrefix: "/",
		ServiceId: &svcId, ComponentName: &comp, EndpointProtocol: &proto, EndpointContainerPort: &cPort,
		TargetUrl: "svc-a/web/http8080", CertType: "manual", AcmeChallenge: "http",
	}
	managedOtherUrl := managed
	managedOtherUrl.TargetUrl = "svc-b/web/http8080"
	if RouteConfigHash(managed) != RouteConfigHash(managedOtherUrl) {
		t.Fatal("managed route hash depended on derived TargetUrl")
	}
	managedOtherComp := managed
	otherComp := "worker"
	managedOtherComp.ComponentName = &otherComp
	if RouteConfigHash(managed) == RouteConfigHash(managedOtherComp) {
		t.Fatal("managed route hash ignored ComponentName change")
	}

	// Config mutations transition status from synced -> pending.
	edited := route
	edited.Enabled = false
	if got := RouteSyncStatus(edited); got != RouteSyncStatusPending {
		t.Fatalf("edited sync status = %q, want %q", got, RouteSyncStatusPending)
	}
	stripEdited := route
	stripEdited.StripPrefix = true
	if got := RouteSyncStatus(stripEdited); got != RouteSyncStatusPending {
		t.Fatalf("strip_prefix edited sync status = %q, want %q", got, RouteSyncStatusPending)
	}
	if got := RouteStripPrefixMiddlewareName("api"); got != "route-api-strip-prefix" {
		t.Fatalf("RouteStripPrefixMiddlewareName = %q, want route-api-strip-prefix", got)
	}
}

func TestParseCertificateSummary(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	if got := ParseCertificateSummary(nil, "api.example.com", now); got != nil {
		t.Fatalf("expected nil for nil cert, got %+v", got)
	}
	invalid := "not-a-pem"
	if got := ParseCertificateSummary(&invalid, "api.example.com", now); got != nil {
		t.Fatalf("expected nil for invalid pem, got %+v", got)
	}

	validPEM := createTestCertPEM(t, []string{"api.example.com", "*.wildcard.example.com"}, now.Add(-time.Hour), now.Add(24*time.Hour))
	exact := ParseCertificateSummary(&validPEM, "api.example.com", now)
	if exact == nil || exact.Expired || !exact.MatchesDomain || len(exact.DNSNames) != 2 {
		t.Fatalf("exact match summary = %+v", exact)
	}

	wildcard := ParseCertificateSummary(&validPEM, "sub.wildcard.example.com", now)
	if wildcard == nil || !wildcard.MatchesDomain {
		t.Fatalf("wildcard match summary = %+v", wildcard)
	}

	mismatch := ParseCertificateSummary(&validPEM, "other.example.net", now)
	if mismatch == nil || mismatch.MatchesDomain {
		t.Fatalf("mismatch summary = %+v", mismatch)
	}

	expiredPEM := createTestCertPEM(t, []string{"api.example.com"}, now.Add(-48*time.Hour), now.Add(-time.Hour))
	expired := ParseCertificateSummary(&expiredPEM, "api.example.com", now)
	if expired == nil || !expired.Expired || !expired.MatchesDomain {
		t.Fatalf("expired summary = %+v", expired)
	}
}

func createTestCertPEM(t *testing.T, dnsNames []string, notBefore, notAfter time.Time) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsNames[0]},
		Issuer:       pkix.Name{CommonName: "Test CA"},
		DNSNames:     dnsNames,
		NotBefore:    notBefore,
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
