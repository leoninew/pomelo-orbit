package model

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strings"
	"time"
)

const (
	RouteSyncStatusNotSynced = "not_synced"
	RouteSyncStatusPending   = "pending"
	RouteSyncStatusSynced    = "synced"
)

type RouteCertificateSummary struct {
	Subject       string
	DNSNames      []string
	Issuer        string
	NotBefore     time.Time
	NotAfter      time.Time
	Expired       bool
	MatchesDomain bool
}

// RouteView adds current target service and derived display metadata to a stored Route.
// Display metadata is kept outside Route and its publication revisions.
type RouteView struct {
	Route
	ServiceCode *string
	SyncStatus  string
	CertSummary *RouteCertificateSummary
}

type Route struct {
	Id                    string     `db:"id"`
	ProjectId             *string    `db:"project_id"`
	Name                  string     `db:"name"`
	Protocol              string     `db:"protocol"`
	Domain                string     `db:"domain"`
	PathPrefix            string     `db:"path_prefix"`
	StripPrefix           bool       `db:"strip_prefix"`
	TargetUrl             string     `db:"target_url"`
	ListenPort            *int       `db:"listen_port"`
	ServiceId             *string    `db:"service_id"`
	ComponentName         *string    `db:"component_name"`
	EndpointProtocol      *string    `db:"endpoint_protocol"`
	EndpointContainerPort *int       `db:"endpoint_container_port"`
	TargetAddress         string     `db:"-"`
	TargetPort            int        `db:"-"`
	Enabled               bool       `db:"enabled"`
	HTTPSEnabled          bool       `db:"https_enabled"`
	CertPEM               *string    `db:"cert_pem"`
	CertKey               *string    `db:"cert_key" json:"-"`
	CertType              string     `db:"cert_type"`
	AcmeChallenge         string     `db:"acme_challenge"`
	SyncedConfigHash      string     `db:"synced_config_hash"`
	Revision              int64      `db:"revision"`
	SyncedAt              *time.Time `db:"synced_at"`
	GatewayApplicationId  string     `db:"-"`
	HTTP01Available       bool       `db:"-"`
	DNS01Available        bool       `db:"-"`
	ACMEChallengeHint     string     `db:"-"`
	CreatedAt             time.Time  `db:"created_at"`
	UpdatedAt             time.Time  `db:"updated_at"`
}

// RouteConfigHash hashes all Route fields that affect the published Traefik configuration.
func RouteConfigHash(route Route) string {
	managed := route.ServiceId != nil || route.ComponentName != nil || route.EndpointProtocol != nil || route.EndpointContainerPort != nil
	targetUrl := route.TargetUrl
	if managed {
		targetUrl = ""
	}
	var certDigest string
	if route.CertPEM != nil || route.CertKey != nil {
		var pemValue, keyValue string
		if route.CertPEM != nil {
			pemValue = *route.CertPEM
		}
		if route.CertKey != nil {
			keyValue = *route.CertKey
		}
		sum := sha256.Sum256([]byte(pemValue + "\x00" + keyValue))
		certDigest = hex.EncodeToString(sum[:])
	}
	payload := struct {
		Name                  string  `json:"name"`
		Protocol              string  `json:"protocol"`
		Domain                string  `json:"domain"`
		PathPrefix            string  `json:"path_prefix"`
		StripPrefix           bool    `json:"strip_prefix"`
		TargetUrl             string  `json:"target_url"`
		ListenPort            *int    `json:"listen_port"`
		ServiceId             *string `json:"service_id"`
		ComponentName         *string `json:"component_name"`
		EndpointProtocol      *string `json:"endpoint_protocol"`
		EndpointContainerPort *int    `json:"endpoint_container_port"`
		Enabled               bool    `json:"enabled"`
		HTTPSEnabled          bool    `json:"https_enabled"`
		CertType              string  `json:"cert_type"`
		AcmeChallenge         string  `json:"acme_challenge"`
		CertDigest            string  `json:"cert_digest"`
	}{
		Name:                  route.Name,
		Protocol:              route.Protocol,
		Domain:                route.Domain,
		PathPrefix:            route.PathPrefix,
		StripPrefix:           route.StripPrefix,
		TargetUrl:             targetUrl,
		ListenPort:            route.ListenPort,
		ServiceId:             route.ServiceId,
		ComponentName:         route.ComponentName,
		EndpointProtocol:      route.EndpointProtocol,
		EndpointContainerPort: route.EndpointContainerPort,
		Enabled:               route.Enabled,
		HTTPSEnabled:          route.HTTPSEnabled,
		CertType:              route.CertType,
		AcmeChallenge:         route.AcmeChallenge,
		CertDigest:            certDigest,
	}
	encoded, _ := json.Marshal(payload)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// RouteSyncStatus derives the persistent sync status from the stored baseline hash.
func RouteSyncStatus(route Route) string {
	if route.SyncedConfigHash == "" {
		return RouteSyncStatusNotSynced
	}
	if route.SyncedConfigHash == RouteConfigHash(route) {
		return RouteSyncStatusSynced
	}
	return RouteSyncStatusPending
}

// ParseCertificateSummary parses the first X.509 certificate block from PEM without remote I/O.
func ParseCertificateSummary(certPEM *string, domain string, now time.Time) *RouteCertificateSummary {
	if certPEM == nil || strings.TrimSpace(*certPEM) == "" {
		return nil
	}
	remaining := []byte(*certPEM)
	for {
		block, rest := pem.Decode(remaining)
		if block == nil {
			return nil
		}
		if block.Type == "CERTIFICATE" {
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return nil
			}
			dnsNames := append([]string(nil), cert.DNSNames...)
			if dnsNames == nil {
				dnsNames = []string{}
			}
			trimmedDomain := strings.TrimSpace(domain)
			return &RouteCertificateSummary{
				Subject:       cert.Subject.String(),
				DNSNames:      dnsNames,
				Issuer:        cert.Issuer.String(),
				NotBefore:     cert.NotBefore.UTC(),
				NotAfter:      cert.NotAfter.UTC(),
				Expired:       now.UTC().After(cert.NotAfter),
				MatchesDomain: trimmedDomain != "" && cert.VerifyHostname(trimmedDomain) == nil,
			}
		}
		if len(rest) == len(remaining) {
			return nil
		}
		remaining = rest
	}
}

// HTTPRouteMatchRule builds the Traefik HTTP router rule expression.
func HTTPRouteMatchRule(domain, pathPrefix string) string {
	rule := "Host(`" + domain + "`)"
	if pathPrefix != "" && pathPrefix != "/" {
		rule += " && PathPrefix(`" + pathPrefix + "`)"
	}
	return rule
}

// RouteStripPrefixMiddlewareName returns the Traefik HTTP middleware name for stripping a Route path prefix.
func RouteStripPrefixMiddlewareName(routeCode string) string {
	return GatewayRouteResourceName(routeCode) + "-strip-prefix"
}

// RouteCertResolver returns the Traefik ACME resolver name for the given challenge.
func RouteCertResolver(acmeChallenge string) string {
	if acmeChallenge == "dns" {
		return "letsencrypt-dns"
	}
	return "letsencrypt"
}
