-- name: InsertRegistryArtifact :exec
INSERT INTO registry_artifact (
    id, project_id, storage_type, artifact_registry_id, artifact_registry_name,
    registry_host, registry_namespace, image_name, tag, image_ref,
    remote_digest, local_image_sha256, name, pipeline_run_id,
    repository_id, repository_name, pipeline_id, pipeline_name,
    pipeline_stage_id, stage_name, source_commit_sha, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(storage_type), sqlc.arg(artifact_registry_id), sqlc.arg(artifact_registry_name),
    sqlc.arg(registry_host), sqlc.arg(registry_namespace), sqlc.arg(image_name), sqlc.arg(tag), sqlc.arg(image_ref),
    sqlc.arg(remote_digest), sqlc.arg(local_image_sha256), sqlc.arg(name), sqlc.arg(pipeline_run_id),
    sqlc.arg(repository_id), sqlc.arg(repository_name), sqlc.arg(pipeline_id), sqlc.arg(pipeline_name),
    sqlc.arg(pipeline_stage_id), sqlc.arg(stage_name), sqlc.arg(source_commit_sha), sqlc.arg(created_at)
);

-- name: CountRegistryArtifacts :one
SELECT COUNT(*)
FROM registry_artifact AS ra
WHERE ra.project_id = sqlc.arg(project_id)
  AND (CAST(sqlc.narg(storage_type) AS CHAR) IS NULL OR ra.storage_type = sqlc.narg(storage_type))
  AND (CAST(sqlc.narg(artifact_registry_id) AS CHAR) IS NULL OR ra.artifact_registry_id = sqlc.narg(artifact_registry_id))
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR ra.repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR ra.pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(image_name) AS CHAR) IS NULL OR ra.image_name = sqlc.narg(image_name))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(ra.image_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.tag) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.image_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.stage_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.artifact_registry_name) LIKE sqlc.narg(search_pattern));

-- name: ListRegistryArtifacts :many
SELECT
    ra.id,
    ra.project_id,
    ra.storage_type,
    ra.artifact_registry_id,
    ra.artifact_registry_name,
    ra.registry_host,
    ra.registry_namespace,
    ra.image_name,
    ra.tag,
    ra.image_ref,
    ra.remote_digest,
    ra.local_image_sha256,
    ra.name,
    ra.pipeline_run_id,
    CASE WHEN pr.id IS NOT NULL THEN 1 ELSE 0 END AS pipeline_run_exists,
    ra.repository_id,
    ra.repository_name,
    ra.pipeline_id,
    ra.pipeline_name,
    ra.pipeline_stage_id,
    ra.stage_name,
    ra.source_commit_sha,
    application.id AS application_id,
    application.name AS application_name,
    source_version.id AS source_version_id,
    source_version.label AS source_version_label,
    generated_version.id AS generated_version_id,
    generated_version.label AS generated_version_label,
    version_component.id AS version_component_id,
    version_component.name AS version_component_name,
    ra.created_at
FROM registry_artifact AS ra
LEFT JOIN pipeline_run AS pr ON pr.id = ra.pipeline_run_id
LEFT JOIN version_component ON version_component.id = (
    SELECT MIN(vc.id)
    FROM version_component AS vc
    JOIN version AS v ON v.id = vc.version_id
    JOIN application AS a ON a.id = v.application_id
    WHERE vc.artifact_id = ra.id
      AND a.project_id = ra.project_id
)
LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id
LEFT JOIN application ON application.id = generated_version.application_id
LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id
WHERE ra.project_id = sqlc.arg(project_id)
  AND (CAST(sqlc.narg(storage_type) AS CHAR) IS NULL OR ra.storage_type = sqlc.narg(storage_type))
  AND (CAST(sqlc.narg(artifact_registry_id) AS CHAR) IS NULL OR ra.artifact_registry_id = sqlc.narg(artifact_registry_id))
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR ra.repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR ra.pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(image_name) AS CHAR) IS NULL OR ra.image_name = sqlc.narg(image_name))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(ra.image_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.tag) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.image_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.stage_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.artifact_registry_name) LIKE sqlc.narg(search_pattern))
ORDER BY ra.id DESC
LIMIT ? OFFSET ?;

