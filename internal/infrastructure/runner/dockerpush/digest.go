package dockerpush

import (
	"fmt"
	"regexp"
	"strings"
)

var receipt = regexp.MustCompile(`^([^[:space:]]+): digest: (sha256:[0-9a-f]{64}) size: [0-9]+$`)

func Digest(output, tag string) (string, error) {
	var digest string
	for _, line := range strings.Split(output, "\n") {
		match := receipt.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil || match[1] != tag {
			continue
		}
		if digest != "" && digest != match[2] {
			return "", fmt.Errorf("docker push returned conflicting digests for tag %s", tag)
		}
		digest = match[2]
	}
	if digest == "" {
		return "", fmt.Errorf("docker push did not return a manifest digest for tag %s", tag)
	}
	return digest, nil
}
