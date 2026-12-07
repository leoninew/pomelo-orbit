ALTER TABLE artifact ADD COLUMN artifact_registry_id TEXT REFERENCES artifact_registry(id) ON DELETE SET NULL;
ALTER TABLE artifact ADD COLUMN artifact_registry_name TEXT;
CREATE INDEX idx_artifact_registry ON artifact(artifact_registry_id);
