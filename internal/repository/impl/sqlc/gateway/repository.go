package gatewayrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	gatewaysqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/gateway"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.GatewayStore = Repository{}

type Repository struct {
	db        *sql.DB
	secretKey string
}

func NewRepository(db *sql.DB, secretKey string) Repository {
	return Repository{db: db, secretKey: secretKey}
}

func (r Repository) q(ctx context.Context) *gatewaysqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *gatewaysqlc.Queries {
		return gatewaysqlc.New(dbtx)
	})
}

func (r Repository) GatewayConfig(ctx context.Context, applicationId string) (model.GatewayConfig, error) {
	row, err := r.q(ctx).GatewayConfigByApplication(ctx, applicationId)
	if err != nil {
		return model.GatewayConfig{}, fmt.Errorf("load gateway config %s: %w", applicationId, sqlcommon.TranslateError(err))
	}
	return r.gatewayFrom(ctx, row)
}

func (r Repository) GatewayConfigByProject(ctx context.Context, projectId string) (model.GatewayConfig, error) {
	binding, err := r.q(ctx).GatewayBindingByProjectId(ctx, strings.TrimSpace(projectId))
	if err != nil {
		return model.GatewayConfig{}, fmt.Errorf("load gateway binding for project %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	return r.GatewayConfig(ctx, binding)
}

func (r Repository) UpsertGatewayConfig(ctx context.Context, cfg model.GatewayConfig) error {
	encryptedToken := ""
	if cfg.DNSApiToken != "" {
		var err error
		encryptedToken, err = security.EncryptString(r.secretKey, cfg.DNSApiToken)
		if err != nil {
			return fmt.Errorf("encrypt gateway dns_api_token %s: %w", cfg.ApplicationId, err)
		}
	}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		now := time.Now().UTC()
		rows, err := q.UpdateGatewayConfig(txCtx, gatewaysqlc.UpdateGatewayConfigParams{
			RestApiUrl:              cfg.RestApiUrl,
			RestApiHostUrl:          cfg.RestApiHostUrl,
			RestReadyTimeoutSeconds: int64(cfg.RestReadyTimeoutSeconds),
			InternalDomain:          cfg.InternalDomain,
			ExternalDomain:          cfg.ExternalDomain,
			DefaultEntrypoint:       cfg.DefaultEntrypoint,
			TlsMode:                 cfg.TLSMode,
			AcmeProfile:             cfg.AcmeProfile,
			AcmeEmail:               cfg.AcmeEmail,
			DnsApiToken:             encryptedToken,
			UpdatedAt:               now,
			ApplicationId:           cfg.ApplicationId,
		})
		if err != nil {
			return fmt.Errorf("update gateway config %s: %w", cfg.ApplicationId, sqlcommon.TranslateError(err))
		}
		if rows > 0 {
			return nil
		}
		createdAt, updatedAt := cfg.CreatedAt, cfg.UpdatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		if updatedAt.IsZero() {
			updatedAt = now
		}
		if err := q.InsertGatewayConfig(txCtx, gatewaysqlc.InsertGatewayConfigParams{
			ApplicationId:           cfg.ApplicationId,
			RestApiUrl:              cfg.RestApiUrl,
			RestApiHostUrl:          cfg.RestApiHostUrl,
			RestReadyTimeoutSeconds: int64(cfg.RestReadyTimeoutSeconds),
			InternalDomain:          cfg.InternalDomain,
			ExternalDomain:          cfg.ExternalDomain,
			DefaultEntrypoint:       cfg.DefaultEntrypoint,
			TlsMode:                 cfg.TLSMode,
			AcmeProfile:             cfg.AcmeProfile,
			AcmeEmail:               cfg.AcmeEmail,
			DnsApiToken:             encryptedToken,
			CreatedAt:               createdAt,
			UpdatedAt:               updatedAt,
		}); err != nil {
			return fmt.Errorf("insert gateway config %s: %w", cfg.ApplicationId, sqlcommon.TranslateError(err))
		}
		return nil
	})
}

