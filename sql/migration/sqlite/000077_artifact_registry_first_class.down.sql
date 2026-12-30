PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

-- 1. Rebuild version_component without artifact_registry_id.
CREATE TABLE version_component_new (
    id TEXT PRIMARY KEY,
    version_id TEXT NOT NULL,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    artifact_id TEXT,
    command_json TEXT NOT NULL DEFAULT '[]',
    pull_policy TEXT NOT NULL CHECK (pull_policy IN ('always', 'missing', 'never')),
    restart_policy TEXT,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    entrypoint_json TEXT NOT NULL DEFAULT '[]',
    artifact_name TEXT,
    artifact_image_ref TEXT,
    artifact_local_image_sha256 TEXT,
    artifact_source_commit_sha TEXT,
    container_user TEXT,
    group_add_json TEXT,
    FOREIGN KEY (version_id) REFERENCES version(id) ON DELETE CASCADE,
    UNIQUE(version_id, name)
);

INSERT INTO version_component_new (
    id, version_id, name, image, artifact_id, command_json, pull_policy,
    restart_policy, created_at, updated_at, entrypoint_json, artifact_name,
    artifact_image_ref, artifact_local_image_sha256, artifact_source_commit_sha,
    container_user, group_add_json
)
SELECT
    id, version_id, name, image, artifact_id, command_json, pull_policy,
    restart_policy, created_at, updated_at, entrypoint_json, artifact_name,
    artifact_image_ref, artifact_local_image_sha256, artifact_source_commit_sha,
    container_user, group_add_json
FROM version_component;

DROP TABLE version_component;
ALTER TABLE version_component_new RENAME TO version_component;
CREATE INDEX idx_version_component_version ON version_component(version_id);
CREATE INDEX idx_version_component_artifact_id ON version_component(artifact_id);

-- 2. Rebuild artifact_registry with single credential_id.
CREATE TABLE artifact_registry_new (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    host TEXT NOT NULL,
    namespace TEXT NOT NULL,
    credential_id TEXT NOT NULL REFERENCES repository_credential(id),
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    CONSTRAINT uq_artifact_registry_name UNIQUE (name)
);

INSERT INTO artifact_registry_new (
    id, name, host, namespace, credential_id, created_at, updated_at
)
SELECT
    id, name, host, namespace, COALESCE(push_credential_id, pull_credential_id), created_at, updated_at
FROM artifact_registry;

DROP TABLE artifact_registry;
ALTER TABLE artifact_registry_new RENAME TO artifact_registry;
CREATE INDEX idx_artifact_registry_credential ON artifact_registry(credential_id);

COMMIT;
PRAGMA foreign_keys = ON;
