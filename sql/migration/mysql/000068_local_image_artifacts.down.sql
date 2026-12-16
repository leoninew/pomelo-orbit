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
    NULL, ra.created_at
FROM registry_artifact AS ra
WHERE ra.storage_type = 'local';

UPDATE pipeline_run_output AS o
INNER JOIN registry_artifact AS ra ON ra.id = o.id AND ra.storage_type = 'local'
INNER JOIN pipeline_run_output AS src
    ON src.pipeline_run_id = ra.pipeline_run_id
   AND src.pipeline_stage_id = ra.pipeline_stage_id
   AND src.collector = 'command'
   AND src.value_format = 'git_object_id'
   AND src.value = ra.source_commit_sha
SET o.source_output_id = src.id
WHERE ra.source_commit_sha IS NOT NULL
  AND o.source_output_id IS NULL;

UPDATE pipeline_run_output AS o
INNER JOIN registry_artifact AS ra ON ra.id = o.id AND ra.storage_type = 'local'
INNER JOIN pipeline_run_output AS src
    ON src.pipeline_run_id = ra.pipeline_run_id
   AND src.collector = 'command'
   AND src.value_format = 'git_object_id'
   AND src.value = ra.source_commit_sha
SET o.source_output_id = src.id
WHERE ra.source_commit_sha IS NOT NULL
  AND o.source_output_id IS NULL;

UPDATE version_component
SET artifact_id = NULL
WHERE artifact_id IN (
    SELECT id FROM registry_artifact WHERE storage_type = 'local'
);

DELETE FROM registry_artifact
WHERE storage_type = 'local';

ALTER TABLE registry_artifact
    DROP INDEX idx_registry_artifact_project_storage,
    DROP CHECK chk_registry_artifact_storage_type,
    DROP COLUMN storage_type;
