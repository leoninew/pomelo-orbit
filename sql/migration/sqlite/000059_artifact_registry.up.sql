CREATE TABLE artifact_registry (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    host TEXT NOT NULL,
    namespace TEXT NOT NULL,
    credential_id TEXT NOT NULL REFERENCES repository_credential(id),
    CONSTRAINT uq_artifact_registry_name UNIQUE (name)
);

CREATE INDEX idx_artifact_registry_credential ON artifact_registry(credential_id);
