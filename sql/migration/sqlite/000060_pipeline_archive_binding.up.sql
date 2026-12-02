CREATE TABLE pipeline_stage_registry (
    stage_id TEXT NOT NULL REFERENCES pipeline_stage(id) ON DELETE CASCADE,
    registry_id TEXT NOT NULL REFERENCES artifact_registry(id),
    PRIMARY KEY (stage_id, registry_id)
);
CREATE INDEX idx_pipeline_stage_registry_target ON pipeline_stage_registry(registry_id);
CREATE TABLE pipeline_run_archive (
    pipeline_run_id TEXT PRIMARY KEY REFERENCES pipeline_run(id) ON DELETE CASCADE,
    targets TEXT NOT NULL
);
