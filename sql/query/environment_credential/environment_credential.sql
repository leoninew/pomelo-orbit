-- name: EnvironmentCredentialByAccess :one
SELECT id, access_id, public_key, encrypted_private_key, revision, created_at
FROM environment_credential
WHERE access_id = sqlc.arg(access_id);

-- name: CreateEnvironmentCredential :exec
INSERT INTO environment_credential (
  id, access_id, public_key, encrypted_private_key, revision, created_at
) VALUES (
  sqlc.arg(id), sqlc.arg(access_id), sqlc.arg(public_key), sqlc.arg(encrypted_private_key), sqlc.arg(revision), sqlc.arg(created_at)
);

-- name: DeleteEnvironmentCredential :exec
DELETE FROM environment_credential
WHERE access_id = sqlc.arg(access_id);
