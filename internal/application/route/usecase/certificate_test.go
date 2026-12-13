package routesvc

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"

	routedto "github.com/leoninew/pomelo-orbit/internal/application/route/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func TestUpdateRouteRejectsMismatchedKeyBeforeWrite(t *testing.T) {
	service, _, _, facts := newRouteRuleService("api")
	cert, _ := testCertificatePair(t)
	_, otherKey := testCertificatePair(t)
	mode := httpsModeManual
	pemContent := cert + "\n" + otherKey
	_, err := service.UpdateRoute(t.Context(), routeTestUserId, routeTestProjectId, "api", routedto.RouteUpdateInput{
		HTTPSMode:  &mode,
		PEMContent: &pemContent,
	})
	if !apperror.IsKind(err, apperror.KindValidation) || facts.updates != 0 {
		t.Fatalf("mismatched key: err=%v, updates=%d", err, facts.updates)
	}
}

func testCertificatePair(t *testing.T) (string, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1)}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
}
