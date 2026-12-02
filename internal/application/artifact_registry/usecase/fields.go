package artifactregistrysvc

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	artifactregistrydto "github.com/leoninew/pomelo-orbit/internal/application/artifact_registry/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

var dnsHost = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

const namespaceComponent = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`

var namespacePath = regexp.MustCompile(`^` + namespaceComponent + `(?:/` + namespaceComponent + `)*$`)

func applyFields(item *model.ArtifactRegistry, input artifactregistrydto.UpdateInput) error {
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || utf8.RuneCountInString(name) > 255 {
			return apperror.New(apperror.KindValidation, "Registry name must contain 1 to 255 characters")
		}
		item.Name = name
	}
	if input.Host != nil {
		host := strings.TrimSpace(*input.Host)
		if !validHost(host) {
			return apperror.New(apperror.KindValidation, "Use a fully qualified registry hostname, localhost, an IP address, or a hostname with an explicit port. Do not include a scheme or path.")
		}
		item.Host = host
	}
	if input.Namespace != nil {
		namespace := strings.TrimSpace(*input.Namespace)
		if len(namespace) > 255 || namespace != "" && !namespacePath.MatchString(namespace) {
			return apperror.New(apperror.KindValidation, "Registry namespace must be a lowercase image path without leading or trailing slashes")
		}
		item.Namespace = namespace
	}
	return nil
}

func validHost(host string) bool {
	if len(host) > 255 {
		return false
	}
	if strings.HasPrefix(host, "[") {
		address, suffix, ok := strings.Cut(host[1:], "]")
		ip, err := netip.ParseAddr(address)
		if !ok || err != nil || !ip.Is6() || ip.Zone() != "" {
			return false
		}
		port, hasPort := strings.CutPrefix(suffix, ":")
		return suffix == "" || hasPort && validPort(port)
	}
	hostname, port, hasPort := strings.Cut(host, ":")
	if !hasPort && hostname != "localhost" && !strings.Contains(hostname, ".") {
		return false
	}
	return len(hostname) <= 253 && dnsHost.MatchString(hostname) && (!hasPort || validPort(port))
}

func validPort(port string) bool {
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number > 0
}
