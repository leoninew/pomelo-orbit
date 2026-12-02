-- name: InsertStageRegistry :exec
INSERT INTO pipeline_stage_registry (stage_id, registry_id) VALUES (?, ?);
