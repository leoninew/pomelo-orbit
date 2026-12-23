CREATE TABLE project_dns_zone (
    project_id VARCHAR(26) NOT NULL,
    zone_id VARCHAR(64) NOT NULL,
    zone_name VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (project_id, zone_id),
    CONSTRAINT fk_project_dns_zone_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);
