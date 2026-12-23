package dnsrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	dnssqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/dns"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var (
	_ repository.DNSConfigStore = Repository{}
	_ repository.DNSZoneStore   = Repository{}
)

type Repository struct {
	db        *sql.DB
	secretKey string
}

func NewRepository(db *sql.DB, secretKey string) Repository {
	return Repository{db: db, secretKey: secretKey}
}

func (r Repository) q(ctx context.Context) *dnssqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *dnssqlc.Queries {
		return dnssqlc.New(dbtx)
	})
}

func (r Repository) DNSConfigByProject(ctx context.Context, projectId string) (model.ProjectDNSConfig, error) {
	row, err := r.q(ctx).GetProjectDNSConfig(ctx, projectId)
	if err != nil {
		return model.ProjectDNSConfig{}, fmt.Errorf("load project dns config %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	apiToken := ""
	if row.ApiToken != "" {
		apiToken, err = security.DecryptString(r.secretKey, row.ApiToken)
		if err != nil {
			return model.ProjectDNSConfig{}, fmt.Errorf("decrypt project dns api_token %s: %w", projectId, err)
		}
	}
	return model.ProjectDNSConfig{
		ProjectId: row.ProjectId,
		Provider:  row.Provider,
		ApiToken:  apiToken,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (r Repository) UpsertDNSConfig(ctx context.Context, cfg model.ProjectDNSConfig) error {
	encryptedToken := ""
	if cfg.ApiToken != "" {
		var err error
		encryptedToken, err = security.EncryptString(r.secretKey, cfg.ApiToken)
		if err != nil {
			return fmt.Errorf("encrypt project dns api_token %s: %w", cfg.ProjectId, err)
		}
	}
	provider := cfg.Provider
	if provider == "" {
		provider = "cloudflare"
	}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		now := time.Now().UTC()
		_, err := q.GetProjectDNSConfig(txCtx, cfg.ProjectId)
		if err == nil {
			if _, err := q.UpdateProjectDNSConfig(txCtx, dnssqlc.UpdateProjectDNSConfigParams{
				Provider:  provider,
				ApiToken:  encryptedToken,
				UpdatedAt: now,
				ProjectId: cfg.ProjectId,
			}); err != nil {
				return fmt.Errorf("update project dns config %s: %w", cfg.ProjectId, sqlcommon.TranslateWriteError(err))
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("load project dns config %s: %w", cfg.ProjectId, sqlcommon.TranslateError(err))
		}
		createdAt, updatedAt := cfg.CreatedAt, cfg.UpdatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		if updatedAt.IsZero() {
			updatedAt = now
		}
		if err := q.InsertProjectDNSConfig(txCtx, dnssqlc.InsertProjectDNSConfigParams{
			ProjectId: cfg.ProjectId,
			Provider:  provider,
			ApiToken:  encryptedToken,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}); err != nil {
			return fmt.Errorf("insert project dns config %s: %w", cfg.ProjectId, sqlcommon.TranslateWriteError(err))
		}
		return nil
	})
}

func (r Repository) DeleteDNSConfig(ctx context.Context, projectId string) error {
	if err := r.q(ctx).DeleteProjectDNSConfig(ctx, projectId); err != nil {
		return fmt.Errorf("delete project dns config %s: %w", projectId, sqlcommon.TranslateDeleteError(err))
	}
	return nil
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
