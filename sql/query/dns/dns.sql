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
