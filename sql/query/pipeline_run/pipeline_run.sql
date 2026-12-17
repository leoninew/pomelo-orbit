-- name: ListPipelineRuns :many
SELECT sqlc.embed(pipeline_run), archive.targets
FROM pipeline_run
LEFT JOIN pipeline_run_archive AS archive ON archive.pipeline_run_id = pipeline_run.id
WHERE pipeline_run.project_id = sqlc.arg(project_id)
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR pipeline_run.repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR pipeline_run.pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(from_at) AS DATE) IS NULL OR pipeline_run.created_at >= sqlc.narg(from_at))
  AND (CAST(sqlc.narg(to_at) AS DATE) IS NULL OR pipeline_run.created_at <= sqlc.narg(to_at))
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(pipeline_run.pipeline_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(pipeline_run.repository_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(pipeline_run.repository_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(pipeline_run.id) LIKE sqlc.narg(search_pattern)
  )
ORDER BY pipeline_run.id DESC LIMIT ? OFFSET ?;

-- name: CountPipelineRuns :one
SELECT COUNT(*) FROM pipeline_run
WHERE project_id = sqlc.arg(project_id)
  AND (CAST(sqlc.narg(repository_id) AS CHAR) IS NULL OR repository_id = sqlc.narg(repository_id))
  AND (CAST(sqlc.narg(pipeline_id) AS CHAR) IS NULL OR pipeline_id = sqlc.narg(pipeline_id))
  AND (CAST(sqlc.narg(from_at) AS DATE) IS NULL OR created_at >= sqlc.narg(from_at))
  AND (CAST(sqlc.narg(to_at) AS DATE) IS NULL OR created_at <= sqlc.narg(to_at))
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(pipeline_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(repository_name) LIKE sqlc.narg(search_pattern)
    OR LOWER(repository_ref) LIKE sqlc.narg(search_pattern)
    OR LOWER(id) LIKE sqlc.narg(search_pattern)
  );

-- name: PipelineRunById :one
SELECT sqlc.embed(pipeline_run), archive.targets
FROM pipeline_run
LEFT JOIN pipeline_run_archive AS archive ON archive.pipeline_run_id = pipeline_run.id
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: DeletePipelineRunOutputs :exec
DELETE FROM pipeline_run_output
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_run_output.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: DeletePipelineStageRuns :exec
DELETE FROM pipeline_stage_run
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: DeletePipelineRunVersionBinding :exec
DELETE FROM pipeline_run_version_binding
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_run_version_binding.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: DeletePipelineRun :exec
DELETE FROM pipeline_run
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id);

-- name: ListPipelineStageRuns :many
SELECT id, pipeline_run_id, stage_id, stage_name, status, started_at, finished_at, exit_code, error_message
FROM pipeline_stage_run
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  )
ORDER BY started_at, id;

