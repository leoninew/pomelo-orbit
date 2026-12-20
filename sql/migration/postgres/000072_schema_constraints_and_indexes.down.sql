-- 6. Restore dead columns version_component_mount.content_masked and deployment.env_file.
ALTER TABLE version_component_mount ADD COLUMN content_masked INTEGER NOT NULL DEFAULT 0 CHECK (content_masked IN (0, 1));
ALTER TABLE deployment ADD COLUMN env_file TEXT;

-- 5. Restore 14 dropped redundant indexes ("user" quoted for PostgreSQL).
CREATE INDEX idx_role_code ON role (code);
CREATE INDEX idx_role_name ON role (name);
CREATE INDEX idx_permission_code ON permission (code);
CREATE INDEX idx_project_code ON project (code);
CREATE INDEX idx_user_email ON "user" (email);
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

-- 1. Restore previous service_component.restart_policy CHECK constraint.
ALTER TABLE service_component
    DROP CONSTRAINT IF EXISTS service_component_restart_policy_check,
    ADD CONSTRAINT service_component_restart_policy_check CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'unless-stopped'));
