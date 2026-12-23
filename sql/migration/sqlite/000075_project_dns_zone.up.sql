CREATE TABLE project_dns_zone (
    project_id TEXT NOT NULL,
    zone_id TEXT NOT NULL,
    zone_name TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (project_id, zone_id),
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);
