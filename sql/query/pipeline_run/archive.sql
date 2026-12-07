-- name: InsertRunArchive :exec
INSERT INTO pipeline_run_archive (pipeline_run_id, targets) VALUES (?, ?);
