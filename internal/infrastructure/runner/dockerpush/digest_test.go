package dockerpush

import (
	"strings"
	"testing"
)

func TestDigestUsesTaggedManifestReceipt(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	result, err := Digest("layer: Pushed\r\nrun-123: digest: "+digest+" size: 1723\r\n", "run-123")
	if err != nil || result != digest {
		t.Fatalf("receipt: got %q, %v", result, err)
	}
}
