BEGIN;

DROP INDEX IF EXISTS idx_background_task_node_status_created;
ALTER TABLE background_task DROP COLUMN target_node_id;

ALTER TABLE pipeline_run
    DROP COLUMN environment_access_revision,
    DROP COLUMN environment_access_id;

ALTER TABLE deployment
    DROP COLUMN environment_access_revision,
    DROP COLUMN environment_access_id;

DROP TABLE IF EXISTS environment_node_access;

ALTER TABLE environment
    ALTER COLUMN platform DROP NOT NULL,
    ADD COLUMN target_type TEXT NOT NULL DEFAULT 'local' CHECK (target_type IN ('local', 'ssh')),
    ADD COLUMN host TEXT,
    ADD COLUMN port BIGINT CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    ADD COLUMN username TEXT,
    ADD COLUMN host_key_fingerprint TEXT,
    ADD COLUMN host_identity_policy TEXT NOT NULL DEFAULT 'negotiated' CHECK (host_identity_policy IN ('negotiated', 'stable')),
    ADD COLUMN last_probe_revision BIGINT,
    ADD COLUMN last_probe_status TEXT,
    ADD COLUMN last_probe_at TIMESTAMPTZ,
    ADD COLUMN last_probe_diagnostic TEXT;

UPDATE environment e
SET target_type = COALESCE(p.target_type, 'local'),
    platform = CASE WHEN p.target_type = 'ssh' THEN e.platform ELSE NULL END,
    host = CASE WHEN p.target_type = 'ssh' THEN p.host ELSE NULL END,
    port = CASE WHEN p.target_type = 'ssh' THEN p.port ELSE NULL END,
    username = CASE WHEN p.target_type = 'ssh' THEN p.username ELSE NULL END,
    host_key_fingerprint = CASE WHEN p.target_type = 'ssh' THEN p.host_key_fingerprint ELSE NULL END,
    host_identity_policy = COALESCE(p.host_identity_policy, 'negotiated'),
    last_probe_revision = p.last_probe_revision,
    last_probe_status = p.last_probe_status,
    last_probe_at = p.last_probe_at,
    last_probe_diagnostic = p.last_probe_diagnostic
FROM (
    SELECT DISTINCT ON (ea.environment_id)
        ea.environment_id,
        ea.target_type,
        ea.host,
        ea.port,
        ea.username,
        ea.host_key_fingerprint,
        ea.host_identity_policy,
        ea.last_probe_revision,
        ea.last_probe_status,
        ea.last_probe_at,
        ea.last_probe_diagnostic
    FROM environment_access ea
    ORDER BY ea.environment_id, CASE WHEN ea.id = ea.environment_id THEN 0 ELSE 1 END, ea.created_at ASC, ea.id ASC
) p
WHERE p.environment_id = e.id;

CREATE TABLE environment_credential_old (
    id TEXT CONSTRAINT environment_credential_owned_pkey PRIMARY KEY,
    environment_id TEXT NOT NULL UNIQUE REFERENCES environment(id) ON DELETE RESTRICT,
    public_key TEXT NOT NULL,
    encrypted_private_key TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO environment_credential_old (id, environment_id, public_key, encrypted_private_key, revision, created_at)
SELECT c.id, p.environment_id, c.public_key, c.encrypted_private_key, c.revision, c.created_at
FROM (
    SELECT DISTINCT ON (ea.environment_id)
        ea.id,
        ea.environment_id,
        ea.target_type
    FROM environment_access ea
    ORDER BY ea.environment_id, CASE WHEN ea.id = ea.environment_id THEN 0 ELSE 1 END, ea.created_at ASC, ea.id ASC
) p
JOIN environment_credential c ON c.access_id = p.id
WHERE p.target_type = 'ssh';

DROP TABLE environment_credential;
ALTER TABLE environment_credential_old RENAME TO environment_credential;

DROP TABLE environment_access;

COMMIT;
