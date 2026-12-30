ALTER TABLE artifact_registry
    ADD COLUMN push_credential_id TEXT NULL REFERENCES repository_credential(id) ON DELETE RESTRICT,
    ADD COLUMN pull_credential_id TEXT NULL REFERENCES repository_credential(id) ON DELETE RESTRICT;

UPDATE artifact_registry
SET push_credential_id = credential_id,
    pull_credential_id = credential_id;

DROP INDEX IF EXISTS idx_artifact_registry_credential;

ALTER TABLE artifact_registry
    DROP COLUMN credential_id;

CREATE INDEX idx_artifact_registry_push_credential ON artifact_registry(push_credential_id);
CREATE INDEX idx_artifact_registry_pull_credential ON artifact_registry(pull_credential_id);

ALTER TABLE version_component
    ADD COLUMN artifact_registry_id TEXT NULL REFERENCES artifact_registry(id) ON DELETE RESTRICT;

CREATE INDEX idx_version_component_artifact_registry ON version_component(artifact_registry_id);

UPDATE version_component AS vc
SET artifact_registry_id = ra.artifact_registry_id
FROM registry_artifact AS ra
WHERE ra.id = vc.artifact_id
  AND ra.storage_type = 'registry'
  AND ra.artifact_registry_id IS NOT NULL
  AND ra.image_ref = vc.image
  AND EXISTS (
      SELECT 1 FROM artifact_registry AS ar WHERE ar.id = ra.artifact_registry_id
  );
