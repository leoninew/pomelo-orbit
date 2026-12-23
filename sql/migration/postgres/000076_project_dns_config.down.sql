ALTER TABLE gateway_config ADD COLUMN dns_api_token TEXT NOT NULL DEFAULT '';

UPDATE gateway_config gc
SET dns_api_token = dc.api_token
FROM environment e
INNER JOIN application a ON a.id = e.gateway_application_id AND a.project_id = e.project_id
INNER JOIN project_dns_config dc ON dc.project_id = e.project_id
WHERE gc.application_id = e.gateway_application_id;

DROP TABLE IF EXISTS project_dns_config;
