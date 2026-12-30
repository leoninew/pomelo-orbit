DROP INDEX IF EXISTS idx_version_component_artifact_registry;

ALTER TABLE version_component
    DROP COLUMN artifact_registry_id;

ALTER TABLE artifact_registry
    ADD COLUMN credential_id TEXT NULL REFERENCES repository_credential(id);

UPDATE artifact_registry
SET credential_id = COALESCE(push_credential_id, pull_credential_id);

ALTER TABLE artifact_registry
    ALTER COLUMN credential_id SET NOT NULL;

DROP INDEX IF EXISTS idx_artifact_registry_push_credential;
DROP INDEX IF EXISTS idx_artifact_registry_pull_credential;

ALTER TABLE artifact_registry
    DROP COLUMN push_credential_id,
    DROP COLUMN pull_credential_id;

CREATE INDEX idx_artifact_registry_credential ON artifact_registry(credential_id);
