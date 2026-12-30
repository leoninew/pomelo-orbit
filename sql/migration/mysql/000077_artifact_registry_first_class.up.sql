ALTER TABLE artifact_registry
    ADD COLUMN push_credential_id VARCHAR(26) NULL,
    ADD COLUMN pull_credential_id VARCHAR(26) NULL;

UPDATE artifact_registry
SET push_credential_id = credential_id,
    pull_credential_id = credential_id;

ALTER TABLE artifact_registry
    DROP FOREIGN KEY fk_artifact_registry_credential,
    DROP INDEX idx_artifact_registry_credential,
    DROP COLUMN credential_id,
    ADD INDEX idx_artifact_registry_push_credential (push_credential_id),
    ADD INDEX idx_artifact_registry_pull_credential (pull_credential_id),
    ADD CONSTRAINT fk_artifact_registry_push_credential FOREIGN KEY (push_credential_id) REFERENCES repository_credential(id) ON DELETE RESTRICT,
    ADD CONSTRAINT fk_artifact_registry_pull_credential FOREIGN KEY (pull_credential_id) REFERENCES repository_credential(id) ON DELETE RESTRICT;

ALTER TABLE version_component
    ADD COLUMN artifact_registry_id VARCHAR(26) NULL,
    ADD INDEX idx_version_component_artifact_registry (artifact_registry_id),
    ADD CONSTRAINT fk_version_component_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE RESTRICT;

UPDATE version_component AS vc
INNER JOIN registry_artifact AS ra ON ra.id = vc.artifact_id
INNER JOIN artifact_registry AS ar ON ar.id = ra.artifact_registry_id
SET vc.artifact_registry_id = ra.artifact_registry_id
WHERE ra.storage_type = 'registry'
  AND ra.artifact_registry_id IS NOT NULL
  AND ra.image_ref = vc.image;
