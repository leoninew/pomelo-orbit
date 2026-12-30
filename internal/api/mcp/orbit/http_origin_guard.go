package orbit

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type httpOriginGuard struct {
	allowedPublicScheme   string
	allowedPublicHostPort string
	allowedPublicOrigin   string
	allowedOrigins        map[string]struct{}
}

func newHTTPOriginGuard(allowedPublicURL string, allowedOrigins []string) (httpOriginGuard, error) {
	guard := httpOriginGuard{
		allowedOrigins: make(map[string]struct{}, len(allowedOrigins)),
	}
	if trimmed := strings.TrimSpace(allowedPublicURL); trimmed != "" {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Opaque != "" || parsed.User != nil {
			return httpOriginGuard{}, fmt.Errorf("invalid allowed_public_url %q", allowedPublicURL)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return httpOriginGuard{}, fmt.Errorf("allowed_public_url must use http or https: %q", allowedPublicURL)
		}
		hostPort, ok := canonicalHostPort(parsed.Host, scheme)
		if !ok {
			return httpOriginGuard{}, fmt.Errorf("invalid host in allowed_public_url %q", allowedPublicURL)
		}
		guard.allowedPublicScheme = scheme
		guard.allowedPublicHostPort = hostPort
		guard.allowedPublicOrigin = scheme + "://" + hostPort
	}
	for _, raw := range allowedOrigins {
		trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
		if trimmed == "" {
			continue
		}
		origin, _, _, ok := parseCanonicalOrigin(trimmed)
		if !ok {
			return httpOriginGuard{}, fmt.Errorf("invalid allowed origin %q", raw)
		}
		guard.allowedOrigins[origin] = struct{}{}
	}
	return guard, nil
}

func (g httpOriginGuard) allowHost(req *http.Request) bool {
	localAddr, ok := req.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || localAddr == nil || !isLoopbackLocalAddr(localAddr.String()) {
		return true
	}
	if isLoopbackRequestHost(req.Host) {
		return true
	}
	if g.allowedPublicHostPort != "" {
		if reqHostPort, ok := canonicalHostPort(req.Host, g.allowedPublicScheme); ok && reqHostPort == g.allowedPublicHostPort {
			return true
		}
	}
	return false
}

func (g httpOriginGuard) allowOrigin(req *http.Request) bool {
	origins := req.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) > 1 {
		return false
	}
	raw := strings.TrimRight(strings.TrimSpace(origins[0]), "/")
	if raw == "" {
		return false
	}
	origin, scheme, hostPort, ok := parseCanonicalOrigin(raw)
	if !ok {
		return false
	}
	if _, allowed := g.allowedOrigins[origin]; allowed {
		return true
	}

	reqScheme := "http"
	if req.TLS != nil {
		reqScheme = "https"
	}
	if scheme == reqScheme {
		reqHostPort, ok := canonicalHostPort(req.Host, reqScheme)
		return ok && hostPort == reqHostPort
	}
	if req.TLS == nil && g.allowedPublicOrigin != "" && origin == g.allowedPublicOrigin {
		reqHostPort, ok := canonicalHostPort(req.Host, scheme)
		return ok && reqHostPort == g.allowedPublicHostPort
	}
	return false
}

func isLoopbackLocalAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = strings.Trim(addr, "[]")
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func isLoopbackRequestHost(hostPort string) bool {
	normalized, ok := canonicalHostPort(hostPort, "http")
	if !ok {
		return false
	}
	host, _, err := net.SplitHostPort(normalized)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

func parseCanonicalOrigin(raw string) (origin string, scheme string, hostPort string, ok bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", "", false
	}
	scheme = strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", "", false
	}
	hostPort, ok = canonicalHostPort(parsed.Host, scheme)
	if !ok {
		return "", "", "", false
	}
	return scheme + "://" + hostPort, scheme, hostPort, true
}

func canonicalHostPort(hostPort string, scheme string) (string, bool) {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return "", false
	}
	defaultPort := "80"
	if scheme == "https" {
		defaultPort = "443"
	}

	var host, port string
	switch {
	case strings.HasPrefix(hostPort, "["):
		if strings.HasSuffix(hostPort, "]") {
			host = hostPort[1 : len(hostPort)-1]
			if _, err := netip.ParseAddr(host); err != nil {
				return "", false
			}
			port = defaultPort
		} else {
			var err error
			host, port, err = net.SplitHostPort(hostPort)
			if err != nil {
				return "", false
			}
			if _, err := netip.ParseAddr(host); err != nil {
				return "", false
			}
		}
	case strings.Contains(hostPort, ":"):
		var err error
		host, port, err = net.SplitHostPort(hostPort)
		if err != nil {
			return "", false
		}
	default:
		host = hostPort
		port = defaultPort
	}

	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || !isValidHostToken(host) {
		return "", false
	}
	if port == "" {
		port = defaultPort
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return "", false
	}
	return net.JoinHostPort(host, strconv.Itoa(portNum)), true
}

func isValidHostToken(host string) bool {
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("/?#@\\*", r) {
			return false
		}
	}
	return true
}
