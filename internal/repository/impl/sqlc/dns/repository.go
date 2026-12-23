package dnsrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	dnssqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/dns"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.DNSZoneStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *dnssqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *dnssqlc.Queries {
		return dnssqlc.New(dbtx)
	})
}

func (r Repository) ListEnabledZones(ctx context.Context, projectId string) ([]model.ProjectDNSZone, error) {
	rows, err := r.q(ctx).ListProjectDNSZones(ctx, projectId)
	if err != nil {
		return nil, fmt.Errorf("list enabled dns zones for project %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	items := make([]model.ProjectDNSZone, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ProjectDNSZone{
			ProjectId: row.ProjectId,
			ZoneId:    row.ZoneId,
			ZoneName:  row.ZoneName,
			CreatedAt: row.CreatedAt,
		})
	}
	return items, nil
}

func (r Repository) HasEnabledZone(ctx context.Context, projectId, zoneId string) (bool, error) {
	_, err := r.q(ctx).GetProjectDNSZone(ctx, dnssqlc.GetProjectDNSZoneParams{
		ProjectId: projectId,
		ZoneId:    zoneId,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check enabled dns zone %s/%s: %w", projectId, zoneId, sqlcommon.TranslateError(err))
	}
	return true, nil
}

func (r Repository) EnableZone(ctx context.Context, projectId, zoneId, zoneName string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		existing, err := q.GetProjectDNSZone(txCtx, dnssqlc.GetProjectDNSZoneParams{
			ProjectId: projectId,
			ZoneId:    zoneId,
		})
		if err == nil {
			if existing.ZoneName == zoneName {
				return nil
			}
			if _, err := q.UpdateProjectDNSZoneName(txCtx, dnssqlc.UpdateProjectDNSZoneNameParams{
				ZoneName:  zoneName,
				ProjectId: projectId,
				ZoneId:    zoneId,
			}); err != nil {
				return fmt.Errorf("update project dns zone %s/%s: %w", projectId, zoneId, sqlcommon.TranslateWriteError(err))
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("load project dns zone %s/%s: %w", projectId, zoneId, sqlcommon.TranslateError(err))
		}
		if err := q.InsertProjectDNSZone(txCtx, dnssqlc.InsertProjectDNSZoneParams{
			ProjectId: projectId,
			ZoneId:    zoneId,
			ZoneName:  zoneName,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			return fmt.Errorf("insert project dns zone %s/%s: %w", projectId, zoneId, sqlcommon.TranslateWriteError(err))
		}
		return nil
	})
}

func (r Repository) DisableZone(ctx context.Context, projectId, zoneId string) error {
	if err := r.q(ctx).DeleteProjectDNSZone(ctx, dnssqlc.DeleteProjectDNSZoneParams{
		ProjectId: projectId,
		ZoneId:    zoneId,
	}); err != nil {
		return fmt.Errorf("delete project dns zone %s/%s: %w", projectId, zoneId, sqlcommon.TranslateDeleteError(err))
	}
	return nil
}