-- name: ListRegistryArtifactsByRun :many
SELECT
    ra.id,
    ra.project_id,
    ra.storage_type,
    ra.artifact_registry_id,
    ra.artifact_registry_name,
    ra.registry_host,
    ra.registry_namespace,
    ra.image_name,
    ra.tag,
    ra.image_ref,
    ra.remote_digest,
    ra.local_image_sha256,
    ra.name,
    ra.pipeline_run_id,
    CASE WHEN pr.id IS NOT NULL THEN 1 ELSE 0 END AS pipeline_run_exists,
    ra.repository_id,
    ra.repository_name,
    ra.pipeline_id,
    ra.pipeline_name,
    ra.pipeline_stage_id,
    ra.stage_name,
    ra.source_commit_sha,
    application.id AS application_id,
    application.name AS application_name,
    source_version.id AS source_version_id,
    source_version.label AS source_version_label,
    generated_version.id AS generated_version_id,
    generated_version.label AS generated_version_label,
    version_component.id AS version_component_id,
    version_component.name AS version_component_name,
    ra.created_at
FROM registry_artifact AS ra
LEFT JOIN pipeline_run AS pr ON pr.id = ra.pipeline_run_id
LEFT JOIN version_component ON version_component.id = (
    SELECT MIN(vc.id)
    FROM version_component AS vc
    JOIN version AS v ON v.id = vc.version_id
    JOIN application AS a ON a.id = v.application_id
    WHERE vc.artifact_id = ra.id
      AND a.project_id = ra.project_id
)
LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id
LEFT JOIN application ON application.id = generated_version.application_id
LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id
WHERE ra.pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND ra.project_id = sqlc.arg(project_id)
ORDER BY ra.created_at, ra.id;

-- name: RegistryArtifactById :one
SELECT
    ra.id,
    ra.project_id,
    ra.storage_type,
    ra.artifact_registry_id,
    ra.artifact_registry_name,
    ra.registry_host,
    ra.registry_namespace,
    ra.image_name,
    ra.tag,
    ra.image_ref,
    ra.remote_digest,
    ra.local_image_sha256,
    ra.name,
    ra.pipeline_run_id,
    CASE WHEN pr.id IS NOT NULL THEN 1 ELSE 0 END AS pipeline_run_exists,
    ra.repository_id,
    ra.repository_name,
    ra.pipeline_id,
    ra.pipeline_name,
    ra.pipeline_stage_id,
    ra.stage_name,
    ra.source_commit_sha,
    application.id AS application_id,
    application.name AS application_name,
    source_version.id AS source_version_id,
    source_version.label AS source_version_label,
    generated_version.id AS generated_version_id,
    generated_version.label AS generated_version_label,
    version_component.id AS version_component_id,
    version_component.name AS version_component_name,
    ra.created_at
FROM registry_artifact AS ra
LEFT JOIN pipeline_run AS pr ON pr.id = ra.pipeline_run_id
LEFT JOIN version_component ON version_component.id = (
    SELECT MIN(vc.id)
    FROM version_component AS vc
    JOIN version AS v ON v.id = vc.version_id
    JOIN application AS a ON a.id = v.application_id
    WHERE vc.artifact_id = ra.id
      AND a.project_id = ra.project_id
)
LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id
LEFT JOIN application ON application.id = generated_version.application_id
LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id
WHERE ra.id = sqlc.arg(id)
  AND ra.project_id = sqlc.arg(project_id);

-- name: CountSharedRegistryArtifacts :one
SELECT COUNT(*)
FROM registry_artifact AS ra
WHERE ra.storage_type = 'registry'
  AND EXISTS (
      SELECT 1 FROM project_member AS pm
      WHERE pm.project_id = ra.project_id
        AND pm.user_id = sqlc.arg(user_id)
  )
  AND (CAST(sqlc.narg(artifact_registry_id) AS CHAR) IS NULL OR ra.artifact_registry_id = sqlc.narg(artifact_registry_id))
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR ra.repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR ra.pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(image_name) AS CHAR) IS NULL OR ra.image_name = sqlc.narg(image_name))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(ra.image_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.tag) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.image_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.stage_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.artifact_registry_name) LIKE sqlc.narg(search_pattern));