-- name: PipelineStageRunById :one
SELECT id, pipeline_run_id, stage_id, stage_name, status, started_at, finished_at, exit_code, error_message
FROM pipeline_stage_run
WHERE pipeline_stage_run.id = sqlc.arg(id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: InsertPipelineRun :exec
INSERT INTO pipeline_run (id, project_id, repository_id, repository_name, snapshot_id, pipeline_id, pipeline_name, pipeline_version, `trigger`, repository_ref, variables_snapshot, status, retry_of, environment_id, environment_target_type, environment_target_revision, environment_access_id, environment_access_revision, ssh_credential_id, ssh_credential_revision, started_at, finished_at, error_message, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertPipelineRunVersionBinding :exec
INSERT INTO pipeline_run_version_binding (pipeline_run_id, application_id, application_name, source_version_id, source_version_label, generated_version_id, generated_version_label)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: PipelineRunVersionBindingByRunId :one
SELECT pipeline_run_id, application_id, application_name, source_version_id, source_version_label, generated_version_id, generated_version_label
FROM pipeline_run_version_binding
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_run_version_binding.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: CountActivePipelineRunsByRepository :one
SELECT COUNT(*) FROM pipeline_run
WHERE project_id = sqlc.arg(project_id)
  AND repository_id = sqlc.arg(repository_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: CountActivePipelineRunsByPipeline :one
SELECT COUNT(*) FROM pipeline_run
WHERE project_id = sqlc.arg(project_id)
  AND pipeline_id = sqlc.arg(pipeline_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: CountCDConfigurationReferences :one
SELECT COUNT(*)
FROM pipeline_run_version_binding
WHERE EXISTS (
  SELECT 1
  FROM pipeline_run
  WHERE pipeline_run.id = pipeline_run_version_binding.pipeline_run_id
    AND pipeline_run.project_id = sqlc.arg(project_id)
);

-- name: CancelPipelineRun :execrows
UPDATE pipeline_run
SET status = sqlc.arg(status), finished_at = sqlc.arg(finished_at), error_message = sqlc.arg(error_message)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND status IN (sqlc.arg(waiting_status), sqlc.arg(running_status));

-- name: BeginPipelineRun :execrows
UPDATE pipeline_run SET status = sqlc.arg(status), started_at = sqlc.arg(started_at)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND status = sqlc.arg(expected_status);

-- name: CompletePipelineRun :execrows
UPDATE pipeline_run SET status = sqlc.arg(status), error_message = sqlc.arg(error_message), finished_at = sqlc.arg(finished_at)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND status = sqlc.arg(expected_status);

-- name: InsertPipelineStageRun :exec
INSERT INTO pipeline_stage_run (id, pipeline_run_id, stage_id, stage_name, status, started_at, finished_at, exit_code, error_message)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: BeginPipelineStageRun :execrows
UPDATE pipeline_stage_run
SET status = sqlc.arg(status), started_at = sqlc.arg(started_at), error_message = NULL
WHERE pipeline_stage_run.id = sqlc.arg(id)
  AND pipeline_stage_run.status = sqlc.arg(expected_status)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
      AND pipeline_run.status = sqlc.arg(parent_status)
  );

-- name: CompletePipelineStageRun :execrows
UPDATE pipeline_stage_run
SET status = sqlc.arg(status), finished_at = sqlc.arg(finished_at), exit_code = sqlc.arg(exit_code), error_message = sqlc.arg(error_message)
WHERE pipeline_stage_run.id = sqlc.arg(id)
  AND pipeline_stage_run.status = sqlc.arg(expected_status)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: CancelRunningPipelineStageRuns :execrows
UPDATE pipeline_stage_run
SET status = sqlc.arg(status), finished_at = sqlc.arg(finished_at), error_message = sqlc.arg(error_message)
WHERE pipeline_stage_run.pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND pipeline_stage_run.status = sqlc.arg(expected_status)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: InsertPipelineRunOutput :exec
INSERT INTO pipeline_run_output (
  id, project_id, pipeline_run_id, repository_id, repository_name,
  pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
  name, location, value, value_format, created_at
) VALUES (
  sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(pipeline_run_id), sqlc.arg(repository_id), sqlc.arg(repository_name),
  sqlc.arg(pipeline_id), sqlc.arg(pipeline_name), sqlc.arg(pipeline_stage_id), sqlc.arg(stage_name), sqlc.arg(collector),
  sqlc.arg(name), sqlc.arg(location), sqlc.arg(value), sqlc.arg(value_format), sqlc.arg(created_at)
);

-- name: CommandOutputByRunStageAndName :one
SELECT id, value, value_format FROM pipeline_run_output
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND pipeline_stage_id = sqlc.arg(pipeline_stage_id)
  AND name = sqlc.arg(name)
  AND collector = 'command'
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_run_output.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: CompletePipelineRunVersionBinding :exec
UPDATE pipeline_run_version_binding
SET generated_version_id = sqlc.arg(generated_version_id), generated_version_label = sqlc.arg(generated_version_label)
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND EXISTS (
    SELECT 1
    FROM pipeline_run
    WHERE pipeline_run.id = pipeline_run_version_binding.pipeline_run_id
      AND pipeline_run.project_id = sqlc.arg(project_id)
  );

-- name: ListPipelineRunOutputsByRun :many
SELECT
  id,
  project_id,
  pipeline_run_id,
  repository_id,
  repository_name,
  pipeline_id,
  pipeline_name,
  pipeline_stage_id,
  stage_name,
  collector,
  name,
  location,
  value,
  value_format,
  created_at
FROM pipeline_run_output
WHERE pipeline_run_id = sqlc.arg(pipeline_run_id)
  AND project_id = sqlc.arg(project_id)
ORDER BY created_at, id;