func (r Repository) ReplaceGatewayVersionBindings(ctx context.Context, applicationId string, bindings []model.GatewayVersionBinding) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteGatewayVersionBindings(txCtx, applicationId); err != nil {
			return fmt.Errorf("delete gateway version bindings %s: %w", applicationId, sqlcommon.TranslateError(err))
		}
		for _, binding := range bindings {
			if err := q.InsertGatewayVersionBinding(txCtx, gatewaysqlc.InsertGatewayVersionBindingParams{
				ApplicationId: applicationId,
				Profile:       binding.Profile,
				VersionId:     binding.VersionId,
			}); err != nil {
				return fmt.Errorf("insert gateway version binding %s/%s: %w", applicationId, binding.Profile, sqlcommon.TranslateError(err))
			}
		}
		return nil
	})
}

func (r Repository) DeleteGatewayConfig(ctx context.Context, applicationId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteGatewayVersionBindings(txCtx, applicationId); err != nil {
			return fmt.Errorf("delete gateway version bindings %s: %w", applicationId, sqlcommon.TranslateDeleteError(err))
		}
		if err := q.DeleteGatewayConfig(txCtx, applicationId); err != nil {
			return fmt.Errorf("delete gateway config %s: %w", applicationId, sqlcommon.TranslateDeleteError(err))
		}
		return nil
	})
}

func (r Repository) gatewayFrom(ctx context.Context, row gatewaysqlc.GatewayConfig) (model.GatewayConfig, error) {
	bindings, err := r.q(ctx).GatewayVersionBindingsByApplication(ctx, row.ApplicationId)
	if err != nil {
		return model.GatewayConfig{}, fmt.Errorf("load gateway version bindings %s: %w", row.ApplicationId, sqlcommon.TranslateError(err))
	}
	dnsApiToken := ""
	if row.DnsApiToken != "" {
		var err error
		dnsApiToken, err = security.DecryptString(r.secretKey, row.DnsApiToken)
		if err != nil {
			return model.GatewayConfig{}, fmt.Errorf("decrypt gateway dns_api_token %s: %w", row.ApplicationId, err)
		}
	}
	result := model.GatewayConfig{
		ApplicationId:           row.ApplicationId,
		RestApiUrl:              row.RestApiUrl,
		RestApiHostUrl:          row.RestApiHostUrl,
		RestReadyTimeoutSeconds: int(row.RestReadyTimeoutSeconds),
		InternalDomain:          row.InternalDomain,
		ExternalDomain:          row.ExternalDomain,
		DefaultEntrypoint:       row.DefaultEntrypoint,
		TLSMode:                 row.TlsMode,
		AcmeProfile:             row.AcmeProfile,
		AcmeEmail:               row.AcmeEmail,
		DNSApiToken:             dnsApiToken,
		VersionBindings:         make([]model.GatewayVersionBinding, 0, len(bindings)),
		NetworkName:             model.GatewayNetworkName(),
		CreatedAt:               row.CreatedAt,
		UpdatedAt:               row.UpdatedAt,
	}
	for _, binding := range bindings {
		result.VersionBindings = append(result.VersionBindings, model.GatewayVersionBinding{
			Profile: binding.Profile, VersionId: binding.VersionId,
		})
	}
	serviceCode, err := r.q(ctx).GatewayRuntimeServiceCode(ctx, row.ApplicationId)
	if err == nil {
		result.RuntimeServiceCode = serviceCode.Code
		result.RuntimeDirectory = serviceCode.RuntimeDirectory
		result.RuntimeTargetRevision = serviceCode.RuntimeTargetRevision
	} else if !errors.Is(err, sql.ErrNoRows) {
		return model.GatewayConfig{}, fmt.Errorf("load gateway service code %s: %w", row.ApplicationId, sqlcommon.TranslateError(err))
	}
	return result, nil
}
