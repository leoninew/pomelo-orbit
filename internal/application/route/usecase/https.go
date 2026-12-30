package routesvc

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"net"
	"strings"

	"golang.org/x/net/publicsuffix"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	certTypeManual           = "manual"
	certTypeLetsEncrypt      = "letsencrypt"
	certTypeMkcert           = "mkcert"
	acmeChallengeHTTP        = "http"
	acmeChallengeDNS         = "dns"
	httpsModeHTTP            = "http"
	httpsModeLetsEncryptHTTP = "letsencrypt_http"
	httpsModeLetsEncryptDNS  = "letsencrypt_dns"
	httpsModeMkcert          = "mkcert"
	httpsModeManual          = "manual"
)

func routeHTTPSMode(route model.Route) string {
	if !route.HTTPSEnabled {
		return httpsModeHTTP
	}
	switch route.CertType {
	case certTypeLetsEncrypt:
		if route.AcmeChallenge == acmeChallengeDNS {
			return httpsModeLetsEncryptDNS
		}
		return httpsModeLetsEncryptHTTP
	case certTypeMkcert:
		return httpsModeMkcert
	case certTypeManual:
		return httpsModeManual
	default:
		return httpsModeHTTP
	}
}

func (s Service) configureRouteHTTPS(
	ctx context.Context,
	route *model.Route,
	isUpdate bool,
	originalMode string,
	originalDomain string,
	httpsMode *string,
	pemContent *string,
	regenerateCert *bool,
) (bool, *model.GatewayConfig, error) {
	pemText := ""
	if pemContent != nil {
		pemText = strings.TrimSpace(*pemContent)
	}
	regen := regenerateCert != nil && *regenerateCert

	if route.Protocol == routeProtocolTCP {
		if httpsMode != nil {
			mode := strings.TrimSpace(*httpsMode)
			if mode != "" && mode != httpsModeHTTP {
				return false, nil, apperror.New(apperror.KindValidation, "HTTPS is only available for HTTP routes")
			}
		}
		if regen {
			return false, nil, apperror.New(apperror.KindValidation, "HTTPS is only available for HTTP routes")
		}
		if pemText != "" {
			return false, nil, apperror.New(apperror.KindValidation, "TCP route cannot declare HTTP or certificate fields")
		}
		route.HTTPSEnabled = false
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	}

	targetMode := httpsModeHTTP
	if isUpdate {
		targetMode = originalMode
	}
	if httpsMode != nil {
		mode := strings.TrimSpace(*httpsMode)
		if mode == "" {
			mode = httpsModeHTTP
		}
		targetMode = mode
	}

	if pemText != "" && targetMode != httpsModeManual {
		return false, nil, apperror.New(apperror.KindValidation, "PEM content requires manual HTTPS mode")
	}
	if regen && targetMode != httpsModeMkcert {
		return false, nil, apperror.New(apperror.KindValidation, "regenerate_cert is only valid for mkcert HTTPS mode")
	}

	switch targetMode {
	case httpsModeHTTP:
		route.HTTPSEnabled = false
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	case httpsModeLetsEncryptHTTP, httpsModeLetsEncryptDNS:
		challenge := acmeChallengeHTTP
		if targetMode == httpsModeLetsEncryptDNS {
			challenge = acmeChallengeDNS
		}
		if err := validatePublicACMEDomain(route.Domain); err != nil {
			return false, nil, err
		}
		gateway, err := s.validateGatewayACMECapability(ctx, *route, challenge)
		if err != nil {
			return false, nil, err
		}
		route.HTTPSEnabled = true
		route.CertPEM = nil
		route.CertKey = nil
		route.CertType = certTypeLetsEncrypt
		route.AcmeChallenge = challenge
		return false, gateway, nil
	case httpsModeManual:
		if pemText != "" {
			certPEM, certKey, ok := splitPEM([]byte(pemText))
			if !ok {
				return false, nil, apperror.New(apperror.KindValidation, "Invalid PEM certificate")
			}
			if _, err := tls.X509KeyPair([]byte(certPEM), []byte(certKey)); err != nil {
				return false, nil, apperror.New(apperror.KindValidation, "A matching PEM certificate and private key are required")
			}
			route.HTTPSEnabled = true
			route.CertPEM = &certPEM
			route.CertKey = &certKey
			route.CertType = certTypeManual
			route.AcmeChallenge = acmeChallengeHTTP
			return false, nil, nil
		}
		if !isUpdate || originalMode != httpsModeManual || route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == "" {
			return false, nil, apperror.New(apperror.KindValidation, "A matching PEM certificate and private key are required")
		}
		route.HTTPSEnabled = true
		route.CertType = certTypeManual
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	case httpsModeMkcert:
		needsGenerate := !isUpdate || originalMode != httpsModeMkcert || route.Domain != originalDomain || regen || route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == ""
		if needsGenerate {
			if s.certificateGenerator == nil {
				return false, nil, apperror.New(apperror.KindInternal, "Route certificate generator is not configured")
			}
			certPEM, keyPEM, err := s.certificateGenerator.Generate(ctx, route.Domain)
			if err != nil {
				return false, nil, err
			}
			if strings.TrimSpace(certPEM) == "" || strings.TrimSpace(keyPEM) == "" {
				return false, nil, apperror.New(apperror.KindValidation, "Manual route certificate and key are required")
			}
			route.HTTPSEnabled = true
			route.CertPEM = &certPEM
			route.CertKey = &keyPEM
			route.CertType = certTypeMkcert
			route.AcmeChallenge = acmeChallengeHTTP
			return true, nil, nil
		}
		route.HTTPSEnabled = true
		route.CertType = certTypeMkcert
		route.AcmeChallenge = acmeChallengeHTTP
		return false, nil, nil
	default:
		return false, nil, apperror.New(apperror.KindValidation, "Invalid https_mode")
	}
}

