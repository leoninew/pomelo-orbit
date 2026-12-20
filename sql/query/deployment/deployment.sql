-- name: CreateDeployment :exec
INSERT INTO deployment (
  working_directory, id, project_id, application_id, application_name, version_id, service_id,
  environment_id, environment_target_type, environment_target_revision, environment_access_id, environment_access_revision,
  ssh_credential_id, ssh_credential_revision, gateway_application_id,
  options_json, effective_plan_hash, operation_type, trigger_type, command_text, status, started_at, is_rollback, rollback_from_deployment_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: DeploymentById :one
SELECT d.*
FROM deployment d
WHERE d.id = sqlc.arg(id)
  AND d.project_id = sqlc.arg(project_id);

-- name: DeleteDeployment :exec
DELETE FROM deployment
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: ClearProjectDeploymentRollbackReferences :exec
UPDATE deployment
SET rollback_from_deployment_id = NULL
WHERE project_id = sqlc.arg(project_id);

-- name: ClearProjectDeploymentHistory :exec
DELETE FROM deployment
WHERE project_id = sqlc.arg(project_id);

-- name: CountDeployments :one
SELECT COUNT(*)
FROM deployment
WHERE project_id = sqlc.arg(project_id)
  AND (
    CAST(sqlc.narg(application_id) AS CHAR) IS NULL
    OR application_id = sqlc.narg(application_id)
  )
  AND (
    CAST(sqlc.narg(status) AS CHAR) IS NULL
    OR status = sqlc.narg(status)
  )
  AND (
    CAST(sqlc.narg(application_name_pattern) AS CHAR) IS NULL
    OR application_name LIKE sqlc.narg(application_name_pattern)
  )
  AND (CAST(sqlc.narg(date_from) AS DATE) IS NULL OR started_at >= sqlc.narg(date_from))
  AND (CAST(sqlc.narg(date_to) AS DATE) IS NULL OR started_at < sqlc.narg(date_to));

-- name: ListDeployments :many
SELECT d.*
FROM deployment d
WHERE d.project_id = sqlc.arg(project_id)
  AND (
    CAST(sqlc.narg(application_id) AS CHAR) IS NULL
    OR d.application_id = sqlc.narg(application_id)
  )
  AND (
    CAST(sqlc.narg(status) AS CHAR) IS NULL
    OR d.status = sqlc.narg(status)
  )
  AND (
    CAST(sqlc.narg(application_name_pattern) AS CHAR) IS NULL
    OR d.application_name LIKE sqlc.narg(application_name_pattern)
  )
  AND (CAST(sqlc.narg(date_from) AS DATE) IS NULL OR d.started_at >= sqlc.narg(date_from))
  AND (CAST(sqlc.narg(date_to) AS DATE) IS NULL OR d.started_at < sqlc.narg(date_to))
ORDER BY d.id DESC
LIMIT ? OFFSET ?;

-- name: CancelDeployment :execrows
UPDATE deployment
SET status = sqlc.arg(new_status),
    finished_at = sqlc.arg(finished_at),
    duration_ms = sqlc.arg(duration_ms),
    error_message = sqlc.arg(error_message)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: LatestSuccessfulDeploymentPlanHash :one
SELECT effective_plan_hash
FROM deployment
WHERE service_id = sqlc.arg(service_id)
  AND project_id = sqlc.arg(project_id)
  AND status = 'ran_to_completion'
  AND effective_plan_hash IS NOT NULL
ORDER BY finished_at DESC, id DESC
LIMIT 1;

-- name: LatestSuccessfulDeploymentPlanHashesByServices :many
SELECT s.id AS service_id, d.effective_plan_hash
FROM service s
INNER JOIN deployment d ON d.id = (
  SELECT d2.id
  FROM deployment d2
  WHERE d2.service_id = s.id
    AND d2.project_id = s.project_id
    AND d2.status = 'ran_to_completion'
    AND d2.effective_plan_hash IS NOT NULL
  ORDER BY d2.finished_at DESC, d2.id DESC
  LIMIT 1
)
WHERE s.project_id = sqlc.arg(project_id)
  AND s.id IN (sqlc.slice('service_ids'));

-- name: BeginDeployment :execrows
UPDATE deployment
SET status = sqlc.arg(status),
    started_at = sqlc.arg(started_at),
    error_message = NULL
WHERE deployment.id = sqlc.arg(id)
  AND deployment.project_id = sqlc.arg(project_id)
  AND deployment.status = sqlc.arg(waiting_status)
  AND EXISTS (SELECT 1 FROM service s WHERE s.id = deployment.service_id AND s.project_id = deployment.project_id AND s.current_deployment_id = deployment.id);

-- name: CompleteDeployment :execrows
UPDATE deployment
SET status = sqlc.arg(status),
    finished_at = sqlc.arg(finished_at),
    duration_ms = sqlc.arg(duration_ms),
    error_message = NULLIF(sqlc.arg(error_message), '')
WHERE deployment.id = sqlc.arg(id)
  AND deployment.project_id = sqlc.arg(project_id)
  AND deployment.status IN (sqlc.arg(current_status), sqlc.arg(fallback_status))
  AND EXISTS (SELECT 1 FROM service s WHERE s.id = deployment.service_id AND s.project_id = deployment.project_id AND s.current_deployment_id = deployment.id);

-- name: CountActiveDeploymentsByService :one
SELECT COUNT(*)
FROM deployment
WHERE deployment.service_id = sqlc.arg(service_id)
  AND deployment.project_id = sqlc.arg(project_id)
  AND EXISTS (SELECT 1 FROM service s WHERE s.id = deployment.service_id AND s.project_id = deployment.project_id AND s.current_deployment_id = deployment.id)
  AND deployment.status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: ActiveDeploymentServiceIds :many
SELECT s.id
FROM service s
INNER JOIN deployment d ON d.id = s.current_deployment_id
WHERE s.project_id = sqlc.arg(project_id)
  AND s.id IN (sqlc.slice('service_ids'))
  AND d.project_id = s.project_id
  AND d.service_id = s.id
  AND d.status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: DeploymentStartedAt :one
SELECT started_at
FROM deployment
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: SupersededDeployments :many
SELECT d.id, d.started_at FROM deployment d
WHERE d.service_id = sqlc.arg(service_id) AND d.project_id = sqlc.arg(project_id)
  AND d.status IN ('waiting_to_run', 'running')
  AND d.id <> sqlc.narg(current_deployment_id)
  AND EXISTS (SELECT 1 FROM service s WHERE s.id = d.service_id AND s.project_id = d.project_id AND s.current_deployment_id = sqlc.narg(current_deployment_id));

-- name: CancelObsoleteDeployment :execrows
UPDATE deployment
SET status = 'canceled', finished_at = sqlc.arg(finished_at), duration_ms = sqlc.arg(duration_ms), error_message = sqlc.arg(error_message)
WHERE deployment.id = sqlc.arg(id) AND deployment.project_id = sqlc.arg(project_id)
  AND deployment.status IN ('waiting_to_run', 'running')
  AND EXISTS (SELECT 1 FROM service s WHERE s.id = deployment.service_id AND s.project_id = deployment.project_id AND (s.current_deployment_id IS NULL OR s.current_deployment_id <> deployment.id));
