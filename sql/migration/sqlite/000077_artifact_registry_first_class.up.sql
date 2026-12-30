PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

-- 1. Rebuild artifact_registry: split credential_id into nullable push_credential_id and pull_credential_id.
CREATE TABLE artifact_registry_new (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    host TEXT NOT NULL,
    namespace TEXT NOT NULL,
    push_credential_id TEXT REFERENCES repository_credential(id) ON DELETE RESTRICT,
    pull_credential_id TEXT REFERENCES repository_credential(id) ON DELETE RESTRICT,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    CONSTRAINT uq_artifact_registry_name UNIQUE (name)
);

INSERT INTO artifact_registry_new (
    id, name, host, namespace, push_credential_id, pull_credential_id, created_at, updated_at
)
SELECT
    id, name, host, namespace, credential_id, credential_id, created_at, updated_at
FROM artifact_registry;

DROP TABLE artifact_registry;
ALTER TABLE artifact_registry_new RENAME TO artifact_registry;
CREATE INDEX idx_artifact_registry_push_credential ON artifact_registry(push_credential_id);
CREATE INDEX idx_artifact_registry_pull_credential ON artifact_registry(pull_credential_id);

-- 2. Rebuild version_component: add nullable artifact_registry_id FK with ON DELETE RESTRICT.
CREATE TABLE version_component_new (
    id TEXT PRIMARY KEY,
    version_id TEXT NOT NULL,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    artifact_registry_id TEXT REFERENCES artifact_registry(id) ON DELETE RESTRICT,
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
    id, version_id, name, image, artifact_registry_id, artifact_id, command_json,
    pull_policy, restart_policy, created_at, updated_at, entrypoint_json,
    artifact_name, artifact_image_ref, artifact_local_image_sha256,
    artifact_source_commit_sha, container_user, group_add_json
)
SELECT
    vc.id, vc.version_id, vc.name, vc.image,
    (
        SELECT ra.artifact_registry_id
        FROM registry_artifact AS ra
        WHERE ra.id = vc.artifact_id
          AND ra.storage_type = 'registry'
          AND ra.artifact_registry_id IS NOT NULL
          AND ra.image_ref = vc.image
          AND EXISTS (
              SELECT 1 FROM artifact_registry AS ar WHERE ar.id = ra.artifact_registry_id
          )
    ),
    vc.artifact_id, vc.command_json, vc.pull_policy, vc.restart_policy,
    vc.created_at, vc.updated_at, vc.entrypoint_json, vc.artifact_name,
    vc.artifact_image_ref, vc.artifact_local_image_sha256,
    vc.artifact_source_commit_sha, vc.container_user, vc.group_add_json
FROM version_component AS vc;

DROP TABLE version_component;
ALTER TABLE version_component_new RENAME TO version_component;
CREATE INDEX idx_version_component_version ON version_component(version_id);
CREATE INDEX idx_version_component_artifact_id ON version_component(artifact_id);
CREATE INDEX idx_version_component_artifact_registry ON version_component(artifact_registry_id);

COMMIT;
PRAGMA foreign_keys = ON;
