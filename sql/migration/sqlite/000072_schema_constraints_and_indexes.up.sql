PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

-- 1. Relax service_component.restart_policy CHECK while preserving all 13 columns
--    and the non-cascading source_version_component_id FK from migration 000045.
CREATE TABLE service_component_new (
    id TEXT PRIMARY KEY,
    service_id TEXT NOT NULL,
    source_version_component_id TEXT NOT NULL,
    component_name TEXT NOT NULL,
    entrypoint_json TEXT,
    command_json TEXT,
    pull_policy TEXT CHECK (pull_policy IS NULL OR pull_policy IN ('always', 'missing', 'never')),
    restart_policy TEXT CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped')),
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

-- 2. Enforce unique target per service_component_mount.
CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount(service_component_id, target);

-- 3. Add route.revision for optimistic locking (without inline CHECK to keep DROP COLUMN clean).
ALTER TABLE route ADD COLUMN revision BIGINT NOT NULL DEFAULT 1;

-- 4. Add 8 hot-path composite indexes.
CREATE INDEX idx_deployment_project_id ON deployment(project_id, id);
CREATE INDEX idx_deployment_project_status_id ON deployment(project_id, status, id);
CREATE INDEX idx_deployment_env_access_status ON deployment(environment_access_id, status);
CREATE INDEX idx_pipeline_run_project_id ON pipeline_run(project_id, id);
CREATE INDEX idx_pipeline_run_env_access_status ON pipeline_run(environment_access_id, status);
CREATE INDEX idx_route_project_id ON route(project_id, id);
CREATE INDEX idx_route_project_enabled_name_id ON route(project_id, enabled, name, id);
CREATE INDEX idx_environment_access_ssh_target ON environment_access(target_type, host, port);

-- 5. Drop 13 remaining redundant indexes (idx_service_component_service omitted on rebuild above).
DROP INDEX IF EXISTS idx_role_code;
DROP INDEX IF EXISTS idx_role_name;
DROP INDEX IF EXISTS idx_permission_code;
DROP INDEX IF EXISTS idx_project_code;
DROP INDEX IF EXISTS idx_user_email;
DROP INDEX IF EXISTS idx_role_permission_role_id;
DROP INDEX IF EXISTS idx_user_role_user_id;
DROP INDEX IF EXISTS idx_pipeline_snapshot_pipeline;
DROP INDEX IF EXISTS idx_pipeline_stage_run_run;
DROP INDEX IF EXISTS idx_service_component_mount_component;
DROP INDEX IF EXISTS idx_deployment_project;
DROP INDEX IF EXISTS idx_pipeline_run_project;
DROP INDEX IF EXISTS idx_route_project;

-- 6. Drop dead columns deployment.env_file and version_component_mount.content_masked.
ALTER TABLE deployment DROP COLUMN env_file;

CREATE TABLE version_component_mount_new (
    component_id TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('directory', 'file', 'named_volume', 'controlled_file')),
    source TEXT NOT NULL,
    target TEXT NOT NULL,
    read_only INTEGER NOT NULL DEFAULT 0 CHECK (read_only IN (0, 1)),
    source_is_host_path INTEGER NOT NULL DEFAULT 0 CHECK (source_is_host_path IN (0, 1)),
    content TEXT,
    mode TEXT NOT NULL DEFAULT '',
    ignore_if_exists INTEGER NOT NULL DEFAULT 0 CHECK (ignore_if_exists IN (0, 1)),
    position INTEGER NOT NULL CHECK (position >= 0),
    shared INTEGER NOT NULL DEFAULT 0 CHECK (shared IN (0, 1)),
    PRIMARY KEY (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

INSERT INTO version_component_mount_new (
    component_id, source_type, source, target, read_only, source_is_host_path,
    content, mode, ignore_if_exists, position, shared
)
SELECT
    component_id, source_type, source, target, read_only, source_is_host_path,
    content, mode, ignore_if_exists, position, shared
FROM version_component_mount;

DROP TABLE version_component_mount;
ALTER TABLE version_component_mount_new RENAME TO version_component_mount;

COMMIT;
PRAGMA foreign_keys = ON;
