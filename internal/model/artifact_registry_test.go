package model

import (
	"testing"
)

func TestNormalizedRegistryHostAndPrefix(t *testing.T) {
	if got := NormalizedRegistryHost("  INDEX.DOCKER.IO "); got != "docker.io" {
		t.Fatalf("NormalizedRegistryHost(index.docker.io) = %q, want docker.io", got)
	}
	if got := NormalizedRegistryHost("Registry.Example.Test:5000"); got != "registry.example.test:5000" {
		t.Fatalf("NormalizedRegistryHost(mixed) = %q", got)
	}
	if got := RegistryImagePrefix("Registry.Example.Test:5000", "team/app"); got != "registry.example.test:5000/team/app/" {
		t.Fatalf("RegistryImagePrefix = %q", got)
	}
	if got := RegistryImagePrefix("ghcr.io", ""); got != "ghcr.io/" {
		t.Fatalf("RegistryImagePrefix(empty ns) = %q", got)
	}
}

func TestValidateImageMatchesRegistry(t *testing.T) {
	teamReg := ArtifactRegistry{Host: "registry.example.test:5000", Namespace: "team/sub"}
	dockerReg := ArtifactRegistry{Host: "index.docker.io", Namespace: ""}

	for _, valid := range []struct {
		image string
		reg   ArtifactRegistry
	}{
		{"registry.example.test:5000/team/sub/api:v1", teamReg},
		{"REGISTRY.EXAMPLE.TEST:5000/team/sub/svc/api@sha256:abcdef", teamReg},
		{"docker.io/library/nginx:latest", dockerReg},
		{"index.docker.io/org/app:1.0", dockerReg},
	} {
		if err := ValidateImageMatchesRegistry(valid.image, valid.reg); err != nil {
			t.Errorf("ValidateImageMatchesRegistry(%q, %+v) unexpected error: %v", valid.image, valid.reg, err)
		}
	}

	for _, invalid := range []struct {
		image string
		reg   ArtifactRegistry
	}{
		{"", teamReg},
		{"nginx:latest", dockerReg},
		{"other.example.test/team/sub/api:v1", teamReg},
		{"registry.example.test:5000/team/api:v1", teamReg},
		{"registry.example.test:5000/team/sub/:v1", teamReg},
		{"registry.example.test:5000/team/sub/api :v1", teamReg},
		{"registry.example.test:5000/team/sub2/api:v1", teamReg},
	} {
		if err := ValidateImageMatchesRegistry(invalid.image, invalid.reg); err == nil {
			t.Errorf("ValidateImageMatchesRegistry(%q, %+v) expected error, got nil", invalid.image, invalid.reg)
		}
	}
}
