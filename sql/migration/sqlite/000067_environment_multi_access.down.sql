PRAGMA foreign_keys = OFF;

DROP INDEX IF EXISTS idx_background_task_node_status_created;
ALTER TABLE background_task DROP COLUMN target_node_id;

ALTER TABLE pipeline_run DROP COLUMN environment_access_revision;
ALTER TABLE pipeline_run DROP COLUMN environment_access_id;

ALTER TABLE deployment DROP COLUMN environment_access_revision;
ALTER TABLE deployment DROP COLUMN environment_access_id;

DROP TABLE IF EXISTS environment_node_access;

CREATE TABLE environment_old (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL UNIQUE,
    code TEXT NOT NULL UNIQUE,
    target_type TEXT NOT NULL CHECK (target_type IN ('local', 'ssh')),
    platform TEXT CHECK (platform IS NULL OR platform IN ('linux', 'windows')),
    host TEXT,
    port INTEGER CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    username TEXT,
    workspace_root TEXT,
    host_key_fingerprint TEXT,
    host_identity_policy TEXT NOT NULL DEFAULT 'negotiated' CHECK (host_identity_policy IN ('negotiated', 'stable')),
    target_revision INTEGER NOT NULL CHECK (target_revision >= 1),
    last_probe_revision INTEGER,
    last_probe_status TEXT,
    last_probe_at DATETIME,
    last_probe_diagnostic TEXT,
    gateway_application_id TEXT UNIQUE,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO environment_old (
    id, project_id, code, target_type, platform, host, port, username, workspace_root,
    host_key_fingerprint, host_identity_policy, target_revision,
    last_probe_revision, last_probe_status, last_probe_at, last_probe_diagnostic,
    gateway_application_id, created_at, updated_at
)
SELECT
    e.id,
    e.project_id,
    e.code,
    COALESCE(a.target_type, 'local'),
    CASE WHEN a.target_type = 'ssh' THEN e.platform ELSE NULL END,
    CASE WHEN a.target_type = 'ssh' THEN a.host ELSE NULL END,
    CASE WHEN a.target_type = 'ssh' THEN a.port ELSE NULL END,
    CASE WHEN a.target_type = 'ssh' THEN a.username ELSE NULL END,
    e.workspace_root,
    CASE WHEN a.target_type = 'ssh' THEN a.host_key_fingerprint ELSE NULL END,
    COALESCE(a.host_identity_policy, 'negotiated'),
    e.target_revision,
    a.last_probe_revision,
    a.last_probe_status,
    a.last_probe_at,
    a.last_probe_diagnostic,
    e.gateway_application_id,
    e.created_at,
    e.updated_at
FROM environment e
LEFT JOIN (
    SELECT ea.*,
           ROW_NUMBER() OVER (
               PARTITION BY ea.environment_id
               ORDER BY CASE WHEN ea.id = ea.environment_id THEN 0 ELSE 1 END, ea.created_at ASC, ea.id ASC
           ) AS rn
    FROM environment_access ea
) a ON a.environment_id = e.id AND a.rn = 1;

CREATE TABLE environment_credential_old (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL UNIQUE REFERENCES environment(id) ON DELETE RESTRICT,
    public_key TEXT NOT NULL,
    encrypted_private_key TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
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
ALTER TABLE environment_credential_old RENAME TO environment_credential;

DROP TABLE environment_access;
DROP TABLE environment;
ALTER TABLE environment_old RENAME TO environment;

PRAGMA foreign_keys = ON;
