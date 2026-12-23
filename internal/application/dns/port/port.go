package dnsport

import (
	"context"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type ProjectReader interface {
	Project(context.Context, string) (model.Project, error)
	IsProjectMember(context.Context, string, string) (bool, error)
}

type GatewayReader interface {
	GatewayConfigByProject(context.Context, string) (model.GatewayConfig, error)
}

type ConfigStore interface {
	DNSConfigByProject(context.Context, string) (model.ProjectDNSConfig, error)
	UpsertDNSConfig(context.Context, model.ProjectDNSConfig) error
	DeleteDNSConfig(context.Context, string) error
}

type ZoneStore interface {
	ListEnabledZones(context.Context, string) ([]model.ProjectDNSZone, error)
	HasEnabledZone(context.Context, string, string) (bool, error)
	EnableZone(context.Context, string, string, string) error
	DisableZone(context.Context, string, string) error
}

type Provider interface {
	ListZones(context.Context, string) ([]dnsdto.Zone, error)
	Zone(context.Context, string, string) (dnsdto.Zone, error)
	ListRecords(context.Context, string, string, []string, string, int, int) (repository.Page[dnsdto.Record], error)
	CreateRecord(context.Context, string, string, dnsdto.CreateRecordInput) (dnsdto.Record, error)
	DeleteRecord(context.Context, string, string, string) error
	Record(context.Context, string, string, string) (dnsdto.Record, error)
	UpdateRecord(context.Context, string, string, string, string, string, dnsdto.UpdateRecordInput) (dnsdto.Record, error)
}
