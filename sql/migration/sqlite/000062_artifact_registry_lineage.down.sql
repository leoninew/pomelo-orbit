DROP INDEX idx_artifact_registry;
ALTER TABLE artifact DROP COLUMN artifact_registry_name;
ALTER TABLE artifact DROP COLUMN artifact_registry_id;
