-- name: InsertRunArchive :exec
INSERT INTO pipeline_run_archive (pipeline_run_id, targets) VALUES (?, ?);

-- name: RunArchive :one
SELECT targets FROM pipeline_run_archive WHERE pipeline_run_id = sqlc.arg(pipeline_run_id);
