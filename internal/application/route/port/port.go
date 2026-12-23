package port

import (
	"context"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type SyncTimeouts struct {
	GatewayLock        time.Duration
	StateLoad          time.Duration
	FilePublication    time.Duration
	ApiRequest         time.Duration
	Reload             time.Duration
	ConfigurationMatch time.Duration
	Recovery           time.Duration
}

// RouteConfigPublisher publishes independently owned Route files.
type RouteConfigPublisher interface {
	LockGateway(context.Context, string) (func(), error)
	OpenSession(context.Context, string) (context.Context, func(), error)
	InspectPublication(context.Context, string, model.GatewayConfig, model.Route) (*Publication, error)
	// FindPublicationOwners inspects only files belonging to the requested names,
	// including previous names retained by interrupted publications.
	FindPublicationOwners(context.Context, string, model.GatewayConfig, []string) (map[string][]Publication, error)
	PublishRoute(context.Context, string, model.GatewayConfig, model.Route, string, bool) (PublicationResult, error)
	ValidateGateway(context.Context, string, model.GatewayConfig, []model.Route) (string, error)
}

type Publication struct {
	Route                     model.Route  `json:"route"`
	Fingerprint               string       `json:"fingerprint"`
	CertificateRevision       string       `json:"certificate_revision"`
	CertificateFingerprint    string       `json:"certificate_fingerprint"`
	OperationId               string       `json:"operation_id"`
	Phase                     string       `json:"phase"`
	PreviousFingerprint       string       `json:"previous_fingerprint"`
	Previous                  *Publication `json:"previous,omitempty"`
	TargetRevision            string       `json:"target_revision"`
	GatewayApplicationId      string       `json:"gateway_application_id"`
	ActualFingerprint         string       `json:"actual_fingerprint"`
	ActualCertificateRevision string       `json:"actual_certificate_revision"`
}

type PublicationResult struct {
	OperationId             string
	FileCommit              string
	ConfigurationMatch      string
	CertificateVerification string
	Recovery                string
	Cleanup                 string
}

type RouteCertificateGenerator interface {
	Generate(ctx context.Context, domain string) (string, string, error)
}

// TraefikRouter is the router data exposed by the Traefik integration.
type TraefikRouter struct {
	Name        string
	Protocol    string
	Provider    string
	Status      string
	Rule        string
	Service     string
	Entrypoints []string
	Middlewares []string
	TLS         bool
	TLSConfig   string
}

type TraefikHTTPMiddleware struct {
	Name                string
	Provider            string
	Status              string
	Type                string
	StripPrefixPrefixes []string
}

type TraefikService struct {
	Name     string
	Provider string
	Status   string
	Protocol string
	Servers  []string
}

type TraefikRouterClient interface {
	ListRouters(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]TraefikRouter, error)
	ListServices(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]TraefikService, error)
	ListHTTPMiddlewares(ctx context.Context, projectId string, gateway model.GatewayConfig) ([]TraefikHTTPMiddleware, error)
	// TraefikUnavailableMessage reports the safe access context for a failed
	// Traefik REST request. Other errors, including configuration and response
	// decoding failures, must return ok=false.
	TraefikUnavailableMessage(err error) (message string, ok bool)
}

// DNSConfigReader reads project-scoped DNS credentials to determine DNS-01 availability.
type DNSConfigReader interface {
	DNSConfigByProject(ctx context.Context, projectId string) (model.ProjectDNSConfig, error)
}
