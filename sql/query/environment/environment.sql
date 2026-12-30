-- name: EnvironmentByProjectId :one
SELECT id, project_id, code, platform, workspace_root, target_revision,
       gateway_application_id, created_at, updated_at
FROM environment
WHERE project_id = sqlc.arg(project_id);

-- name: CreateEnvironment :exec
INSERT INTO environment (
  id, project_id, code, platform, workspace_root, target_revision,
  gateway_application_id, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(code), sqlc.arg(platform), sqlc.arg(workspace_root), sqlc.arg(target_revision),
  sqlc.arg(gateway_application_id), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: UpdateEnvironment :exec
UPDATE environment
SET code = sqlc.arg(code),
    platform = sqlc.arg(platform),
    workspace_root = sqlc.arg(workspace_root),
    target_revision = sqlc.arg(target_revision),
    gateway_application_id = sqlc.arg(gateway_application_id),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: BindGatewayApplication :execrows
UPDATE environment
SET gateway_application_id = sqlc.arg(gateway_application_id), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND gateway_application_id IS NULL;

-- name: UnbindGatewayApplication :execrows
UPDATE environment
SET gateway_application_id = NULL, updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND gateway_application_id = sqlc.arg(gateway_application_id);

-- name: EnvironmentAccessById :one
SELECT a.id, a.environment_id, a.name, a.target_type, a.local_slot, a.local_node_id,
       a.host, a.port, a.username,
       c.id AS ssh_credential_id, c.revision AS ssh_credential_revision,
       a.host_key_fingerprint, a.host_identity_policy, a.revision,
       a.last_probe_revision, a.last_probe_status, a.last_probe_at, a.last_probe_diagnostic,
       a.created_at, a.updated_at
FROM environment_access a
LEFT JOIN environment_credential c ON c.access_id = a.id AND a.target_type = 'ssh'
WHERE a.id = sqlc.arg(id);

-- name: ListEnvironmentAccessesByEnvironment :many
SELECT a.id, a.environment_id, a.name, a.target_type, a.local_slot, a.local_node_id,
       a.host, a.port, a.username,
       c.id AS ssh_credential_id, c.revision AS ssh_credential_revision,
       a.host_key_fingerprint, a.host_identity_policy, a.revision,
       a.last_probe_revision, a.last_probe_status, a.last_probe_at, a.last_probe_diagnostic,
       a.created_at, a.updated_at
FROM environment_access a
LEFT JOIN environment_credential c ON c.access_id = a.id AND a.target_type = 'ssh'
WHERE a.environment_id = sqlc.arg(environment_id)
ORDER BY CASE WHEN a.target_type = 'local' THEN 0 ELSE 1 END, a.created_at ASC, a.id ASC;

-- name: EnvironmentAccessByTarget :one
SELECT a.id, a.environment_id, a.name, a.target_type, a.local_slot, a.local_node_id,
       a.host, a.port, a.username,
       c.id AS ssh_credential_id, c.revision AS ssh_credential_revision,
       a.host_key_fingerprint, a.host_identity_policy, a.revision,
       a.last_probe_revision, a.last_probe_status, a.last_probe_at, a.last_probe_diagnostic,
       a.created_at, a.updated_at
FROM environment_access a
JOIN environment e ON e.id = a.environment_id
JOIN project p ON p.id = e.project_id
LEFT JOIN environment_credential c ON c.access_id = a.id AND a.target_type = 'ssh'
WHERE e.project_id <> sqlc.arg(project_id)
  AND p.is_active = TRUE
  AND a.target_type = sqlc.arg(target_type)
  AND (
    (a.target_type = 'local' AND a.local_node_id IS NOT NULL AND a.local_node_id = sqlc.arg(local_node_id))
    OR (a.target_type = 'ssh' AND a.host = sqlc.arg(host) AND a.port = sqlc.arg(port))
  )
LIMIT 1;

-- name: ListActiveSSHEnvironmentAccessesByNodeAndProjects :many
SELECT e.project_id, e.id AS environment_id, e.platform,
       a.id AS access_id, a.name AS access_name, a.target_type,
       a.host, a.port, a.username
FROM environment e
JOIN environment_node_access ena
  ON ena.environment_id = e.id AND ena.node_id = sqlc.arg(node_id)
JOIN environment_access a
  ON a.id = ena.access_id
WHERE e.project_id IN (sqlc.slice('project_ids'))
  AND a.target_type = 'ssh';

-- name: SharedLocalEnvironmentAccessNodeIds :many
SELECT DISTINCT a.local_node_id
FROM environment_access a
JOIN environment e ON e.id = a.environment_id
JOIN project p ON p.id = e.project_id
WHERE e.project_id <> sqlc.arg(project_id)
  AND p.is_active = TRUE
  AND a.target_type = 'local'
  AND a.local_node_id IS NOT NULL
  AND a.local_node_id IN (sqlc.slice('local_node_ids'));

-- name: SharedSSHEnvironmentAccessTargets :many
SELECT DISTINCT a.host, a.port
FROM environment_access a
JOIN environment e ON e.id = a.environment_id
JOIN project p ON p.id = e.project_id
WHERE e.project_id <> sqlc.arg(project_id)
  AND p.is_active = TRUE
  AND a.target_type = 'ssh'
  AND a.host IN (sqlc.slice('hosts'))
  AND a.port IN (sqlc.slice('ports'));

-- name: CreateEnvironmentAccess :exec
INSERT INTO environment_access (
  id, environment_id, name, target_type, local_slot, local_node_id,
  host, port, username, host_key_fingerprint, host_identity_policy,
  revision, last_probe_revision, last_probe_status, last_probe_at, last_probe_diagnostic,
  created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(environment_id), sqlc.arg(name), sqlc.arg(target_type), sqlc.arg(local_slot), sqlc.arg(local_node_id),
  sqlc.arg(host), sqlc.arg(port), sqlc.arg(username), sqlc.arg(host_key_fingerprint), sqlc.arg(host_identity_policy),
  sqlc.arg(revision), sqlc.arg(last_probe_revision), sqlc.arg(last_probe_status), sqlc.arg(last_probe_at), sqlc.arg(last_probe_diagnostic),
  sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: UpdateEnvironmentAccess :exec
UPDATE environment_access
SET name = sqlc.arg(name),
    local_node_id = sqlc.arg(local_node_id),
    host = sqlc.arg(host),
    port = sqlc.arg(port),
    username = sqlc.arg(username),
    host_key_fingerprint = sqlc.arg(host_key_fingerprint),
    host_identity_policy = sqlc.arg(host_identity_policy),
    revision = sqlc.arg(revision),
    last_probe_revision = sqlc.arg(last_probe_revision),
    last_probe_status = sqlc.arg(last_probe_status),
    last_probe_at = sqlc.arg(last_probe_at),
    last_probe_diagnostic = sqlc.arg(last_probe_diagnostic),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND environment_id = sqlc.arg(environment_id);

-- name: DeleteEnvironmentAccess :exec
DELETE FROM environment_access
WHERE id = sqlc.arg(id)
  AND environment_id = sqlc.arg(environment_id);

-- name: RecordEnvironmentAccessProbe :execrows
UPDATE environment_access
SET last_probe_revision = sqlc.arg(last_probe_revision),
    last_probe_status = sqlc.arg(last_probe_status),
    last_probe_at = sqlc.arg(last_probe_at),
    last_probe_diagnostic = sqlc.arg(last_probe_diagnostic),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND revision = sqlc.arg(revision);

-- name: RecordEnvironmentAccessHostKey :execrows
UPDATE environment_access
SET host_key_fingerprint = sqlc.arg(fingerprint), updated_at = sqlc.arg(updated_at)
WHERE environment_access.id = sqlc.arg(id)
  AND environment_access.target_type = 'ssh'
  AND environment_access.revision = sqlc.arg(revision)
  AND EXISTS (
      SELECT 1 FROM environment_credential c
      WHERE c.access_id = environment_access.id
        AND c.id = sqlc.arg(ssh_credential_id)
        AND c.revision = sqlc.arg(ssh_credential_revision)
  )
  AND (environment_access.host_key_fingerprint IS NULL OR environment_access.host_key_fingerprint = '' OR environment_access.host_key_fingerprint = sqlc.arg(fingerprint));

-- name: EnvironmentNodeAccessByKey :one
SELECT environment_id, node_id, access_id, updated_at
FROM environment_node_access
WHERE environment_id = sqlc.arg(environment_id)
  AND node_id = sqlc.arg(node_id);

-- name: InsertEnvironmentNodeAccess :exec
INSERT INTO environment_node_access (environment_id, node_id, access_id, updated_at)
VALUES (sqlc.arg(environment_id), sqlc.arg(node_id), sqlc.arg(access_id), sqlc.arg(updated_at));

-- name: UpdateEnvironmentNodeAccess :execrows
UPDATE environment_node_access
SET access_id = sqlc.arg(access_id), updated_at = sqlc.arg(updated_at)
WHERE environment_id = sqlc.arg(environment_id)
  AND node_id = sqlc.arg(node_id);

-- name: DeleteEnvironmentNodeAccessByAccess :exec
DELETE FROM environment_node_access
WHERE access_id = sqlc.arg(access_id);

-- name: CountActiveDeploymentsByEnvironmentAccess :one
SELECT COUNT(*)
FROM deployment
WHERE environment_access_id = sqlc.arg(access_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: CountActivePipelineRunsByEnvironmentAccess :one
SELECT COUNT(*)
FROM pipeline_run
WHERE environment_access_id = sqlc.arg(access_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));
