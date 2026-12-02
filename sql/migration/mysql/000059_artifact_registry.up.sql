CREATE TABLE artifact_registry (
    id VARCHAR(26) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host VARCHAR(255) NOT NULL,
    namespace VARCHAR(255) NOT NULL,
    credential_id VARCHAR(26) NOT NULL,
    CONSTRAINT uq_artifact_registry_name UNIQUE (name),
    CONSTRAINT fk_artifact_registry_credential FOREIGN KEY (credential_id) REFERENCES repository_credential(id),
    INDEX idx_artifact_registry_credential (credential_id)
);
