-- name: RepositoryById :one
SELECT r.id, r.name, r.code, r.repository_type, r.repository_url, r.git_credential_id,
       c.name AS git_credential_name, r.variable_overrides, r.default_branch, r.created_at, r.updated_at
FROM repository AS r
LEFT JOIN repository_credential AS c
  ON c.id = r.git_credential_id
 AND c.project_id IS NULL
 AND c.type = 'git'
WHERE r.id = sqlc.arg(id)
  AND r.project_id IS NULL;

-- name: RepositoryByCode :one
SELECT r.id, r.name, r.code, r.repository_type, r.repository_url, r.git_credential_id,
       c.name AS git_credential_name, r.variable_overrides, r.default_branch, r.created_at, r.updated_at
FROM repository AS r
LEFT JOIN repository_credential AS c
  ON c.id = r.git_credential_id
 AND c.project_id IS NULL
 AND c.type = 'git'
WHERE r.code = sqlc.arg(code)
  AND r.project_id IS NULL;

-- name: CountRepositories :one
SELECT COUNT(*)
FROM repository
WHERE project_id IS NULL
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(name) LIKE sqlc.narg(search_pattern)
    OR LOWER(code) LIKE sqlc.narg(search_pattern)
    OR LOWER(repository_url) LIKE sqlc.narg(search_pattern)
  );

-- name: ListRepositories :many
SELECT r.id, r.name, r.code, r.repository_type, r.repository_url, r.git_credential_id,
       c.name AS git_credential_name, r.variable_overrides, r.default_branch, r.created_at, r.updated_at
FROM repository AS r
LEFT JOIN repository_credential AS c
  ON c.id = r.git_credential_id
 AND c.project_id IS NULL
 AND c.type = 'git'
WHERE r.project_id IS NULL
  AND (
    CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(r.name) LIKE sqlc.narg(search_pattern)
    OR LOWER(r.code) LIKE sqlc.narg(search_pattern)
    OR LOWER(r.repository_url) LIKE sqlc.narg(search_pattern)
  )
ORDER BY r.id DESC
LIMIT ? OFFSET ?;

-- name: CreateRepository :exec
INSERT INTO repository (id, name, code, repository_type, repository_url, git_credential_id, variable_overrides, default_branch, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateRepository :execrows
UPDATE repository
SET name = sqlc.arg(name),
    repository_type = sqlc.arg(repository_type),
    repository_url = sqlc.arg(repository_url),
    git_credential_id = sqlc.arg(git_credential_id),
    variable_overrides = sqlc.arg(variable_overrides),
    default_branch = sqlc.arg(default_branch),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND project_id IS NULL;

-- name: CountPipelinesByRepository :one
SELECT COUNT(*)
FROM pipeline
WHERE kind = 'application'
  AND repository_id = sqlc.arg(repository_id);

-- name: DeleteRepository :execrows
DELETE FROM repository
WHERE id = sqlc.arg(id)
  AND project_id IS NULL;
