PRAGMA foreign_keys = OFF;

BEGIN;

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
    id, name, host, namespace, credential_id
)
SELECT id, name, host, namespace, credential_id
FROM artifact_registry;

DROP TABLE artifact_registry;
ALTER TABLE artifact_registry_new RENAME TO artifact_registry;
CREATE INDEX idx_artifact_registry_credential ON artifact_registry(credential_id);

COMMIT;

PRAGMA foreign_keys = ON;
