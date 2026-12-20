-- name: EnqueueTask :exec
INSERT INTO background_task (
    id, task_type, payload_json, status, attempts, max_attempts, target_node_id,
    available_at, entity_type, entity_id, created_at, updated_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(task_type), sqlc.arg(payload_json), sqlc.arg(status), 0,
    sqlc.arg(max_attempts), sqlc.arg(target_node_id), sqlc.arg(available_at),
    sqlc.arg(entity_type), sqlc.arg(entity_id), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: TaskToClaim :one
SELECT id, task_type, payload_json, status, attempts, max_attempts, target_node_id, locked_by, locked_at,
       heartbeat_at, lease_expires_at, available_at, entity_type, entity_id,
       started_at, finished_at, error_message, created_at, updated_at
FROM background_task
WHERE (target_node_id = '' OR target_node_id = sqlc.arg(node_id))
  AND (
    (status = sqlc.arg(pending_status) AND attempts < max_attempts AND (available_at IS NULL OR available_at <= sqlc.arg(now)))
    OR (status = sqlc.arg(running_status) AND lease_expires_at IS NOT NULL AND lease_expires_at <= sqlc.arg(now) AND attempts <= max_attempts)
  )
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: ClaimTask :execrows
UPDATE background_task
SET status = sqlc.arg(running_status),
    attempts = attempts + 1,
    locked_by = sqlc.arg(locked_by),
    locked_at = sqlc.arg(locked_at),
    heartbeat_at = sqlc.arg(heartbeat_at),
    lease_expires_at = sqlc.arg(lease_expires_at),
    available_at = NULL,
    started_at = COALESCE(started_at, sqlc.arg(started_at)),
    updated_at = sqlc.arg(updated_at),
    error_message = NULL
WHERE id = sqlc.arg(id)
  AND (target_node_id = '' OR target_node_id = sqlc.arg(node_id))
  AND (
    (status = sqlc.arg(pending_status) AND attempts < max_attempts AND (available_at IS NULL OR available_at <= sqlc.arg(now)))
    OR (status = sqlc.arg(running_status) AND lease_expires_at IS NOT NULL AND lease_expires_at <= sqlc.arg(now) AND attempts <= max_attempts)
  );

-- name: RenewTaskLease :execrows
UPDATE background_task
SET heartbeat_at = sqlc.arg(heartbeat_at),
    lease_expires_at = sqlc.arg(lease_expires_at),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND status = sqlc.arg(running_status)
  AND locked_by = sqlc.arg(locked_by)
  AND attempts = sqlc.arg(attempts);

-- name: FailExpiredTasks :execrows
UPDATE background_task
SET status = sqlc.arg(failed_status),
    locked_by = NULL,
    locked_at = NULL,
    heartbeat_at = NULL,
    lease_expires_at = NULL,
    finished_at = sqlc.arg(finished_at),
    updated_at = sqlc.arg(updated_at),
    error_message = sqlc.arg(error_message)
WHERE (target_node_id = '' OR target_node_id = sqlc.arg(node_id))
  AND status = sqlc.arg(running_status)
  AND lease_expires_at IS NOT NULL
  AND lease_expires_at <= sqlc.arg(now)
  AND attempts > max_attempts;

-- name: CompleteTask :execrows
UPDATE background_task
SET status = sqlc.arg(succeeded_status),
    locked_by = NULL,
    locked_at = NULL,
    heartbeat_at = NULL,
    lease_expires_at = NULL,
    finished_at = sqlc.arg(finished_at),
    updated_at = sqlc.arg(updated_at),
    error_message = NULL
WHERE id = sqlc.arg(id)
  AND status = sqlc.arg(running_status)
  AND locked_by = sqlc.arg(locked_by)
  AND attempts = sqlc.arg(attempts);

-- name: FailTask :execrows
UPDATE background_task
SET status = CASE WHEN attempts >= max_attempts THEN sqlc.arg(failed_status) ELSE sqlc.arg(pending_status) END,
    locked_by = NULL,
    locked_at = NULL,
    heartbeat_at = NULL,
    lease_expires_at = NULL,
    available_at = CASE WHEN attempts >= max_attempts THEN NULL ELSE sqlc.arg(retry_available_at) END,
    finished_at = CASE WHEN attempts >= max_attempts THEN sqlc.arg(finished_at) ELSE finished_at END,
    updated_at = sqlc.arg(updated_at),
    error_message = sqlc.arg(error_message)
WHERE id = sqlc.arg(id)
  AND status = sqlc.arg(running_status)
  AND locked_by = sqlc.arg(locked_by)
  AND attempts = sqlc.arg(attempts);

-- name: PruneCompletedTasks :execrows
DELETE FROM background_task
WHERE status IN (sqlc.arg(succeeded_status), sqlc.arg(failed_status))
  AND finished_at IS NOT NULL
  AND finished_at < sqlc.arg(cutoff);

-- name: FindTaskById :one
SELECT id, task_type, payload_json, status, attempts, max_attempts, target_node_id, locked_by, locked_at,
       heartbeat_at, lease_expires_at, available_at, entity_type, entity_id,
       started_at, finished_at, error_message, created_at, updated_at
FROM background_task
WHERE id = sqlc.arg(id);
