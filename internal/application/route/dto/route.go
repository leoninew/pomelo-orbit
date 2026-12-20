package dto

import (
	"time"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type RouteCreateInput struct {
	Name                  string
	Protocol              string
	Domain                string
	PathPrefix            string
	StripPrefix           bool
	TargetUrl             string
	ListenPort            *int
	ServiceId             string
	ComponentName         string
	EndpointProtocol      string
	EndpointContainerPort *int
	Enabled               bool
	HTTPSMode             string
	PEMContent            string
}

// RouteDefinitionInput is a complete Route configuration for internal
// workflows. Storage and Project identity are assigned by the Route domain.
type RouteDefinitionInput struct {
	Route            model.Route
	EncryptedCertKey string `json:"encrypted_cert_key,omitempty"`
}

type RouteUpdateInput struct {
	Name                  *string
	Protocol              *string
	Domain                *string
	PathPrefix            *string
	StripPrefix           *bool
	TargetUrl             *string
	ListenPort            *int
	ServiceId             *string
	ComponentName         *string
	EndpointProtocol      *string
	EndpointContainerPort *int
	Enabled               *bool
	HTTPSMode             *string
	PEMContent            *string
	RegenerateCert        *bool
}

type RouteSyncConfirmInput struct {
	RouteId         string
	BusinessHash    string
	PublicationHash string
	ForceOverwrite  bool
}

type RouteSyncPreviewInput struct {
	RouteId         string
	OrphanRouteName string
}

type RouteSyncResult struct {
	RouteId                 string `json:"route_id"`
	RouteName               string `json:"route_name"`
	OperationId             string `json:"operation_id"`
	Code                    string `json:"code"`
	Error                   string `json:"error"`
	FileCommit              string `json:"file_commit"`
	ConfigurationMatch      string `json:"configuration_match"`
	CertificateVerification string `json:"certificate_verification"`
	Recovery                string `json:"recovery"`
	Cleanup                 string `json:"cleanup"`
}

type RouteSyncConfirmResult struct {
	Code   string          `json:"code"`
	Result RouteSyncResult `json:"result"`
}

type RouteSyncPlanItem struct {
	RouteId             string         `json:"route_id"`
	RouteName           string         `json:"route_name"`
	Action              string         `json:"action"`
	Rule                *RouteSyncRule `json:"rule"`
	CertType            string         `json:"cert_type"`
	AcmeChallenge       string         `json:"acme_challenge"`
	BusinessHash        string         `json:"business_hash"`
	PublicationHash     string         `json:"publication_hash"`
	ExternalFileChanged bool           `json:"external_file_changed"`
}

type RouteSyncRule struct {
	Protocol string `json:"protocol"`
	Match    string `json:"match"`
	Target   string `json:"target"`
}

type RouteSyncPreview struct {
	Item RouteSyncPlanItem
}

type RouteStatusCheckItem struct {
	RouteId         string   `json:"route_id"`
	RouteName       string   `json:"route_name"`
	Protocol        string   `json:"protocol"`
	RecordedEnabled bool     `json:"recorded_enabled"`
	SyncStatus      string   `json:"sync_status"`
	RuntimeStatus   string   `json:"runtime_status"`
	ExpectedRule    string   `json:"expected_rule"`
	ObservedRule    string   `json:"observed_rule"`
	Differences     []string `json:"differences"`
}

type RouteStatusCheckResult struct {
	CheckedAt time.Time              `json:"checked_at"`
	Items     []RouteStatusCheckItem `json:"items"`
}

// TraefikConfigView is the application-layer dashboard route state (not an API DTO).
type TraefikConfigView struct {
	DashboardDomain   string
	HTTPSEnabled      bool
	InternalDomain    string
	ExternalDomain    string
	HTTP01Available   bool
	DNS01Available    bool
	ACMEChallengeHint string
}
