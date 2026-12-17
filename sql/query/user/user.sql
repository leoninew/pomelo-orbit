-- name: UserByUsername :one
SELECT id, username, password_hash, status, oauth_provider, oauth_provider_id,
       email, auth_source, created_at, updated_at, last_login_at
FROM `user`
WHERE username = ?;

-- name: UserById :one
SELECT id, username, password_hash, status, oauth_provider, oauth_provider_id,
       email, auth_source, created_at, updated_at, last_login_at
FROM `user`
WHERE id = ?;

-- name: UserByEmail :one
SELECT id, username, password_hash, status, oauth_provider, oauth_provider_id,
       email, auth_source, created_at, updated_at, last_login_at
FROM `user`
WHERE email = ?;

-- name: UserByOAuthAccount :one
SELECT id, username, password_hash, status, oauth_provider, oauth_provider_id,
       email, auth_source, created_at, updated_at, last_login_at
FROM `user`
WHERE oauth_provider = sqlc.arg(oauth_provider) AND oauth_provider_id = sqlc.arg(oauth_provider_id);

-- name: CountUsers :one
SELECT COUNT(*)
FROM `user`
WHERE (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
  OR LOWER(username) LIKE sqlc.narg(search_pattern)
  OR LOWER(COALESCE(email, '')) LIKE sqlc.narg(search_pattern));

-- name: ListUsers :many
SELECT id, username, password_hash, status, oauth_provider, oauth_provider_id,
       email, auth_source, created_at, updated_at, last_login_at
FROM `user`
WHERE (CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL
  OR LOWER(username) LIKE sqlc.narg(search_pattern)
  OR LOWER(COALESCE(email, '')) LIKE sqlc.narg(search_pattern))
ORDER BY id DESC
LIMIT ? OFFSET ?;

-- name: UserRoles :many
SELECT role.code
FROM role
JOIN user_role ON user_role.role_id = role.id
WHERE user_role.user_id = ?
ORDER BY role.code;

-- name: HasUsersWithRole :one
SELECT COUNT(*)
FROM user_role
WHERE role_id = ?;

-- name: HasEnabledUsersWithRole :one
SELECT COUNT(*)
FROM user_role AS ur
JOIN `user` AS u ON u.id = ur.user_id
WHERE ur.role_id = sqlc.arg(role_id)
  AND u.status = 'enabled';

-- name: CountEnabledUsersWithPermissionExcludingRole :one
SELECT COUNT(DISTINCT u.id)
FROM `user` AS u
JOIN user_role AS ur ON ur.user_id = u.id
JOIN role_permission AS rp ON rp.role_id = ur.role_id
JOIN permission AS p ON p.id = rp.permission_id
WHERE u.status = 'enabled'
  AND p.code = sqlc.arg(permission_code)
  AND ur.role_id <> sqlc.arg(exclude_role_id);

-- name: UserHasRole :one
SELECT COUNT(*)
FROM user_role
WHERE user_id = sqlc.arg(user_id)
  AND role_id = sqlc.arg(role_id);

-- name: UserHasPermissionExcludingRole :one
SELECT COUNT(*)
FROM user_role AS ur
JOIN role_permission AS rp ON rp.role_id = ur.role_id
JOIN permission AS p ON p.id = rp.permission_id
WHERE ur.user_id = sqlc.arg(user_id)
  AND p.code = sqlc.arg(permission_code)
  AND ur.role_id <> sqlc.arg(exclude_role_id);

-- name: UserPermissions :many
SELECT DISTINCT permission.code
FROM permission
JOIN role_permission ON role_permission.permission_id = permission.id
JOIN user_role ON user_role.role_id = role_permission.role_id
WHERE user_role.user_id = ?
ORDER BY permission.code;

-- name: CountEnabledUsersWithPermission :one
SELECT COUNT(DISTINCT u.id)
FROM `user` AS u
JOIN user_role AS ur ON ur.user_id = u.id
JOIN role_permission AS rp ON rp.role_id = ur.role_id
JOIN permission AS p ON p.id = rp.permission_id
WHERE u.status = 'enabled'
  AND p.code = sqlc.arg(permission_code);

-- name: UserRoleDetails :many
SELECT role.id, role.code, role.name, role.description, role.created_at, role.updated_at
FROM role
JOIN user_role ON user_role.role_id = role.id
WHERE user_role.user_id = ?
ORDER BY role.code;

-- name: UserRolesByUserIds :many
SELECT user_role.user_id, role.id, role.code, role.name, role.description, role.created_at, role.updated_at
FROM user_role
JOIN role ON role.id = user_role.role_id
WHERE user_role.user_id IN (sqlc.slice('user_ids'))
ORDER BY user_role.user_id, role.code;

-- name: CreateUser :exec
INSERT INTO `user` (id, username, password_hash, status, oauth_provider, oauth_provider_id, email, auth_source, created_at, updated_at, last_login_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateUser :execrows
UPDATE `user`
SET username = ?, password_hash = ?, status = ?, email = ?, auth_source = ?,
    oauth_provider = ?, oauth_provider_id = ?, updated_at = ?
WHERE id = ?;

-- name: SetUserStatus :execrows
UPDATE `user`
SET status = ?, updated_at = ?
WHERE id = ?;

-- name: MarkUserLoggedIn :execrows
UPDATE `user`
SET last_login_at = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteUser :execrows
DELETE FROM `user`
WHERE id = ?;

-- name: DeleteUserRoles :exec
DELETE FROM user_role
WHERE user_id = ?;

-- name: InsertUserRole :exec
INSERT INTO user_role (user_id, role_id, created_at)
VALUES (?, ?, ?);

-- name: TouchUserUpdatedAt :execrows
UPDATE `user`
SET updated_at = ?
WHERE id = ?;
