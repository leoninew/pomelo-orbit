-- name: ArtifactRegistryById :one
SELECT registry.id, registry.name, registry.host, registry.namespace,
       registry.push_credential_id,
       COALESCE(push_credential.name, '') AS push_credential_name,
       registry.pull_credential_id,
       COALESCE(pull_credential.name, '') AS pull_credential_name,
       registry.created_at, registry.updated_at
FROM artifact_registry AS registry
LEFT JOIN repository_credential AS push_credential ON push_credential.id = registry.push_credential_id
LEFT JOIN repository_credential AS pull_credential ON pull_credential.id = registry.pull_credential_id
WHERE registry.id = sqlc.arg(id);

-- name: ArtifactRegistriesByIds :many
SELECT registry.id, registry.name, registry.host, registry.namespace,
       registry.push_credential_id,
       COALESCE(push_credential.name, '') AS push_credential_name,
       registry.pull_credential_id,
       COALESCE(pull_credential.name, '') AS pull_credential_name,
       registry.created_at, registry.updated_at
FROM artifact_registry AS registry
LEFT JOIN repository_credential AS push_credential ON push_credential.id = registry.push_credential_id
LEFT JOIN repository_credential AS pull_credential ON pull_credential.id = registry.pull_credential_id
WHERE registry.id IN (sqlc.slice('ids'));

-- name: ArtifactRegistriesByPipeline :many
SELECT id, name, host, namespace
FROM artifact_registry
WHERE id IN (
    SELECT binding.registry_id FROM pipeline_stage_registry AS binding
    JOIN pipeline_stage AS stage ON stage.id = binding.stage_id
    WHERE stage.pipeline_id = sqlc.arg(pipeline_id)
);

-- name: CountArtifactRegistries :one
SELECT COUNT(*)
FROM artifact_registry
WHERE (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(name) LIKE sqlc.narg(search_pattern)
    OR LOWER(host) LIKE sqlc.narg(search_pattern)
    OR LOWER(namespace) LIKE sqlc.narg(search_pattern));

-- name: ListArtifactRegistries :many
SELECT registry.id, registry.name, registry.host, registry.namespace,
       registry.push_credential_id,
       COALESCE(push_credential.name, '') AS push_credential_name,
       registry.pull_credential_id,
       COALESCE(pull_credential.name, '') AS pull_credential_name,
       registry.created_at, registry.updated_at
FROM artifact_registry AS registry
LEFT JOIN repository_credential AS push_credential ON push_credential.id = registry.push_credential_id
LEFT JOIN repository_credential AS pull_credential ON pull_credential.id = registry.pull_credential_id
WHERE (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(registry.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(registry.host) LIKE sqlc.narg(search_pattern)
    OR LOWER(registry.namespace) LIKE sqlc.narg(search_pattern))
ORDER BY registry.id DESC
LIMIT ? OFFSET ?;

-- name: ArtifactRegistryCredentialExists :one
SELECT COUNT(*)
FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type = 'registry';

-- name: CreateArtifactRegistry :exec
INSERT INTO artifact_registry (id, name, host, namespace, push_credential_id, pull_credential_id, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(host), sqlc.arg(namespace), sqlc.arg(push_credential_id), sqlc.arg(pull_credential_id), sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: UpdateArtifactRegistry :execrows
UPDATE artifact_registry
SET name = sqlc.arg(name),
    host = sqlc.arg(host),
    namespace = sqlc.arg(namespace),
    push_credential_id = sqlc.arg(push_credential_id),
    pull_credential_id = sqlc.arg(pull_credential_id),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: DeleteArtifactRegistry :execrows
DELETE FROM artifact_registry
WHERE id = sqlc.arg(id);
