ALTER TABLE artifact DROP FOREIGN KEY fk_artifact_registry;
ALTER TABLE artifact
    DROP INDEX idx_artifact_registry,
    DROP COLUMN artifact_registry_name,
    DROP COLUMN artifact_registry_id;
