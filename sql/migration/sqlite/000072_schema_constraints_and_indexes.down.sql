PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

-- 6. Restore dead columns version_component_mount.content_masked and deployment.env_file.
CREATE TABLE version_component_mount_new (
    component_id TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('directory', 'file', 'named_volume', 'controlled_file')),
    source TEXT NOT NULL,
    target TEXT NOT NULL,
    read_only INTEGER NOT NULL DEFAULT 0 CHECK (read_only IN (0, 1)),
    source_is_host_path INTEGER NOT NULL DEFAULT 0 CHECK (source_is_host_path IN (0, 1)),
    content TEXT,
    content_masked INTEGER NOT NULL DEFAULT 0 CHECK (content_masked IN (0, 1)),
    mode TEXT NOT NULL DEFAULT '',
    ignore_if_exists INTEGER NOT NULL DEFAULT 0 CHECK (ignore_if_exists IN (0, 1)),
    position INTEGER NOT NULL CHECK (position >= 0),
    shared INTEGER NOT NULL DEFAULT 0 CHECK (shared IN (0, 1)),
    PRIMARY KEY (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

INSERT INTO version_component_mount_new (
    component_id, source_type, source, target, read_only, source_is_host_path,
    content, content_masked, mode, ignore_if_exists, position, shared
)
SELECT
    component_id, source_type, source, target, read_only, source_is_host_path,
    content, 0, mode, ignore_if_exists, position, shared
FROM version_component_mount;

DROP TABLE version_component_mount;
ALTER TABLE version_component_mount_new RENAME TO version_component_mount;

ALTER TABLE deployment ADD COLUMN env_file TEXT;

-- 5. Restore 13 dropped redundant indexes (idx_service_component_service restored on rebuild below).
CREATE INDEX idx_role_code ON role(code);
CREATE INDEX idx_role_name ON role(name);
CREATE INDEX idx_permission_code ON permission(code);
CREATE INDEX idx_project_code ON project(code);
CREATE INDEX idx_user_email ON user(email);
CREATE INDEX idx_role_permission_role_id ON role_permission(role_id);
CREATE INDEX idx_user_role_user_id ON user_role(user_id);
CREATE INDEX idx_pipeline_snapshot_pipeline ON pipeline_snapshot(pipeline_id);
CREATE INDEX idx_pipeline_stage_run_run ON pipeline_stage_run(pipeline_run_id);
CREATE INDEX idx_service_component_mount_component ON service_component_mount(service_component_id);
CREATE INDEX idx_deployment_project ON deployment(project_id);
CREATE INDEX idx_pipeline_run_project ON pipeline_run(project_id);
CREATE INDEX idx_route_project ON route(project_id);

-- 4. Drop 8 added hot-path composite indexes.
DROP INDEX IF EXISTS idx_deployment_project_id;
DROP INDEX IF EXISTS idx_deployment_project_status_id;
DROP INDEX IF EXISTS idx_deployment_env_access_status;
DROP INDEX IF EXISTS idx_pipeline_run_project_id;
DROP INDEX IF EXISTS idx_pipeline_run_env_access_status;
DROP INDEX IF EXISTS idx_route_project_id;
DROP INDEX IF EXISTS idx_route_project_enabled_name_id;
DROP INDEX IF EXISTS idx_environment_access_ssh_target;

-- 3. Drop route.revision.
ALTER TABLE route DROP COLUMN revision;

-- 2. Drop uq_service_component_mount_target.
DROP INDEX IF EXISTS uq_service_component_mount_target;

-- 1. Restore previous service_component.restart_policy CHECK and idx_service_component_service.
CREATE TABLE service_component_new (
    id TEXT PRIMARY KEY,
    service_id TEXT NOT NULL,
    source_version_component_id TEXT NOT NULL,
    component_name TEXT NOT NULL,
    entrypoint_json TEXT,
    command_json TEXT,
    pull_policy TEXT CHECK (pull_policy IS NULL OR pull_policy IN ('always', 'missing', 'never')),
    restart_policy TEXT CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'unless-stopped')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active')),
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    container_user TEXT,
    group_add_json TEXT,
    UNIQUE (service_id, source_version_component_id),
    UNIQUE (service_id, component_name),
    FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE,
    FOREIGN KEY (source_version_component_id) REFERENCES version_component(id)
);

INSERT INTO service_component_new (
    id, service_id, source_version_component_id, component_name, entrypoint_json,
    command_json, pull_policy, restart_policy, status, created_at, updated_at,
    container_user, group_add_json
)
SELECT
    id, service_id, source_version_component_id, component_name, entrypoint_json,
    command_json, pull_policy, restart_policy, status, created_at, updated_at,
    container_user, group_add_json
FROM service_component;

DROP TABLE service_component;
ALTER TABLE service_component_new RENAME TO service_component;
CREATE INDEX idx_service_component_service ON service_component(service_id);

COMMIT;
PRAGMA foreign_keys = ON;
