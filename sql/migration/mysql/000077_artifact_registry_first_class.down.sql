ALTER TABLE version_component
    DROP FOREIGN KEY fk_version_component_artifact_registry,
    DROP INDEX idx_version_component_artifact_registry,
    DROP COLUMN artifact_registry_id;

ALTER TABLE artifact_registry
    ADD COLUMN credential_id VARCHAR(26) NULL;

UPDATE artifact_registry
SET credential_id = COALESCE(push_credential_id, pull_credential_id);

ALTER TABLE artifact_registry
    MODIFY COLUMN credential_id VARCHAR(26) NOT NULL,
    DROP FOREIGN KEY fk_artifact_registry_push_credential,
    DROP FOREIGN KEY fk_artifact_registry_pull_credential,
    DROP INDEX idx_artifact_registry_push_credential,
    DROP INDEX idx_artifact_registry_pull_credential,
    DROP COLUMN push_credential_id,
    DROP COLUMN pull_credential_id,
    ADD INDEX idx_artifact_registry_credential (credential_id),
    ADD CONSTRAINT fk_artifact_registry_credential FOREIGN KEY (credential_id) REFERENCES repository_credential(id);
