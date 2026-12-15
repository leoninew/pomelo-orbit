DROP INDEX idx_background_task_node_status_created ON background_task;
ALTER TABLE background_task DROP COLUMN target_node_id;

ALTER TABLE pipeline_run
    DROP COLUMN environment_access_revision,
    DROP COLUMN environment_access_id;

ALTER TABLE deployment
    DROP COLUMN environment_access_revision,
    DROP COLUMN environment_access_id;

DROP TABLE environment_node_access;

ALTER TABLE environment
    DROP CHECK chk_environment_platform,
    MODIFY COLUMN platform VARCHAR(16) NULL,
    ADD COLUMN target_type VARCHAR(16) NOT NULL DEFAULT 'local',
    ADD COLUMN host VARCHAR(255) NULL,
    ADD COLUMN port BIGINT NULL,
    ADD COLUMN username VARCHAR(255) NULL,
    ADD COLUMN host_key_fingerprint VARCHAR(255) NULL,
    ADD COLUMN host_identity_policy VARCHAR(32) NOT NULL DEFAULT 'negotiated',
    ADD COLUMN last_probe_revision BIGINT NULL,
    ADD COLUMN last_probe_status VARCHAR(32) NULL,
    ADD COLUMN last_probe_at DATETIME NULL,
    ADD COLUMN last_probe_diagnostic TEXT NULL,
    ADD CONSTRAINT chk_environment_target_type CHECK (target_type IN ('local', 'ssh')),
    ADD CONSTRAINT chk_environment_platform CHECK (platform IS NULL OR platform IN ('linux', 'windows')),
    ADD CONSTRAINT chk_environment_port CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    ADD CONSTRAINT chk_environment_host_identity_policy CHECK (host_identity_policy IN ('negotiated', 'stable'));

UPDATE environment e
LEFT JOIN (
    SELECT ea.*,
           ROW_NUMBER() OVER (
               PARTITION BY ea.environment_id
               ORDER BY CASE WHEN ea.id = ea.environment_id THEN 0 ELSE 1 END, ea.created_at ASC, ea.id ASC
           ) AS rn
    FROM environment_access ea
) a ON a.environment_id = e.id AND a.rn = 1
SET e.target_type = COALESCE(a.target_type, 'local'),
    e.platform = CASE WHEN a.target_type = 'ssh' THEN e.platform ELSE NULL END,
    e.host = CASE WHEN a.target_type = 'ssh' THEN a.host ELSE NULL END,
    e.port = CASE WHEN a.target_type = 'ssh' THEN a.port ELSE NULL END,
    e.username = CASE WHEN a.target_type = 'ssh' THEN a.username ELSE NULL END,
    e.host_key_fingerprint = CASE WHEN a.target_type = 'ssh' THEN a.host_key_fingerprint ELSE NULL END,
    e.host_identity_policy = COALESCE(a.host_identity_policy, 'negotiated'),
    e.last_probe_revision = a.last_probe_revision,
    e.last_probe_status = a.last_probe_status,
    e.last_probe_at = a.last_probe_at,
    e.last_probe_diagnostic = a.last_probe_diagnostic;

CREATE TABLE environment_credential_old (
    id VARCHAR(26) PRIMARY KEY,
    environment_id VARCHAR(26) NOT NULL UNIQUE,
    public_key TEXT NOT NULL,
    encrypted_private_key LONGTEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    FOREIGN KEY (environment_id) REFERENCES environment(id) ON DELETE RESTRICT
);

INSERT INTO environment_credential_old (id, environment_id, public_key, encrypted_private_key, revision, created_at)
SELECT c.id, a.environment_id, c.public_key, c.encrypted_private_key, c.revision, c.created_at
FROM (
    SELECT ea.id, ea.environment_id, ea.target_type,
           ROW_NUMBER() OVER (
               PARTITION BY ea.environment_id
               ORDER BY CASE WHEN ea.id = ea.environment_id THEN 0 ELSE 1 END, ea.created_at ASC, ea.id ASC
           ) AS rn
    FROM environment_access ea
) a
JOIN environment_credential c ON c.access_id = a.id
WHERE a.rn = 1 AND a.target_type = 'ssh';

DROP TABLE environment_credential;
RENAME TABLE environment_credential_old TO environment_credential;

DROP TABLE environment_access;
