package gatewaysvc

import (
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

var gatewayCreateCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

const (
	entrypointWeb       = "web"
	entrypointWebSecure = "websecure"
)

type gatewayIngressPolicyValues struct {
	DefaultEntrypoint string
	TLSMode           string
}

func normalizeGatewayConfig(input model.GatewayConfig, applicationId string) (model.GatewayConfig, error) {
	restApiUrl, err := normalizeRestApiUrl(input.RestApiUrl)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	restApiHostUrl, err := normalizeRestApiHostUrl(input.RestApiHostUrl)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	timeout, err := normalizeRestReadyTimeoutSeconds(input.RestReadyTimeoutSeconds)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	internalDomain, err := normalizeInternalDomain(input.InternalDomain)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	externalDomain, err := normalizeExternalDomain(input.ExternalDomain)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	policy, err := parseGatewayIngressPolicy(input.DefaultEntrypoint, input.TLSMode)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	acmeProfile, acmeEmail, dnsToken, err := normalizeGatewayCertificateConfig(input.AcmeProfile, input.AcmeEmail, input.DNSApiToken, policy.TLSMode)
	if err != nil {
		return model.GatewayConfig{}, err
	}
	return model.GatewayConfig{
		ApplicationId:           applicationId,
		RestApiUrl:              restApiUrl,
		RestApiHostUrl:          restApiHostUrl,
		RestReadyTimeoutSeconds: timeout,
		InternalDomain:          internalDomain,
		ExternalDomain:          externalDomain,
		DefaultEntrypoint:       policy.DefaultEntrypoint,
		TLSMode:                 policy.TLSMode,
		AcmeProfile:             acmeProfile,
		AcmeEmail:               acmeEmail,
		DNSApiToken:             dnsToken,
		VersionBindings:         append([]model.GatewayVersionBinding(nil), input.VersionBindings...),
	}, nil
}

func normalizeRestApiUrl(raw string) (string, error) {
	return normalizeGatewayRestApiUrl(raw, "rest_api_url")
}

func normalizeRestApiHostUrl(raw string) (string, error) {
	return normalizeGatewayRestApiUrl(raw, "rest_api_host_url")
}

func normalizeGatewayRestApiUrl(raw string, field string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperror.New(apperror.KindValidation, field+" is required")
	}
	if len(raw) > 512 {
		return "", apperror.New(apperror.KindValidation, field+" is too long")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", apperror.New(apperror.KindValidation, field+" must be an absolute http(s) URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", apperror.New(apperror.KindValidation, field+" must use http or https")
	}
	return strings.TrimRight(raw, "/"), nil
}

func normalizeInternalDomain(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return "", apperror.New(apperror.KindValidation, "internal_domain is required")
	}
	if len(raw) > 255 {
		return "", apperror.New(apperror.KindValidation, "internal_domain is too long")
	}
	if strings.Contains(raw, "://") || strings.Contains(raw, "/") || strings.Contains(raw, " ") {
		return "", apperror.New(apperror.KindValidation, "internal_domain must be a bare domain (e.g. example.com)")
	}
	return raw, nil
}

func normalizeExternalDomain(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw != "" && !model.IsExternalDomainSuffix(raw) {
		return "", apperror.New(apperror.KindValidation, "external_domain must be a valid domain suffix")
	}
	return raw, nil
}

func requireGatewayImage(image *string) (string, error) {
	if image == nil {
		return "", apperror.New(apperror.KindValidation, "image is required")
	}
	value := strings.TrimSpace(*image)
	if value == "" {
		return "", apperror.New(apperror.KindValidation, "image is required")
	}
	if len(value) > 512 {
		return "", apperror.New(apperror.KindValidation, "image is too long")
	}
	return value, nil
}

// parseGatewayIngressPolicy validates request/persisted GatewayConfig policy fields only.
// Process-level Traefik defaults are not consulted here.
func parseGatewayIngressPolicy(defaultEntrypoint string, tlsMode string) (gatewayIngressPolicyValues, error) {
	out := gatewayIngressPolicyValues{
		DefaultEntrypoint: strings.TrimSpace(defaultEntrypoint),
		TLSMode:           strings.ToLower(strings.TrimSpace(tlsMode)),
	}
	if out.DefaultEntrypoint == "" {
		return gatewayIngressPolicyValues{}, apperror.New(apperror.KindValidation, "default_entrypoint is required")
	}
	if !validGatewayEntrypoint(out.DefaultEntrypoint) {
		return gatewayIngressPolicyValues{}, apperror.New(apperror.KindValidation, "default_entrypoint must be web or websecure")
	}
	if out.TLSMode == "" {
		return gatewayIngressPolicyValues{}, apperror.New(apperror.KindValidation, "tls_mode is required")
	}
	if out.TLSMode != "none" && out.TLSMode != "letsencrypt" && out.TLSMode != "tls" {
		return gatewayIngressPolicyValues{}, apperror.New(apperror.KindValidation, "Invalid tls_mode")
	}
	return out, nil
}

func validGatewayEntrypoint(name string) bool {
	switch strings.TrimSpace(name) {
	case entrypointWeb, entrypointWebSecure:
		return true
	default:
		return false
	}
}

func normalizeRestReadyTimeoutSeconds(value int) (int, error) {
	if value < 1 || value > 300 {
		return 0, apperror.New(apperror.KindValidation, "rest_ready_timeout_seconds must be between 1 and 300")
	}
	return value, nil
}

func normalizeGatewayCertificateConfig(profileValue, emailValue, tokenValue, tlsMode string) (string, string, string, error) {
	profile := strings.ToLower(strings.TrimSpace(profileValue))
	if profile != "" && profile != "http" && profile != "dns" && profile != "http-dns" {
		return "", "", "", apperror.New(apperror.KindValidation, "acme_profile must be http, dns, http-dns, or empty")
	}
	email := strings.TrimSpace(emailValue)
	token := strings.TrimSpace(tokenValue)
	if profile != "" {
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed.Address != email {
			return "", "", "", apperror.New(apperror.KindValidation, "acme_email must be a valid email address when an ACME profile is selected")
		}
	}
	if profile == "dns" || profile == "http-dns" {
		if token == "" {
			return "", "", "", apperror.New(apperror.KindValidation, "dns_api_token is required for the selected ACME profile")
		}
		if len(token) > 4096 || strings.ContainsAny(token, "\r\n") {
			return "", "", "", apperror.New(apperror.KindValidation, "dns_api_token is invalid")
		}
	} else {
		token = ""
	}
	if strings.EqualFold(strings.TrimSpace(tlsMode), "letsencrypt") && profile != "http" && profile != "http-dns" {
		return "", "", "", apperror.New(apperror.KindValidation, "acme_profile must support HTTP-01 when tls_mode=letsencrypt")
	}
	return profile, email, token, nil
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
