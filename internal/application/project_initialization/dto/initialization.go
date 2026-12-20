package dto

import (
	"time"

	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
)

const (
	StatusNeedsEnvironment = "needs_environment"
	StatusNeedsGateway     = "needs_gateway"
	StatusReady            = "ready"
)

type Defaults struct {
	LocalWorkspaceRoot      string
	Image                   string
	RestApiUrl              string
	RestApiHostUrl          string
	RestReadyTimeoutSeconds int
	InternalDomain          string
	ExternalDomain          string
	DefaultEntrypoint       string
	TLSMode                 string
	AcmeProfile             string
	AcmeEmail               string
	HasDefaultDNSApiToken   bool
	LocalNodeId             string
	LocalPlatform           string
	LocalHost               string
	LocalUsername           string
}

type StatusView struct {
	Status      string
	Defaults    Defaults
	Environment *environmentdto.View
	Gateway     *gatewaydto.GatewayView
}

type SaveEnvironmentInput struct {
	TargetType    string
	Platform      string
	WorkspaceRoot string
	AccessName    string
	SSH           *environmentdto.SSHAccessInput
}

type SSHCommandView struct {
	Status       StatusView
	PublicKey    string
	KeyCreatedAt time.Time
	SourceHost   string
}

type CreateGatewayInput struct {
	Image                   string
	RestApiUrl              string
	RestApiHostUrl          string
	RestReadyTimeoutSeconds int
	InternalDomain          string
	ExternalDomain          string
	DefaultEntrypoint       string
	TLSMode                 string
	AcmeProfile             string
	AcmeEmail               string
	DNSApiToken             string
	UseDefaultDNSApiToken   bool
}
