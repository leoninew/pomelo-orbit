-- 6. Restore dead columns version_component_mount.content_masked and deployment.env_file.
ALTER TABLE version_component_mount
    ADD COLUMN content_masked TINYINT(1) NOT NULL DEFAULT 0,
    ADD CONSTRAINT chk_version_component_mount_content_masked CHECK (content_masked IN (0, 1));
ALTER TABLE deployment ADD COLUMN env_file LONGTEXT;

-- 5. Restore 14 dropped redundant indexes.
CREATE INDEX idx_role_code ON role (code);
CREATE INDEX idx_role_name ON role (name);
CREATE INDEX idx_permission_code ON permission (code);
CREATE INDEX idx_project_code ON project (code);
CREATE INDEX idx_user_email ON user (email);
CREATE INDEX idx_role_permission_role_id ON role_permission (role_id);
CREATE INDEX idx_user_role_user_id ON user_role (user_id);
CREATE INDEX idx_pipeline_snapshot_pipeline ON pipeline_snapshot (pipeline_id);
CREATE INDEX idx_pipeline_stage_run_run ON pipeline_stage_run (pipeline_run_id);
CREATE INDEX idx_service_component_service ON service_component (service_id);
CREATE INDEX idx_service_component_mount_component ON service_component_mount (service_component_id);
CREATE INDEX idx_deployment_project ON deployment (project_id);
CREATE INDEX idx_pipeline_run_project ON pipeline_run (project_id);
CREATE INDEX idx_route_project ON route (project_id);

-- 4. Drop 8 added hot-path composite indexes.
DROP INDEX idx_deployment_project_id ON deployment;
DROP INDEX idx_deployment_project_status_id ON deployment;
DROP INDEX idx_deployment_env_access_status ON deployment;
DROP INDEX idx_pipeline_run_project_id ON pipeline_run;
DROP INDEX idx_pipeline_run_env_access_status ON pipeline_run;
DROP INDEX idx_route_project_id ON route;
DROP INDEX idx_route_project_enabled_name_id ON route;
DROP INDEX idx_environment_access_ssh_target ON environment_access;

-- 3. Drop named CHECK constraint before dropping route.revision (avoid Error 3959).
ALTER TABLE route
    DROP CHECK chk_route_revision,
    DROP COLUMN revision;

-- 2. Drop unique index before restoring service_component_mount.target width.
DROP INDEX uq_service_component_mount_target ON service_component_mount;
ALTER TABLE service_component_mount MODIFY COLUMN target VARCHAR(1024) NOT NULL;

-- 1. Restore previous service_component.restart_policy CHECK constraint.
ALTER TABLE service_component
    DROP CHECK chk_service_component_restart_policy,
    ADD CONSTRAINT chk_service_component_restart_policy CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'unless-stopped'));
