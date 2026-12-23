ALTER TABLE gateway_config ADD COLUMN dns_api_token TEXT NULL;

UPDATE gateway_config gc
LEFT JOIN environment e ON e.gateway_application_id = gc.application_id
LEFT JOIN application a ON a.id = gc.application_id AND a.project_id = e.project_id
LEFT JOIN project_dns_config dc ON dc.project_id = a.project_id
SET gc.dns_api_token = COALESCE(dc.api_token, '');

ALTER TABLE gateway_config MODIFY COLUMN dns_api_token TEXT NOT NULL;

DROP TABLE IF EXISTS project_dns_config;
