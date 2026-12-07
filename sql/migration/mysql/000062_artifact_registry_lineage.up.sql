ALTER TABLE artifact
    ADD COLUMN artifact_registry_id VARCHAR(26) NULL,
    ADD COLUMN artifact_registry_name VARCHAR(255) NULL,
    ADD INDEX idx_artifact_registry (artifact_registry_id),
    ADD CONSTRAINT fk_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE SET NULL;
