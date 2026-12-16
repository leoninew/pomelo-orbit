CREATE TABLE IF NOT EXISTS artifact (
    id VARCHAR(26) PRIMARY KEY,
    project_id VARCHAR(26),
    pipeline_run_id VARCHAR(26) NOT NULL,
    repository_id VARCHAR(26) NOT NULL DEFAULT '',
    repository_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_id VARCHAR(26) NOT NULL DEFAULT '',
    pipeline_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_stage_id VARCHAR(26) NOT NULL,
    stage_name VARCHAR(255) NOT NULL,
    collector VARCHAR(64) NOT NULL,
    name VARCHAR(255) NOT NULL,
    location VARCHAR(1024),
    value TEXT,
    value_format VARCHAR(64),
    image_ref VARCHAR(512),
    local_image_sha256 VARCHAR(128),
    source_artifact_id VARCHAR(26),
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    artifact_registry_id VARCHAR(26) NULL,
    artifact_registry_name VARCHAR(255) NULL,
    INDEX idx_artifact_run (pipeline_run_id),
    INDEX idx_artifact_run_stage (pipeline_run_id, pipeline_stage_id),
    INDEX idx_artifact_repository (repository_id),
    INDEX idx_artifact_project (project_id),
    INDEX idx_artifact_pipeline (pipeline_id),
    INDEX idx_artifact_registry (artifact_registry_id),
    CONSTRAINT fk_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE SET NULL
) ENGINE=InnoDB;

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

UPDATE artifact AS a
INNER JOIN pipeline_run_output AS o ON o.id = a.id
INNER JOIN artifact AS src ON src.id = o.source_output_id
SET a.source_artifact_id = src.id
WHERE o.source_output_id IS NOT NULL;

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
