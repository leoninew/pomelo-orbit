package sshrunner

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadLimitedFileEnforcesMaxSize(t *testing.T) {
	withinLimit, err := readLimitedFile(bytes.NewReader([]byte("hello world")), 11)
	if err != nil {
		t.Fatalf("readLimitedFile within limit error = %v", err)
	}
	if string(withinLimit) != "hello world" {
		t.Fatalf("readLimitedFile within limit = %q, want %q", withinLimit, "hello world")
	}

	_, err = readLimitedFile(strings.NewReader("hello world!"), 11)
	if err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Fatalf("readLimitedFile over limit error = %v, want size limit error", err)
	}
}
