CREATE TABLE IF NOT EXISTS artifact (
    id TEXT PRIMARY KEY,
    project_id TEXT REFERENCES project(id),
    pipeline_run_id TEXT NOT NULL,
    repository_id TEXT NOT NULL DEFAULT '',
    repository_name TEXT NOT NULL DEFAULT '',
    pipeline_id TEXT NOT NULL DEFAULT '',
    pipeline_name TEXT NOT NULL DEFAULT '',
    pipeline_stage_id TEXT NOT NULL,
    stage_name TEXT NOT NULL,
    collector TEXT NOT NULL,
    name TEXT NOT NULL,
    location TEXT,
    value TEXT,
    value_format TEXT,
    image_ref TEXT,
    local_image_sha256 TEXT,
    source_artifact_id TEXT,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    artifact_registry_id TEXT REFERENCES artifact_registry(id) ON DELETE SET NULL,
    artifact_registry_name TEXT,
    FOREIGN KEY (source_artifact_id) REFERENCES artifact(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_artifact_run ON artifact(pipeline_run_id);
CREATE INDEX IF NOT EXISTS idx_artifact_run_stage ON artifact(pipeline_run_id, pipeline_stage_id);
CREATE INDEX IF NOT EXISTS idx_artifact_repository ON artifact(repository_id);
CREATE INDEX IF NOT EXISTS idx_artifact_project ON artifact(project_id);
CREATE INDEX IF NOT EXISTS idx_artifact_pipeline ON artifact(pipeline_id);
CREATE INDEX IF NOT EXISTS idx_artifact_registry ON artifact(artifact_registry_id);

INSERT INTO artifact (
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, image_ref, local_image_sha256,
    source_artifact_id, created_at, artifact_registry_id, artifact_registry_name
)
SELECT
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, image_ref, local_image_sha256,
    NULL, created_at, NULL, NULL
FROM pipeline_run_output;

UPDATE artifact
SET source_artifact_id = (
    SELECT o.source_output_id
    FROM pipeline_run_output AS o
    WHERE o.id = artifact.id
      AND o.source_output_id IN (SELECT id FROM artifact)
)
WHERE id IN (
    SELECT o.id
    FROM pipeline_run_output AS o
    WHERE o.source_output_id IS NOT NULL
      AND o.source_output_id IN (SELECT id FROM artifact)
);

INSERT INTO artifact (
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, image_ref, local_image_sha256,
    source_artifact_id, created_at, artifact_registry_id, artifact_registry_name
)
SELECT
    ra.id, ra.project_id, ra.pipeline_run_id, ra.repository_id, ra.repository_name,
    ra.pipeline_id, ra.pipeline_name, ra.pipeline_stage_id, ra.stage_name, 'docker_image',
    ra.name, NULL, NULL, NULL, NULLIF(ra.image_ref, ''), NULLIF(ra.local_image_sha256, ''),
    COALESCE(
        (
            SELECT o.id
            FROM pipeline_run_output AS o
            WHERE ra.source_commit_sha IS NOT NULL
              AND o.pipeline_run_id = ra.pipeline_run_id
              AND o.pipeline_stage_id = ra.pipeline_stage_id
              AND o.collector = 'command'
              AND o.value_format = 'git_object_id'
              AND o.value = ra.source_commit_sha
            ORDER BY o.id
            LIMIT 1
        ),
        (
            SELECT o.id
            FROM pipeline_run_output AS o
            WHERE ra.source_commit_sha IS NOT NULL
              AND o.pipeline_run_id = ra.pipeline_run_id
              AND o.collector = 'command'
              AND o.value_format = 'git_object_id'
              AND o.value = ra.source_commit_sha
            ORDER BY o.id
            LIMIT 1
        )
    ),
    ra.created_at, ra.artifact_registry_id, NULLIF(ra.artifact_registry_name, '')
FROM registry_artifact AS ra;

DROP TABLE pipeline_run_output;
DROP TABLE registry_artifact;
