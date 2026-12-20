-- 1. Relax service_component.restart_policy CHECK constraint.
ALTER TABLE service_component
    DROP CHECK chk_service_component_restart_policy,
    ADD CONSTRAINT chk_service_component_restart_policy CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped'));

-- 2. Shrink target to fit MySQL 8 InnoDB 3072-byte index key limit before creating unique index.
ALTER TABLE service_component_mount MODIFY COLUMN target VARCHAR(512) NOT NULL;
CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);

-- 3. Add route.revision with named CHECK constraint.
ALTER TABLE route
    ADD COLUMN revision BIGINT NOT NULL DEFAULT 1,
    ADD CONSTRAINT chk_route_revision CHECK (revision >= 1);

-- 4. Add 8 hot-path composite indexes.
CREATE INDEX idx_deployment_project_id ON deployment (project_id, id);
CREATE INDEX idx_deployment_project_status_id ON deployment (project_id, status, id);
CREATE INDEX idx_deployment_env_access_status ON deployment (environment_access_id, status);
CREATE INDEX idx_pipeline_run_project_id ON pipeline_run (project_id, id);
CREATE INDEX idx_pipeline_run_env_access_status ON pipeline_run (environment_access_id, status);
CREATE INDEX idx_route_project_id ON route (project_id, id);
CREATE INDEX idx_route_project_enabled_name_id ON route (project_id, enabled, name, id);
CREATE INDEX idx_environment_access_ssh_target ON environment_access (target_type, host, port);

-- 5. Drop 14 redundant indexes.
DROP INDEX idx_role_code ON role;
DROP INDEX idx_role_name ON role;
DROP INDEX idx_permission_code ON permission;
DROP INDEX idx_project_code ON project;
DROP INDEX idx_user_email ON user;
DROP INDEX idx_role_permission_role_id ON role_permission;
DROP INDEX idx_user_role_user_id ON user_role;
DROP INDEX idx_pipeline_snapshot_pipeline ON pipeline_snapshot;
DROP INDEX idx_pipeline_stage_run_run ON pipeline_stage_run;
DROP INDEX idx_service_component_service ON service_component;
DROP INDEX idx_service_component_mount_component ON service_component_mount;
DROP INDEX idx_deployment_project ON deployment;
DROP INDEX idx_pipeline_run_project ON pipeline_run;
DROP INDEX idx_route_project ON route;

-- 6. Drop dead columns deployment.env_file and version_component_mount.content_masked.
ALTER TABLE deployment DROP COLUMN env_file;
ALTER TABLE version_component_mount
    DROP CHECK chk_version_component_mount_content_masked,
    DROP COLUMN content_masked;
