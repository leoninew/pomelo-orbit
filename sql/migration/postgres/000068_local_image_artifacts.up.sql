ALTER TABLE registry_artifact
    ADD COLUMN storage_type TEXT NOT NULL DEFAULT 'registry' CHECK (storage_type IN ('registry', 'local'));

CREATE INDEX IF NOT EXISTS idx_registry_artifact_project_storage
    ON registry_artifact(project_id, storage_type, id);

WITH local_images AS (
    SELECT
        o.id,
        COALESCE(o.project_id, pr.project_id, (SELECT id FROM project ORDER BY id LIMIT 1)) AS project_id,
        COALESCE(o.image_ref, '') AS ref,
        COALESCE(o.local_image_sha256, '') AS local_image_sha256,
        o.name,
        o.pipeline_run_id,
        o.repository_id,
        o.repository_name,
        o.pipeline_id,
        o.pipeline_name,
        o.pipeline_stage_id,
        o.stage_name,
        sa.value AS source_commit_sha,
        o.created_at
    FROM pipeline_run_output AS o
    LEFT JOIN pipeline_run AS pr ON pr.id = o.pipeline_run_id
    LEFT JOIN pipeline_run_output AS sa ON sa.id = o.source_output_id AND sa.value_format = 'git_object_id'
    WHERE o.collector = 'docker_image'
),
strip_digest AS (
    SELECT
        local_images.*,
        CASE WHEN STRPOS(ref, '@') > 0 THEN SUBSTRING(ref FROM 1 FOR STRPOS(ref, '@') - 1) ELSE ref END AS ref_no_digest
    FROM local_images
),
find_delimiters AS (
    SELECT
        strip_digest.*,
        LENGTH(RTRIM(ref_no_digest, REPLACE(ref_no_digest, '/', ''))) AS last_slash_pos,
        LENGTH(RTRIM(ref_no_digest, REPLACE(ref_no_digest, ':', ''))) AS last_colon_pos
    FROM strip_digest
)
INSERT INTO registry_artifact (
    id, project_id, storage_type, artifact_registry_id, artifact_registry_name,
    registry_host, registry_namespace, image_name, tag, image_ref,
    remote_digest, local_image_sha256, name, pipeline_run_id,
    repository_id, repository_name, pipeline_id, pipeline_name,
    pipeline_stage_id, stage_name, source_commit_sha, created_at
)
SELECT
    id,
    project_id,
    'local',
    NULL,
    '',
    '',
    '',
    COALESCE(
        NULLIF(
            CASE
                WHEN last_colon_pos > last_slash_pos THEN SUBSTRING(ref_no_digest FROM 1 FOR last_colon_pos - 1)
                ELSE ref_no_digest
            END,
            ''
        ),
        name
    ),
    CASE
        WHEN last_colon_pos > last_slash_pos THEN SUBSTRING(ref_no_digest FROM last_colon_pos + 1)
        ELSE ''
    END,
    ref,
    NULL,
    local_image_sha256,
    name,
    pipeline_run_id,
    repository_id,
    repository_name,
    pipeline_id,
    pipeline_name,
    pipeline_stage_id,
    stage_name,
    source_commit_sha,
    created_at
FROM find_delimiters;

UPDATE version_component
SET artifact_id = (
    SELECT MIN(ra.id)
    FROM pipeline_run_version_binding AS b
    INNER JOIN registry_artifact AS ra ON ra.pipeline_run_id = b.pipeline_run_id
    WHERE b.generated_version_id = version_component.version_id
      AND ra.storage_type = 'local'
      AND ra.local_image_sha256 = version_component.artifact_local_image_sha256
      AND (version_component.artifact_name IS NULL OR version_component.artifact_name = '' OR ra.name = version_component.artifact_name)
      AND (version_component.artifact_image_ref IS NULL OR version_component.artifact_image_ref = '' OR ra.image_ref = version_component.artifact_image_ref)
)
WHERE artifact_id IS NULL
  AND artifact_local_image_sha256 IS NOT NULL
  AND EXISTS (
      SELECT 1
      FROM pipeline_run_version_binding AS b
      INNER JOIN registry_artifact AS ra ON ra.pipeline_run_id = b.pipeline_run_id
      WHERE b.generated_version_id = version_component.version_id
        AND ra.storage_type = 'local'
        AND ra.local_image_sha256 = version_component.artifact_local_image_sha256
        AND (version_component.artifact_name IS NULL OR version_component.artifact_name = '' OR ra.name = version_component.artifact_name)
        AND (version_component.artifact_image_ref IS NULL OR version_component.artifact_image_ref = '' OR ra.image_ref = version_component.artifact_image_ref)
  );

DELETE FROM pipeline_run_output
WHERE collector = 'docker_image';
