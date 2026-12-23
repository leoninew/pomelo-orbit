package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
)

type secretRow struct {
	id    string
	value string
}

// BackfillEncryptedSecrets idempotently encrypts legacy plaintext project_dns_config.api_token
// and route.cert_key values using Fernet, and strips legacy gateway_config.DNSApiToken entries
// from deployment.options_json. It fails fast if an existing Fernet token cannot be decrypted
// with secretKey so a wrong key never double-encrypts stored secrets.
func BackfillEncryptedSecrets(ctx context.Context, database *sql.DB, secretKey string, logger *slog.Logger) error {
	if database == nil {
		return fmt.Errorf("backfill encrypted secrets: database is nil")
	}
	if err := security.ValidateFernetKey(secretKey); err != nil {
		return fmt.Errorf("backfill encrypted secrets: %w", err)
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("backfill encrypted secrets: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	dnsUpdated, err := backfillEncryptedColumn(
		ctx, tx, secretKey,
		"project_dns_config", "project_id", "api_token",
		"SELECT project_id, api_token FROM project_dns_config WHERE api_token <> ''",
		"UPDATE project_dns_config SET api_token = ? WHERE project_id = ?",
	)
	if err != nil {
		return err
	}
	routeUpdated, err := backfillEncryptedColumn(
		ctx, tx, secretKey,
		"route", "id", "cert_key",
		"SELECT id, cert_key FROM route WHERE cert_key IS NOT NULL AND cert_key <> ''",
		"UPDATE route SET cert_key = ? WHERE id = ?",
	)
	if err != nil {
		return err
	}
	deploymentUpdated, err := stripLegacyDeploymentGatewayTokens(ctx, tx, logger)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("backfill encrypted secrets: commit: %w", err)
	}
	if logger != nil && (dnsUpdated > 0 || routeUpdated > 0 || deploymentUpdated > 0) {
		logger.Info("backfill encrypted secrets complete",
			"dns_configs_encrypted", dnsUpdated,
			"routes_encrypted", routeUpdated,
			"deployments_sanitized", deploymentUpdated,
		)
	}
	return nil
}

func backfillEncryptedColumn(
	ctx context.Context,
	tx *sql.Tx,
	secretKey string,
	table string,
	idColumn string,
	secretColumn string,
	selectSQL string,
	updateSQL string,
) (int, error) {
	rows, err := tx.QueryContext(ctx, selectSQL)
	if err != nil {
		return 0, fmt.Errorf("backfill %s.%s: query: %w", table, secretColumn, err)
	}
	var items []secretRow
	for rows.Next() {
		var item secretRow
		if err := rows.Scan(&item.id, &item.value); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("backfill %s.%s: scan: %w", table, secretColumn, err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("backfill %s.%s: iterate: %w", table, secretColumn, err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("backfill %s.%s: close rows: %w", table, secretColumn, err)
	}

	updated := 0
	for _, item := range items {
		if _, err := security.DecryptString(secretKey, item.value); err == nil {
			continue
		} else if security.IsFernetToken(item.value) {
			return 0, fmt.Errorf("backfill %s.%s: %s=%s cannot be decrypted with current jwt.secret_key: %w", table, secretColumn, idColumn, item.id, err)
		}
		encrypted, err := security.EncryptString(secretKey, item.value)
		if err != nil {
			return 0, fmt.Errorf("backfill %s.%s: encrypt %s=%s: %w", table, secretColumn, idColumn, item.id, err)
		}
		if _, err := tx.ExecContext(ctx, updateSQL, encrypted, item.id); err != nil {
			return 0, fmt.Errorf("backfill %s.%s: update %s=%s: %w", table, secretColumn, idColumn, item.id, err)
		}
		updated++
	}
	return updated, nil
}

func stripLegacyDeploymentGatewayTokens(ctx context.Context, tx *sql.Tx, logger *slog.Logger) (int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id, options_json FROM deployment WHERE options_json IS NOT NULL AND options_json LIKE '%DNSApiToken%'")
	if err != nil {
		return 0, fmt.Errorf("backfill deployment.options_json: query: %w", err)
	}
	var items []secretRow
	for rows.Next() {
		var item secretRow
		if err := rows.Scan(&item.id, &item.value); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("backfill deployment.options_json: scan: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("backfill deployment.options_json: iterate: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("backfill deployment.options_json: close rows: %w", err)
	}

	updated := 0
	for _, item := range items {
		var payload map[string]any
		if err := json.Unmarshal([]byte(item.value), &payload); err != nil {
			if logger != nil {
				logger.Warn("skip invalid deployment options_json during secret backfill", "deployment_id", item.id)
			}
			continue
		}
		gatewayCfg, ok := payload["gateway_config"].(map[string]any)
		if !ok {
			continue
		}
		if _, exists := gatewayCfg["DNSApiToken"]; !exists {
			continue
		}
		delete(gatewayCfg, "DNSApiToken")
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, fmt.Errorf("backfill deployment.options_json: marshal id=%s: %w", item.id, err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE deployment SET options_json = ? WHERE id = ?", string(encoded), item.id); err != nil {
			return 0, fmt.Errorf("backfill deployment.options_json: update id=%s: %w", item.id, err)
		}
		updated++
	}
	return updated, nil
}
