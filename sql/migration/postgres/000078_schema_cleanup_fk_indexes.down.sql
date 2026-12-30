-- 1. Drop 6 high-frequency indexes added in 000078.
DROP INDEX IF EXISTS idx_deployment_service_id_id;
DROP INDEX IF EXISTS idx_route_service_id;
DROP INDEX IF EXISTS idx_service_version_id;
DROP INDEX IF EXISTS idx_service_project_app;
DROP INDEX IF EXISTS idx_pipeline_stage_run_run_id;
DROP INDEX IF EXISTS idx_background_task_poll;

-- 2. Drop 8 strong-ownership physical foreign keys added in 000078.
ALTER TABLE pipeline DROP CONSTRAINT IF EXISTS fk_pipeline_project;
ALTER TABLE pipeline_run_version_binding DROP CONSTRAINT IF EXISTS fk_pipeline_run_version_binding_pipeline_run;
ALTER TABLE pipeline_stage_run DROP CONSTRAINT IF EXISTS fk_pipeline_stage_run_pipeline_run;
ALTER TABLE environment DROP CONSTRAINT IF EXISTS fk_environment_gateway_application;
ALTER TABLE environment DROP CONSTRAINT IF EXISTS fk_environment_project;
ALTER TABLE service DROP CONSTRAINT IF EXISTS fk_service_project;
ALTER TABLE project_member DROP CONSTRAINT IF EXISTS fk_project_member_user;
ALTER TABLE user_role DROP CONSTRAINT IF EXISTS fk_user_role_user;

-- 3. Restore 5 dropped columns and original index/constraints.
ALTER TABLE pipeline_run_output
    ADD COLUMN image_ref TEXT NULL,
    ADD COLUMN local_image_sha256 TEXT NULL,
    ADD COLUMN source_output_id TEXT NULL REFERENCES pipeline_run_output(id) ON DELETE SET NULL;

DROP INDEX IF EXISTS idx_repository_credential_type;
ALTER TABLE repository_credential ADD COLUMN project_id TEXT NULL REFERENCES project(id);
CREATE INDEX idx_repository_credential_type ON repository_credential(project_id, type, id);

ALTER TABLE repository ADD COLUMN project_id TEXT NULL REFERENCES project(id);
