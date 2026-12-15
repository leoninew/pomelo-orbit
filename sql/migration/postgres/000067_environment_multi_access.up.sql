BEGIN;

CREATE TABLE environment_access (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL REFERENCES environment(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('local', 'ssh')),
    local_slot INTEGER,
    local_node_id TEXT,
    host TEXT,
    port BIGINT CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    username TEXT,
    host_key_fingerprint TEXT,
    host_identity_policy TEXT NOT NULL DEFAULT 'negotiated' CHECK (host_identity_policy IN ('negotiated', 'stable')),
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    last_probe_revision BIGINT,
    last_probe_status TEXT,
    last_probe_at TIMESTAMPTZ,
    last_probe_diagnostic TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_environment_access_env_name UNIQUE (environment_id, name),
    CONSTRAINT uq_environment_access_env_local_slot UNIQUE (environment_id, local_slot),
    CONSTRAINT chk_environment_access_local_slot CHECK (
        (target_type = 'local' AND local_slot = 1)
        OR (target_type = 'ssh' AND local_slot IS NULL AND local_node_id IS NULL)
    )
);

CREATE INDEX idx_environment_access_environment ON environment_access (environment_id);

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
    id TEXT CONSTRAINT environment_credential_access_pkey PRIMARY KEY,
    access_id TEXT NOT NULL UNIQUE REFERENCES environment_access(id) ON DELETE RESTRICT,
    public_key TEXT NOT NULL,
    encrypted_private_key TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO environment_credential_new (id, access_id, public_key, encrypted_private_key, revision, created_at)
SELECT id, environment_id, public_key, encrypted_private_key, revision, created_at
FROM environment_credential;

DROP TABLE environment_credential;
ALTER TABLE environment_credential_new RENAME TO environment_credential;

UPDATE environment
SET platform = CASE
    WHEN workspace_root IS NOT NULL AND SUBSTR(workspace_root, 2, 1) = ':' THEN 'windows'
    ELSE 'linux'
END
WHERE platform IS NULL OR platform NOT IN ('linux', 'windows');

ALTER TABLE environment
    ALTER COLUMN platform SET NOT NULL,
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
    environment_id TEXT NOT NULL REFERENCES environment(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL,
    access_id TEXT NOT NULL REFERENCES environment_access(id) ON DELETE CASCADE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (environment_id, node_id)
);

CREATE INDEX idx_environment_node_access_access ON environment_node_access (access_id);

ALTER TABLE deployment
    ADD COLUMN environment_access_id TEXT,
    ADD COLUMN environment_access_revision BIGINT;

UPDATE deployment
SET environment_access_id = environment_id,
    environment_access_revision = environment_target_revision
WHERE environment_id IS NOT NULL;

ALTER TABLE pipeline_run
    ADD COLUMN environment_access_id TEXT,
    ADD COLUMN environment_access_revision BIGINT;

UPDATE pipeline_run
SET environment_access_id = environment_id,
    environment_access_revision = environment_target_revision
WHERE environment_id IS NOT NULL;

ALTER TABLE background_task
    ADD COLUMN target_node_id TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_background_task_node_status_created ON background_task (target_node_id, status, created_at);

COMMIT;
