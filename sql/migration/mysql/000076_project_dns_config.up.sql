CREATE TABLE project_dns_config (
    project_id VARCHAR(26) PRIMARY KEY,
    provider VARCHAR(32) NOT NULL DEFAULT 'cloudflare',
    api_token TEXT NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_project_dns_config_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);

INSERT INTO project_dns_config (project_id, provider, api_token, created_at, updated_at)
SELECT e.project_id, 'cloudflare', gc.dns_api_token, gc.created_at, gc.updated_at
FROM environment e
INNER JOIN gateway_config gc ON gc.application_id = e.gateway_application_id
INNER JOIN application a ON a.id = gc.application_id AND a.project_id = e.project_id
WHERE TRIM(gc.dns_api_token) <> '';

ALTER TABLE gateway_config DROP COLUMN dns_api_token;
