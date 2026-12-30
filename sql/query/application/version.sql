-- name: ListVersions :many
SELECT id, application_id, label, status, created_from_version_id, note, component_summary, created_at, updated_at
FROM version
WHERE application_id = sqlc.arg(application_id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  )
ORDER BY id DESC;

-- name: CountVersions :one
SELECT COUNT(*)
FROM version
WHERE application_id = sqlc.arg(application_id)
	AND EXISTS (
	  SELECT 1 FROM application
	  WHERE application.id = version.application_id
	    AND application.project_id = sqlc.arg(project_id)
	)
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR label LIKE sqlc.narg(search_pattern)
    OR note LIKE sqlc.narg(search_pattern));

-- name: ListVersionsPage :many
SELECT id, application_id, label, status, created_from_version_id, note, component_summary, created_at, updated_at
FROM version
WHERE application_id = sqlc.arg(application_id)
	AND EXISTS (
	  SELECT 1 FROM application
	  WHERE application.id = version.application_id
	    AND application.project_id = sqlc.arg(project_id)
	)
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR label LIKE sqlc.narg(search_pattern)
    OR note LIKE sqlc.narg(search_pattern))
ORDER BY id DESC
LIMIT ? OFFSET ?;

-- name: VersionById :one
SELECT id, application_id, label, status, created_from_version_id, note, component_summary, created_at, updated_at
FROM version
WHERE version.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: LatestVersionByApplication :one
SELECT id, application_id, label, status, created_from_version_id, note, component_summary, created_at, updated_at
FROM version
WHERE application_id = sqlc.arg(application_id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  )
ORDER BY id DESC
LIMIT 1;

