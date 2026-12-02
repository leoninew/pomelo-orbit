CREATE TABLE pipeline_stage_registry (
    stage_id VARCHAR(26) NOT NULL,
    registry_id VARCHAR(26) NOT NULL,
    PRIMARY KEY (stage_id, registry_id),
    FOREIGN KEY (stage_id) REFERENCES pipeline_stage(id) ON DELETE CASCADE,
    FOREIGN KEY (registry_id) REFERENCES artifact_registry(id)
);
CREATE TABLE pipeline_run_archive (
    pipeline_run_id VARCHAR(26) PRIMARY KEY,
    targets LONGTEXT NOT NULL,
    FOREIGN KEY (pipeline_run_id) REFERENCES pipeline_run(id) ON DELETE CASCADE
);
