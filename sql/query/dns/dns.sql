-- name: ListProjectDNSZones :many
SELECT project_id, zone_id, zone_name, created_at
FROM project_dns_zone
WHERE project_id = ?
ORDER BY zone_name ASC, zone_id ASC;

-- name: GetProjectDNSZone :one
SELECT project_id, zone_id, zone_name, created_at
FROM project_dns_zone
WHERE project_id = ? AND zone_id = ?;

-- name: UpdateProjectDNSZoneName :execrows
UPDATE project_dns_zone
SET zone_name = ?
WHERE project_id = ? AND zone_id = ?;

-- name: InsertProjectDNSZone :exec
INSERT INTO project_dns_zone (project_id, zone_id, zone_name, created_at)
VALUES (?, ?, ?, ?);

-- name: DeleteProjectDNSZone :exec
DELETE FROM project_dns_zone
WHERE project_id = ? AND zone_id = ?;

-- name: GetProjectDNSConfig :one
SELECT project_id, provider, api_token, created_at, updated_at
FROM project_dns_config
WHERE project_id = ?;

-- name: InsertProjectDNSConfig :exec
INSERT INTO project_dns_config (project_id, provider, api_token, created_at, updated_at)
VALUES (?, ?, ?, ?, ?);

-- name: UpdateProjectDNSConfig :execrows
UPDATE project_dns_config
SET provider = ?, api_token = ?, updated_at = ?
WHERE project_id = ?;

-- name: DeleteProjectDNSConfig :exec
DELETE FROM project_dns_config
WHERE project_id = ?;
