INSERT INTO pipeline_run_output (
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, image_ref, local_image_sha256,
    source_output_id, created_at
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
    ra.created_at
FROM registry_artifact AS ra
WHERE ra.storage_type = 'local';

UPDATE version_component
SET artifact_id = NULL
WHERE artifact_id IN (
    SELECT id FROM registry_artifact WHERE storage_type = 'local'
);

DELETE FROM registry_artifact
WHERE storage_type = 'local';

DROP INDEX IF EXISTS idx_registry_artifact_project_storage;
ALTER TABLE registry_artifact DROP COLUMN storage_type;