-- name: CreateVersion :exec
INSERT INTO version (id, application_id, label, status, created_from_version_id, note, component_summary, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateVersion :exec
UPDATE version
SET label = sqlc.arg(label), status = sqlc.arg(status), note = sqlc.arg(note), component_summary = sqlc.arg(component_summary), updated_at = sqlc.arg(updated_at)
WHERE version.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: UpdateVersionComponentSummary :exec
UPDATE version
SET component_summary = sqlc.arg(component_summary), updated_at = sqlc.arg(updated_at)
WHERE version.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: ClearVersionForkRefs :exec
UPDATE version
SET created_from_version_id = NULL
WHERE created_from_version_id = sqlc.arg(version_id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: DeleteVersionComponents :exec
DELETE FROM version_component
WHERE version_id = sqlc.arg(version_id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: DeleteVersion :exec
DELETE FROM version
WHERE version.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM application
    WHERE application.id = version.application_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: VersionComponentsByVersion :many
SELECT
    version_component.*,
    COALESCE(artifact_registry.name, '') AS artifact_registry_name,
    COALESCE(artifact_registry.host, '') AS artifact_registry_host,
    COALESCE(artifact_registry.namespace, '') AS artifact_registry_namespace
FROM version_component
LEFT JOIN artifact_registry ON artifact_registry.id = version_component.artifact_registry_id
WHERE version_component.version_id = sqlc.arg(version_id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  )
ORDER BY version_component.name;

-- name: VersionComponentsByVersions :many
SELECT
    version_component.*,
    COALESCE(artifact_registry.name, '') AS artifact_registry_name,
    COALESCE(artifact_registry.host, '') AS artifact_registry_host,
    COALESCE(artifact_registry.namespace, '') AS artifact_registry_namespace
FROM version_component
LEFT JOIN artifact_registry ON artifact_registry.id = version_component.artifact_registry_id
WHERE version_component.version_id IN (sqlc.slice('version_ids'))
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  )
ORDER BY version_component.version_id, version_component.name;

-- name: VersionComponentById :one
SELECT
    version_component.*,
    COALESCE(artifact_registry.name, '') AS artifact_registry_name,
    COALESCE(artifact_registry.host, '') AS artifact_registry_host,
    COALESCE(artifact_registry.namespace, '') AS artifact_registry_namespace
FROM version_component
LEFT JOIN artifact_registry ON artifact_registry.id = version_component.artifact_registry_id
WHERE version_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: InsertVersionComponent :exec
INSERT INTO version_component (
  id, version_id, name, image, artifact_registry_id, artifact_id, artifact_name, artifact_image_ref, artifact_local_image_sha256, artifact_source_commit_sha, entrypoint_json, command_json, pull_policy, restart_policy, container_user, group_add_json, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateVersionComponentBasic :exec
UPDATE version_component
SET name = sqlc.arg(name),
    image = sqlc.arg(image),
    artifact_registry_id = sqlc.arg(artifact_registry_id),
    artifact_id = sqlc.arg(artifact_id),
    artifact_name = sqlc.arg(artifact_name),
    artifact_image_ref = sqlc.arg(artifact_image_ref),
    artifact_local_image_sha256 = sqlc.arg(artifact_local_image_sha256),
    artifact_source_commit_sha = sqlc.arg(artifact_source_commit_sha),
    entrypoint_json = sqlc.arg(entrypoint_json),
    command_json = sqlc.arg(command_json),
    pull_policy = sqlc.arg(pull_policy),
    restart_policy = sqlc.arg(restart_policy),
    updated_at = sqlc.arg(updated_at)
WHERE version_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: UpdateVersionComponentIdentity :exec
UPDATE version_component
SET container_user = sqlc.arg(container_user), group_add_json = sqlc.arg(group_add_json), updated_at = sqlc.arg(updated_at)
WHERE version_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: TouchVersionComponent :exec
UPDATE version_component
SET updated_at = sqlc.arg(updated_at)
WHERE version_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: DeleteVersionComponent :exec
DELETE FROM version_component
WHERE version_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM version
    JOIN application ON application.id = version.application_id
    WHERE version.id = version_component.version_id
      AND application.project_id = sqlc.arg(project_id)
  );

-- name: InsertVersionComponentEnv :exec
INSERT INTO version_component_env (component_id, env_key, value, position)
VALUES (?, ?, ?, ?);

-- name: VersionComponentEnvByComponents :many
SELECT component_id, env_key, value, position
FROM version_component_env
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentEnv :exec
DELETE FROM version_component_env
WHERE component_id = ?;

-- name: InsertVersionComponentEndpoint :exec
INSERT INTO version_component_endpoint (
  component_id, protocol, container_port, mode, bind_address, listen_port, entrypoint, path_prefix, position
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: VersionComponentEndpointsByComponents :many
SELECT component_id, protocol, container_port, mode, bind_address, listen_port, entrypoint, path_prefix, position
FROM version_component_endpoint
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentEndpoints :exec
DELETE FROM version_component_endpoint
WHERE component_id = ?;

-- name: InsertVersionComponentMount :exec
INSERT INTO version_component_mount (
  component_id, source_type, source, target, read_only, source_is_host_path, shared, content, mode, ignore_if_exists, position
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: VersionComponentMountsByComponents :many
SELECT component_id, source_type, source, target, read_only, source_is_host_path, shared, content, mode, ignore_if_exists, position
FROM version_component_mount
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentMounts :exec
DELETE FROM version_component_mount
WHERE component_id = ?;

-- name: InsertVersionComponentDependency :exec
INSERT INTO version_component_dependency (component_id, depends_on_name, `condition`, position)
VALUES (?, ?, ?, ?);

-- name: VersionComponentDependenciesByComponents :many
SELECT component_id, depends_on_name, `condition`, position
FROM version_component_dependency
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentDependencies :exec
DELETE FROM version_component_dependency
WHERE component_id = ?;

-- name: InsertVersionComponentHealthcheck :exec
INSERT INTO version_component_healthcheck (
  component_id, test_mode, test, `interval`, timeout, retries, start_period, start_interval, disabled
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: VersionComponentHealthchecksByComponents :many
SELECT component_id, test_mode, test, `interval`, timeout, retries, start_period, start_interval, disabled
FROM version_component_healthcheck
WHERE component_id IN (sqlc.slice('component_ids'));

-- name: DeleteVersionComponentHealthcheck :exec
DELETE FROM version_component_healthcheck
WHERE component_id = ?;

-- name: InsertVersionComponentResource :exec
INSERT INTO version_component_resource (
  component_id, limit_cpus, limit_memory, reservation_cpus, reservation_memory
) VALUES (?, ?, ?, ?, ?);

-- name: VersionComponentResourcesByComponents :many
SELECT component_id, limit_cpus, limit_memory, reservation_cpus, reservation_memory
FROM version_component_resource
WHERE component_id IN (sqlc.slice('component_ids'));

-- name: DeleteVersionComponentResource :exec
DELETE FROM version_component_resource
WHERE component_id = ?;

-- name: InsertVersionComponentTmpfs :exec
INSERT INTO version_component_tmpfs (component_id, target, size_bytes, mode, position)
VALUES (?, ?, ?, ?, ?);

-- name: VersionComponentTmpfsByComponents :many
SELECT component_id, target, size_bytes, mode, position
FROM version_component_tmpfs
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentTmpfs :exec
DELETE FROM version_component_tmpfs
WHERE component_id = ?;

-- name: InsertVersionComponentUlimit :exec
INSERT INTO version_component_ulimit (component_id, name, soft, hard, position)
VALUES (?, ?, ?, ?, ?);

-- name: VersionComponentUlimitsByComponents :many
SELECT component_id, name, soft, hard, position
FROM version_component_ulimit
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentUlimits :exec
DELETE FROM version_component_ulimit
WHERE component_id = ?;

-- name: InsertVersionComponentDevice :exec
INSERT INTO version_component_device (component_id, driver, device_count, capabilities_json, position)
VALUES (?, ?, ?, ?, ?);

-- name: VersionComponentDevicesByComponents :many
SELECT component_id, driver, device_count, capabilities_json, position
FROM version_component_device
WHERE component_id IN (sqlc.slice('component_ids'))
ORDER BY component_id, position;

-- name: DeleteVersionComponentDevices :exec
DELETE FROM version_component_device
WHERE component_id = ?;

-- name: RenameVersionComponentDependencies :exec
UPDATE version_component_dependency
SET depends_on_name = sqlc.arg(new_name)
WHERE component_id IN (
  SELECT version_component.id
  FROM version_component
  JOIN version ON version.id = version_component.version_id
  JOIN application ON application.id = version.application_id
  WHERE version_component.version_id = sqlc.arg(version_id)
    AND application.project_id = sqlc.arg(project_id)
)
  AND depends_on_name = sqlc.arg(old_name);
