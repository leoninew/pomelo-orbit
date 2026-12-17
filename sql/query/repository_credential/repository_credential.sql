-- name: RepositoryCredentialById :one
SELECT id, name, type, subtype, encrypted_data, revision, created_at, updated_at
FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type IN ('git', 'registry');

-- name: GitCredentialById :one
SELECT id, name, type, subtype, encrypted_data, revision, created_at, updated_at
FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type = 'git';

-- name: RegistryCredentialById :one
SELECT id, name, type, subtype, encrypted_data, revision, created_at, updated_at
FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type = 'registry';

-- name: RepositoryCredentialByName :one
SELECT id, name, type, subtype, encrypted_data, revision, created_at, updated_at
FROM repository_credential
WHERE project_id IS NULL
  AND type IN ('git', 'registry')
  AND name = sqlc.arg(name);

-- name: GitCredentialName :one
SELECT name
FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type = 'git';

-- name: CountRepositoryCredentials :one
SELECT COUNT(*)
FROM repository_credential
WHERE project_id IS NULL
  AND type IN ('git', 'registry')
  AND (CAST(sqlc.narg(credential_type) AS CHAR) IS NULL OR type = sqlc.narg(credential_type))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(name) LIKE sqlc.narg(search_pattern)
    OR LOWER(type) LIKE sqlc.narg(search_pattern)
    OR LOWER(subtype) LIKE sqlc.narg(search_pattern));

-- name: ListRepositoryCredentials :many
SELECT id, name, type, subtype, revision, created_at, updated_at
FROM repository_credential
WHERE project_id IS NULL
  AND type IN ('git', 'registry')
  AND (CAST(sqlc.narg(credential_type) AS CHAR) IS NULL OR type = sqlc.narg(credential_type))
  AND (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
    OR LOWER(name) LIKE sqlc.narg(search_pattern)
    OR LOWER(type) LIKE sqlc.narg(search_pattern)
    OR LOWER(subtype) LIKE sqlc.narg(search_pattern))
ORDER BY id DESC
LIMIT ? OFFSET ?;

-- name: CreateRepositoryCredential :exec
INSERT INTO repository_credential (id, name, type, subtype, encrypted_data, revision, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateRepositoryCredential :execrows
UPDATE repository_credential
SET name = sqlc.arg(name), encrypted_data = sqlc.arg(encrypted_data), revision = sqlc.arg(revision),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type IN ('git', 'registry');

-- name: DeleteRepositoryCredential :execrows
DELETE FROM repository_credential
WHERE id = sqlc.arg(id)
  AND project_id IS NULL
  AND type IN ('git', 'registry');
