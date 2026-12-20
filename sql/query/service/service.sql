-- name: ListServicesByApplication :many
SELECT service.*
FROM service
WHERE application_id = sqlc.arg(application_id)
  AND project_id = sqlc.arg(project_id)
ORDER BY code;

-- name: ListServicesByVersion :many
SELECT service.*
FROM service
WHERE version_id = sqlc.arg(version_id)
  AND project_id = sqlc.arg(project_id)
ORDER BY code;

-- name: ServiceById :one
SELECT service.*
FROM service
WHERE service.id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: ServiceByProjectAndCode :one
SELECT service.*
FROM service
WHERE project_id = sqlc.arg(project_id)
  AND code = sqlc.arg(code);

-- name: InsertService :exec
INSERT INTO service (id, project_id, application_id, code, version_id, status, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(application_id), sqlc.arg(code), sqlc.arg(version_id), sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: UpdateServiceConfiguration :exec
UPDATE service
SET version_id = sqlc.arg(version_id), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: UpdateServiceStatus :exec
UPDATE service
SET status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: DeleteService :exec
DELETE FROM service
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: ServiceEnvByService :many
SELECT service_id, env_key, value
FROM service_env
WHERE service_id = sqlc.arg(service_id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_env.service_id
      AND service.project_id = sqlc.arg(project_id)
  )
ORDER BY env_key;

-- name: ServiceEnvByServices :many
SELECT se.service_id, se.env_key, se.value
FROM service_env se
INNER JOIN service s ON s.id = se.service_id
WHERE se.service_id IN (sqlc.slice('service_ids'))
  AND s.project_id = sqlc.arg(project_id)
ORDER BY se.service_id, se.env_key;

-- name: DeleteServiceEnv :exec
DELETE FROM service_env
WHERE service_id = sqlc.arg(service_id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_env.service_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceEnv :exec
INSERT INTO service_env (service_id, env_key, value)
SELECT sqlc.arg(service_id), sqlc.arg(env_key), sqlc.arg(value)
WHERE EXISTS (
  SELECT 1 FROM service
  WHERE service.id = sqlc.arg(service_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: TouchService :exec
UPDATE service
SET updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: ServiceComponentsByService :many
SELECT id, service_id, source_version_component_id, component_name, entrypoint_json, command_json, container_user, group_add_json, pull_policy, restart_policy, status, created_at, updated_at
FROM service_component
WHERE service_id = sqlc.arg(service_id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_component.service_id
      AND service.project_id = sqlc.arg(project_id)
  )
ORDER BY component_name;

-- name: ServiceComponentsByServices :many
SELECT sc.id, sc.service_id, sc.source_version_component_id, sc.component_name, sc.entrypoint_json, sc.command_json, sc.container_user, sc.group_add_json, sc.pull_policy, sc.restart_policy, sc.status, sc.created_at, sc.updated_at
FROM service_component sc
INNER JOIN service s ON s.id = sc.service_id
WHERE sc.service_id IN (sqlc.slice('service_ids'))
  AND s.project_id = sqlc.arg(project_id)
ORDER BY sc.service_id, sc.component_name;

-- name: ServiceComponentById :one
SELECT id, service_id, source_version_component_id, component_name, entrypoint_json, command_json, container_user, group_add_json, pull_policy, restart_policy, status, created_at, updated_at
FROM service_component
WHERE service_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_component.service_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: DeleteServiceComponents :exec
DELETE FROM service_component
WHERE service_id = sqlc.arg(service_id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_component.service_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceComponent :exec
INSERT INTO service_component (
  id, service_id, source_version_component_id, component_name, entrypoint_json, command_json, pull_policy, restart_policy, container_user, group_add_json, status, created_at, updated_at
) SELECT
  sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(source_version_component_id), sqlc.arg(component_name), sqlc.arg(entrypoint_json), sqlc.arg(command_json), sqlc.arg(pull_policy), sqlc.arg(restart_policy), sqlc.arg(container_user), sqlc.arg(group_add_json), sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(updated_at)
WHERE EXISTS (
  SELECT 1 FROM service
  WHERE service.id = sqlc.arg(service_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: UpdateServiceComponentOverlayFields :exec
UPDATE service_component
SET entrypoint_json = sqlc.arg(entrypoint_json), command_json = sqlc.arg(command_json), pull_policy = sqlc.arg(pull_policy), restart_policy = sqlc.arg(restart_policy), container_user = sqlc.arg(container_user), group_add_json = sqlc.arg(group_add_json), updated_at = sqlc.arg(updated_at)
WHERE service_component.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1 FROM service
    WHERE service.id = service_component.service_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: ServiceComponentEnvByComponents :many
SELECT service_component_id, env_key, value, state
FROM service_component_env
WHERE service_component_id IN (sqlc.slice('service_component_ids'))
ORDER BY service_component_id, env_key;

-- name: DeleteServiceComponentEnv :exec
DELETE FROM service_component_env
WHERE service_component_id = sqlc.arg(service_component_id)
  AND EXISTS (
    SELECT 1 FROM service_component
    JOIN service ON service.id = service_component.service_id
    WHERE service_component.id = service_component_env.service_component_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceComponentEnv :exec
INSERT INTO service_component_env (service_component_id, env_key, value, state)
SELECT sqlc.arg(service_component_id), sqlc.arg(env_key), sqlc.arg(value), sqlc.arg(state)
WHERE EXISTS (
  SELECT 1 FROM service_component
  JOIN service ON service.id = service_component.service_id
  WHERE service_component.id = sqlc.arg(service_component_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: ServiceComponentMountsByComponents :many
SELECT service_component_id, target, source, source_is_host_path, content, mode, ignore_if_exists, read_only, state
FROM service_component_mount
WHERE service_component_id IN (sqlc.slice('service_component_ids'))
ORDER BY service_component_id, target;

-- name: DeleteServiceComponentMounts :exec
DELETE FROM service_component_mount
WHERE service_component_id = sqlc.arg(service_component_id)
  AND EXISTS (
    SELECT 1 FROM service_component
    JOIN service ON service.id = service_component.service_id
    WHERE service_component.id = service_component_mount.service_component_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceComponentMount :exec
INSERT INTO service_component_mount (id, service_component_id, target, source, source_is_host_path, content, mode, ignore_if_exists, read_only, state)
SELECT sqlc.arg(id), sqlc.arg(service_component_id), sqlc.arg(target), sqlc.arg(source), sqlc.arg(source_is_host_path), sqlc.arg(content), sqlc.arg(mode), sqlc.arg(ignore_if_exists), sqlc.arg(read_only), sqlc.arg(state)
WHERE EXISTS (
  SELECT 1 FROM service_component
  JOIN service ON service.id = service_component.service_id
  WHERE service_component.id = sqlc.arg(service_component_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: ServiceComponentResourcesByComponents :many
SELECT service_component_id, limit_cpus, limit_memory, reservation_cpus, reservation_memory, state
FROM service_component_resource
WHERE service_component_id IN (sqlc.slice('service_component_ids'))
ORDER BY service_component_id;

-- name: DeleteServiceComponentResource :exec
DELETE FROM service_component_resource
WHERE service_component_id = sqlc.arg(service_component_id)
  AND EXISTS (
    SELECT 1 FROM service_component
    JOIN service ON service.id = service_component.service_id
    WHERE service_component.id = service_component_resource.service_component_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceComponentResource :exec
INSERT INTO service_component_resource (
  service_component_id, limit_cpus, limit_memory, reservation_cpus, reservation_memory, state
) SELECT
  sqlc.arg(service_component_id), sqlc.arg(limit_cpus), sqlc.arg(limit_memory), sqlc.arg(reservation_cpus), sqlc.arg(reservation_memory), sqlc.arg(state)
WHERE EXISTS (
  SELECT 1 FROM service_component
  JOIN service ON service.id = service_component.service_id
  WHERE service_component.id = sqlc.arg(service_component_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: ServiceComponentEndpointsByComponents :many
SELECT id, service_component_id, protocol, container_port, mode, bind_address, listen_port, entrypoint, path_prefix, state
FROM service_component_endpoint
WHERE service_component_id IN (sqlc.slice('service_component_ids'))
ORDER BY service_component_id, protocol, container_port;

-- name: DeleteServiceComponentEndpoints :exec
DELETE FROM service_component_endpoint
WHERE service_component_id = sqlc.arg(service_component_id)
  AND EXISTS (
    SELECT 1 FROM service_component
    JOIN service ON service.id = service_component.service_id
    WHERE service_component.id = service_component_endpoint.service_component_id
      AND service.project_id = sqlc.arg(project_id)
  );

-- name: InsertServiceComponentEndpoint :exec
INSERT INTO service_component_endpoint (
  id, service_component_id, protocol, container_port, mode, bind_address, listen_port, entrypoint, path_prefix, state
) SELECT
  sqlc.arg(id), sqlc.arg(service_component_id), sqlc.arg(protocol), sqlc.arg(container_port), sqlc.arg(mode), sqlc.arg(bind_address), sqlc.arg(listen_port), sqlc.arg(entrypoint), sqlc.arg(path_prefix), sqlc.arg(state)
WHERE EXISTS (
  SELECT 1 FROM service_component
  JOIN service ON service.id = service_component.service_id
  WHERE service_component.id = sqlc.arg(service_component_id)
    AND service.project_id = sqlc.arg(project_id)
);

-- name: CountServicesByProject :one
SELECT COUNT(*)
FROM service s
INNER JOIN application a ON a.id = s.application_id
INNER JOIN version v ON v.id = s.version_id
WHERE s.project_id = sqlc.arg(project_id)
  AND (
    CAST(sqlc.narg(application_id) AS CHAR) IS NULL
    OR s.application_id = sqlc.narg(application_id)
  )
  AND (
    CAST(sqlc.narg(status) AS CHAR) IS NULL
    OR s.status = sqlc.narg(status)
  )
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR a.name LIKE sqlc.narg(search_pattern)
    OR s.code LIKE sqlc.narg(search_pattern)
  );

-- name: ListServicesByProject :many
SELECT sqlc.embed(s),
       a.name AS application_name, a.code AS application_code, a.kind AS application_kind,
       v.label AS version_label
FROM service s
INNER JOIN application a ON a.id = s.application_id
INNER JOIN version v ON v.id = s.version_id
WHERE s.project_id = sqlc.arg(project_id)
  AND (
    CAST(sqlc.narg(application_id) AS CHAR) IS NULL
    OR s.application_id = sqlc.narg(application_id)
  )
  AND (
    CAST(sqlc.narg(status) AS CHAR) IS NULL
    OR s.status = sqlc.narg(status)
  )
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR a.name LIKE sqlc.narg(search_pattern)
    OR s.code LIKE sqlc.narg(search_pattern)
  )
ORDER BY s.id DESC
LIMIT ? OFFSET ?;

-- name: ServiceListItemById :one
SELECT sqlc.embed(s),
       a.name AS application_name, a.code AS application_code, a.kind AS application_kind,
       v.label AS version_label
FROM service s
INNER JOIN application a ON a.id = s.application_id
INNER JOIN version v ON v.id = s.version_id
WHERE s.id = sqlc.arg(id)
  AND s.project_id = sqlc.arg(project_id);

-- name: ListServicesByProjectAndKindAndStatus :many
SELECT sqlc.embed(s),
       a.name AS application_name, a.code AS application_code, a.kind AS application_kind,
       v.label AS version_label
FROM service s
INNER JOIN application a ON a.id = s.application_id
INNER JOIN version v ON v.id = s.version_id
WHERE s.project_id = sqlc.arg(project_id)
  AND a.kind = sqlc.arg(application_kind)
  AND s.status = sqlc.arg(status)
ORDER BY a.id DESC, s.code ASC;

-- name: UpdateServiceDeploymentDirectory :exec
UPDATE service SET deployment_directory = sqlc.arg(directory), directory_target_revision = sqlc.arg(target_revision), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: BindServiceRuntimeDirectory :execrows
UPDATE service SET runtime_directory = sqlc.arg(directory), runtime_target_revision = sqlc.arg(target_revision), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id) AND service.project_id = sqlc.arg(project_id)
  AND service.current_deployment_id = CAST(sqlc.arg(deployment_id) AS CHAR(26))
  AND EXISTS (SELECT 1 FROM environment e WHERE e.project_id = service.project_id AND e.target_revision = sqlc.arg(target_revision))
  AND EXISTS (SELECT 1 FROM deployment d WHERE d.id = sqlc.arg(deployment_id) AND d.service_id = service.id AND d.status = 'running');

-- name: DirectoryServices :many
SELECT service.* FROM service WHERE project_id = sqlc.arg(project_id);

-- name: UpdateServiceObservedStatus :execrows
UPDATE service SET status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id) AND service.project_id = sqlc.arg(project_id)
  AND service.code = sqlc.arg(code)
  AND service.version_id = sqlc.arg(version_id)
  AND service.deployment_directory = sqlc.arg(deployment_directory)
  AND service.directory_target_revision = sqlc.arg(directory_target_revision)
  AND service.runtime_directory = sqlc.arg(runtime_directory)
  AND service.runtime_target_revision = sqlc.arg(runtime_target_revision)
  AND service.status = sqlc.arg(previous_status)
  AND COALESCE(service.current_deployment_id, '') = COALESCE(sqlc.narg(current_deployment_id), '')
  AND EXISTS (SELECT 1 FROM environment e WHERE e.id = sqlc.arg(environment_id) AND e.project_id = service.project_id AND e.target_revision = sqlc.arg(target_revision))
  AND NOT EXISTS (SELECT 1 FROM deployment d WHERE d.id = service.current_deployment_id AND d.project_id = service.project_id AND d.service_id = service.id AND d.status IN ('waiting_to_run', 'running'));

-- name: SetServiceCurrentDeployment :execrows
UPDATE service SET current_deployment_id = CAST(sqlc.arg(deployment_id) AS CHAR(26)), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id) AND service.project_id = sqlc.arg(project_id)
  AND EXISTS (SELECT 1 FROM deployment d WHERE d.id = sqlc.arg(deployment_id) AND d.service_id = service.id AND d.project_id = service.project_id AND d.status = 'waiting_to_run');

-- name: UpdateServiceDeploymentResult :execrows
UPDATE service
SET status = sqlc.arg(status), version_id = COALESCE(sqlc.narg(version_id), version_id), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id) AND service.project_id = sqlc.arg(project_id)
  AND service.current_deployment_id = CAST(sqlc.arg(deployment_id) AS CHAR(26))
  AND EXISTS (SELECT 1 FROM deployment d WHERE d.id = sqlc.arg(deployment_id) AND d.service_id = service.id AND d.project_id = service.project_id AND d.status IN (sqlc.arg(running_status), sqlc.arg(fallback_status)));

-- name: ReconcileServiceAfterCancellation :execrows
UPDATE service SET status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE service.id = sqlc.arg(id) AND service.project_id = sqlc.arg(project_id)
  AND service.current_deployment_id = CAST(sqlc.arg(deployment_id) AS CHAR(26))
  AND EXISTS (SELECT 1 FROM deployment d WHERE d.id = sqlc.arg(deployment_id) AND d.service_id = service.id AND d.project_id = service.project_id AND d.status = 'canceled');