-- name: ListSharedRegistryArtifacts :many
SELECT
    ra.id,
    ra.project_id,
    ra.storage_type,
    ra.artifact_registry_id,
    ra.artifact_registry_name,
    ra.registry_host,
    ra.registry_namespace,
    ra.image_name,
    ra.tag,
    ra.image_ref,
    ra.remote_digest,
    ra.local_image_sha256,
    ra.name,
    ra.pipeline_run_id,
    CASE WHEN pr.id IS NOT NULL THEN 1 ELSE 0 END AS pipeline_run_exists,
    ra.repository_id,
    ra.repository_name,
    ra.pipeline_id,
    ra.pipeline_name,
    ra.pipeline_stage_id,
    ra.stage_name,
    ra.source_commit_sha,
    application.id AS application_id,
    application.name AS application_name,
    source_version.id AS source_version_id,
    source_version.label AS source_version_label,
    generated_version.id AS generated_version_id,
    generated_version.label AS generated_version_label,
    version_component.id AS version_component_id,
    version_component.name AS version_component_name,
    ra.created_at
FROM registry_artifact AS ra
LEFT JOIN pipeline_run AS pr ON pr.id = ra.pipeline_run_id
LEFT JOIN version_component ON version_component.id = (
    SELECT MIN(vc.id)
    FROM version_component AS vc
    JOIN version AS v ON v.id = vc.version_id
    JOIN application AS a ON a.id = v.application_id
    WHERE vc.artifact_id = ra.id
      AND a.project_id = ra.project_id
)
LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id
LEFT JOIN application ON application.id = generated_version.application_id
LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id
WHERE ra.storage_type = 'registry'
  AND EXISTS (
      SELECT 1 FROM project_member AS pm
      WHERE pm.project_id = ra.project_id
        AND pm.user_id = sqlc.arg(user_id)
  )
  AND (CAST(sqlc.narg(artifact_registry_id) AS CHAR) IS NULL OR ra.artifact_registry_id = sqlc.narg(artifact_registry_id))
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR ra.repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR ra.pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(image_name) AS CHAR) IS NULL OR ra.image_name = sqlc.narg(image_name))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(ra.image_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.tag) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.image_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.stage_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(ra.artifact_registry_name) LIKE sqlc.narg(search_pattern))
ORDER BY ra.id DESC
LIMIT ? OFFSET ?;

-- name: SharedRegistryArtifactById :one
SELECT
    ra.id,
    ra.project_id,
    ra.storage_type,
    ra.artifact_registry_id,
    ra.artifact_registry_name,
    ra.registry_host,
    ra.registry_namespace,
    ra.image_name,
    ra.tag,
    ra.image_ref,
    ra.remote_digest,
    ra.local_image_sha256,
    ra.name,
    ra.pipeline_run_id,
    CASE WHEN pr.id IS NOT NULL THEN 1 ELSE 0 END AS pipeline_run_exists,
    ra.repository_id,
    ra.repository_name,
    ra.pipeline_id,
    ra.pipeline_name,
    ra.pipeline_stage_id,
    ra.stage_name,
    ra.source_commit_sha,
    application.id AS application_id,
    application.name AS application_name,
    source_version.id AS source_version_id,
    source_version.label AS source_version_label,
    generated_version.id AS generated_version_id,
    generated_version.label AS generated_version_label,
    version_component.id AS version_component_id,
    version_component.name AS version_component_name,
    ra.created_at
FROM registry_artifact AS ra
LEFT JOIN pipeline_run AS pr ON pr.id = ra.pipeline_run_id
LEFT JOIN version_component ON version_component.id = (
    SELECT MIN(vc.id)
    FROM version_component AS vc
    JOIN version AS v ON v.id = vc.version_id
    JOIN application AS a ON a.id = v.application_id
    WHERE vc.artifact_id = ra.id
      AND a.project_id = ra.project_id
)
LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id
LEFT JOIN application ON application.id = generated_version.application_id
LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id
WHERE ra.id = sqlc.arg(id)
  AND ra.storage_type = 'registry'
  AND EXISTS (
      SELECT 1 FROM project_member AS pm
      WHERE pm.project_id = ra.project_id
        AND pm.user_id = sqlc.arg(user_id)
  );