func splitPEM(content []byte) (string, string, bool) {
	var cert bytes.Buffer
	var key bytes.Buffer
	remaining := content
	for {
		block, rest := pem.Decode(remaining)
		if block == nil {
			break
		}
		encoded := pem.EncodeToMemory(block)
		if block.Type == "CERTIFICATE" {
			cert.Write(encoded)
		} else if strings.Contains(block.Type, "PRIVATE KEY") {
			key.Write(encoded)
		}
		if len(rest) == len(remaining) {
			break
		}
		remaining = rest
	}
	if cert.Len() == 0 || key.Len() == 0 {
		return "", "", false
	}
	return cert.String(), key.String(), true
}

func validatePublicACMEDomain(domain string) error {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if domain == "localhost" || strings.HasSuffix(domain, ".local") || net.ParseIP(domain) != nil {
		return apperror.New(apperror.KindValidation, "Let's Encrypt requires a publicly registered DNS name; use a manual certificate or mkcert for local names")
	}
	if _, err := publicsuffix.EffectiveTLDPlusOne(domain); err != nil {
		return apperror.New(apperror.KindValidation, "Let's Encrypt requires a publicly registered DNS name")
	}
	return nil
}

func (s Service) validateGatewayACMECapability(ctx context.Context, route model.Route, challenge string) (*model.GatewayConfig, error) {
	if route.ProjectId == nil {
		return nil, apperror.New(apperror.KindValidation, "Route project is required")
	}
	gatewayConfig, err := s.resolveGatewayForRender(ctx, *route.ProjectId)
	if err != nil {
		return nil, err
	}
	switch challenge {
	case acmeChallengeHTTP:
		if !gatewaySupportsHTTP01(gatewayConfig.AcmeProfile) {
			return nil, apperror.New(apperror.KindValidation, "HTTP-01 requires the Gateway http or http-dns ACME profile")
		}
	case acmeChallengeDNS:
		if !gatewaySupportsDNS01(gatewayConfig.AcmeProfile) {
			return nil, apperror.New(apperror.KindValidation, "DNS-01 requires the Gateway dns or http-dns ACME profile")
		}
		hasDNSToken, err := s.hasProjectDNSToken(ctx, *route.ProjectId)
		if err != nil {
			return nil, err
		}
		if !hasDNSToken {
			return nil, apperror.New(apperror.KindValidation, "Configure a Cloudflare DNS API token in Domain Management for DNS-01")
		}
	}
	return gatewayConfig, nil
}

func (s Service) validateRouteCertificateConfiguration(ctx context.Context, route model.Route) error {
	if route.Protocol == routeProtocolTCP {
		return nil
	}
	if !route.HTTPSEnabled {
		if route.CertPEM != nil || route.CertKey != nil || route.CertType != certTypeManual || route.AcmeChallenge != acmeChallengeHTTP {
			return apperror.New(apperror.KindValidation, "Disabled HTTPS route has invalid certificate configuration")
		}
		return nil
	}
	switch route.CertType {
	case certTypeManual, certTypeMkcert:
		if route.CertPEM == nil || route.CertKey == nil || strings.TrimSpace(*route.CertPEM) == "" || strings.TrimSpace(*route.CertKey) == "" {
			return apperror.New(apperror.KindValidation, "Manual route certificate and key are required")
		}
		if route.AcmeChallenge != acmeChallengeHTTP {
			return apperror.New(apperror.KindValidation, "Manual route certificate cannot declare an ACME challenge")
		}
	case certTypeLetsEncrypt:
		if route.CertPEM != nil || route.CertKey != nil {
			return apperror.New(apperror.KindValidation, "Let's Encrypt route cannot include a manual certificate")
		}
		if route.AcmeChallenge != acmeChallengeHTTP && route.AcmeChallenge != acmeChallengeDNS {
			return apperror.New(apperror.KindValidation, "Let's Encrypt route has invalid challenge")
		}
		if err := validatePublicACMEDomain(route.Domain); err != nil {
			return err
		}
		_, err := s.validateGatewayACMECapability(ctx, route, route.AcmeChallenge)
		return err
	default:
		return apperror.New(apperror.KindValidation, "Route certificate type is invalid")
	}
	return nil
}

func gatewaySupportsHTTP01(profile string) bool {
	return profile == "http" || profile == "http-dns"
}

func gatewaySupportsDNS01(profile string) bool {
	return profile == "dns" || profile == "http-dns"
}
