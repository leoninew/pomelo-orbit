-- 1. Relax service_component.restart_policy CHECK constraint.
ALTER TABLE service_component
    DROP CONSTRAINT IF EXISTS service_component_restart_policy_check,
    ADD CONSTRAINT service_component_restart_policy_check CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped'));

-- 2. Enforce unique target per service_component_mount.
CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);

-- 3. Add route.revision for optimistic locking.
ALTER TABLE route ADD COLUMN revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1);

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
DROP INDEX IF EXISTS idx_role_code;
DROP INDEX IF EXISTS idx_role_name;
DROP INDEX IF EXISTS idx_permission_code;
DROP INDEX IF EXISTS idx_project_code;
DROP INDEX IF EXISTS idx_user_email;
DROP INDEX IF EXISTS idx_role_permission_role_id;
DROP INDEX IF EXISTS idx_user_role_user_id;
DROP INDEX IF EXISTS idx_pipeline_snapshot_pipeline;
DROP INDEX IF EXISTS idx_pipeline_stage_run_run;
DROP INDEX IF EXISTS idx_service_component_service;
DROP INDEX IF EXISTS idx_service_component_mount_component;
DROP INDEX IF EXISTS idx_deployment_project;
DROP INDEX IF EXISTS idx_pipeline_run_project;
DROP INDEX IF EXISTS idx_route_project;

-- 6. Drop dead columns deployment.env_file and version_component_mount.content_masked.
ALTER TABLE deployment DROP COLUMN env_file;
ALTER TABLE version_component_mount DROP COLUMN content_masked;
