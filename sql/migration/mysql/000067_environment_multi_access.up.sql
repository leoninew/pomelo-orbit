CREATE TABLE environment_access (
    id VARCHAR(26) PRIMARY KEY,
    environment_id VARCHAR(26) NOT NULL,
    name VARCHAR(100) NOT NULL,
    target_type VARCHAR(16) NOT NULL,
    local_slot INT NULL,
    local_node_id VARCHAR(128) NULL,
    host VARCHAR(255) NULL,
    port BIGINT NULL,
    username VARCHAR(255) NULL,
    host_key_fingerprint VARCHAR(255) NULL,
    host_identity_policy VARCHAR(32) NOT NULL DEFAULT 'negotiated',
    revision BIGINT NOT NULL DEFAULT 1,
    last_probe_revision BIGINT NULL,
    last_probe_status VARCHAR(32) NULL,
    last_probe_at DATETIME NULL,
    last_probe_diagnostic TEXT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_environment_access_environment (environment_id),
    CONSTRAINT fk_environment_access_environment FOREIGN KEY (environment_id) REFERENCES environment(id) ON DELETE RESTRICT,
    CONSTRAINT uq_environment_access_env_name UNIQUE (environment_id, name),
    CONSTRAINT uq_environment_access_env_local_slot UNIQUE (environment_id, local_slot),
    CONSTRAINT chk_environment_access_target_type CHECK (target_type IN ('local', 'ssh')),
    CONSTRAINT chk_environment_access_port CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    CONSTRAINT chk_environment_access_host_identity_policy CHECK (host_identity_policy IN ('negotiated', 'stable')),
    CONSTRAINT chk_environment_access_revision CHECK (revision >= 1),
    CONSTRAINT chk_environment_access_local_slot CHECK (
        (target_type = 'local' AND local_slot = 1)
        OR (target_type = 'ssh' AND local_slot IS NULL AND local_node_id IS NULL)
    )
);

INSERT INTO environment_access (
    id, environment_id, name, target_type, local_slot, local_node_id,
    host, port, username, host_key_fingerprint, host_identity_policy,
    revision, last_probe_revision, last_probe_status, last_probe_at, last_probe_diagnostic,
    created_at, updated_at
)
SELECT
    id,
    id,
    CASE WHEN target_type = 'local' THEN 'Local' ELSE 'SSH' END,
    target_type,
    CASE WHEN target_type = 'local' THEN 1 ELSE NULL END,
    NULL,
    CASE WHEN target_type = 'ssh' THEN host ELSE NULL END,
    CASE WHEN target_type = 'ssh' THEN port ELSE NULL END,
    CASE WHEN target_type = 'ssh' THEN username ELSE NULL END,
    CASE WHEN target_type = 'ssh' THEN host_key_fingerprint ELSE NULL END,
    CASE WHEN target_type = 'ssh' THEN host_identity_policy ELSE 'negotiated' END,
    target_revision,
    last_probe_revision,
    last_probe_status,
    last_probe_at,
    last_probe_diagnostic,
    created_at,
    updated_at
FROM environment;

CREATE TABLE environment_credential_new (
    id VARCHAR(26) PRIMARY KEY,
    access_id VARCHAR(26) NOT NULL UNIQUE,
    public_key TEXT NOT NULL,
    encrypted_private_key LONGTEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_environment_credential_access FOREIGN KEY (access_id) REFERENCES environment_access(id) ON DELETE RESTRICT
);

INSERT INTO environment_credential_new (id, access_id, public_key, encrypted_private_key, revision, created_at)
SELECT id, environment_id, public_key, encrypted_private_key, revision, created_at
FROM environment_credential;

DROP TABLE environment_credential;
RENAME TABLE environment_credential_new TO environment_credential;

UPDATE environment
SET platform = CASE
    WHEN workspace_root IS NOT NULL AND SUBSTR(workspace_root, 2, 1) = ':' THEN 'windows'
    ELSE 'linux'
END
WHERE platform IS NULL OR platform NOT IN ('linux', 'windows');

ALTER TABLE environment
    DROP CHECK chk_environment_target_type,
    DROP CHECK chk_environment_platform,
    DROP CHECK chk_environment_port,
    DROP CHECK chk_environment_host_identity_policy,
    MODIFY COLUMN platform VARCHAR(16) NOT NULL,
    ADD CONSTRAINT chk_environment_platform CHECK (platform IN ('linux', 'windows')),
    DROP COLUMN target_type,
    DROP COLUMN host,
    DROP COLUMN port,
    DROP COLUMN username,
    DROP COLUMN host_key_fingerprint,
    DROP COLUMN host_identity_policy,
    DROP COLUMN last_probe_revision,
    DROP COLUMN last_probe_status,
    DROP COLUMN last_probe_at,
    DROP COLUMN last_probe_diagnostic;

CREATE TABLE environment_node_access (
    environment_id VARCHAR(26) NOT NULL,
    node_id VARCHAR(128) NOT NULL,
    access_id VARCHAR(26) NOT NULL,
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (environment_id, node_id),
    INDEX idx_environment_node_access_access (access_id),
    CONSTRAINT fk_environment_node_access_environment FOREIGN KEY (environment_id) REFERENCES environment(id) ON DELETE CASCADE,
    CONSTRAINT fk_environment_node_access_access FOREIGN KEY (access_id) REFERENCES environment_access(id) ON DELETE CASCADE
);

ALTER TABLE deployment
    ADD COLUMN environment_access_id VARCHAR(26) NULL,
    ADD COLUMN environment_access_revision BIGINT NULL;

UPDATE deployment
SET environment_access_id = environment_id,
    environment_access_revision = environment_target_revision
WHERE environment_id IS NOT NULL;

ALTER TABLE pipeline_run
    ADD COLUMN environment_access_id VARCHAR(26) NULL,
    ADD COLUMN environment_access_revision BIGINT NULL;

UPDATE pipeline_run
SET environment_access_id = environment_id,
    environment_access_revision = environment_target_revision
WHERE environment_id IS NOT NULL;

ALTER TABLE background_task
    ADD COLUMN target_node_id VARCHAR(128) NOT NULL DEFAULT '';

CREATE INDEX idx_background_task_node_status_created ON background_task (target_node_id, status, created_at);
