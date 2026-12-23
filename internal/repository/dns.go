package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// DNSZoneStore persists per-project enabled Cloudflare DNS zone whitelists.
type DNSZoneStore interface {
	ListEnabledZones(ctx context.Context, projectId string) ([]model.ProjectDNSZone, error)
	HasEnabledZone(ctx context.Context, projectId, zoneId string) (bool, error)
	EnableZone(ctx context.Context, projectId, zoneId, zoneName string) error
	DisableZone(ctx context.Context, projectId, zoneId string) error
}
