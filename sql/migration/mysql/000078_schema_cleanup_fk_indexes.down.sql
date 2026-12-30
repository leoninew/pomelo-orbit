-- 1. Drop 8 physical foreign keys added in 000078 before dropping indexes.
ALTER TABLE pipeline DROP FOREIGN KEY fk_pipeline_project;
ALTER TABLE pipeline_run_version_binding DROP FOREIGN KEY fk_pipeline_run_version_binding_pipeline_run;
ALTER TABLE pipeline_stage_run DROP FOREIGN KEY fk_pipeline_stage_run_pipeline_run;
ALTER TABLE environment DROP FOREIGN KEY fk_environment_gateway_application;
ALTER TABLE environment DROP FOREIGN KEY fk_environment_project;
ALTER TABLE service DROP FOREIGN KEY fk_service_project;
ALTER TABLE project_member DROP FOREIGN KEY fk_project_member_user;
ALTER TABLE user_role DROP FOREIGN KEY fk_user_role_user;

-- 2. Drop 6 high-frequency indexes added in 000078.
DROP INDEX idx_deployment_service_id_id ON deployment;
DROP INDEX idx_route_service_id ON route;
DROP INDEX idx_service_version_id ON service;
DROP INDEX idx_service_project_app ON service;
DROP INDEX idx_pipeline_stage_run_run_id ON pipeline_stage_run;
DROP INDEX idx_background_task_poll ON background_task;

-- 3. Restore 5 dropped columns, old indexes, and 3 dropped foreign keys.
ALTER TABLE pipeline_run_output
    ADD COLUMN image_ref VARCHAR(512) NULL,
    ADD COLUMN local_image_sha256 VARCHAR(128) NULL,
    ADD COLUMN source_output_id VARCHAR(26) NULL,
    ADD CONSTRAINT fk_pipeline_run_output_source FOREIGN KEY (source_output_id) REFERENCES pipeline_run_output(id) ON DELETE SET NULL;

DROP INDEX idx_repository_credential_type ON repository_credential;
ALTER TABLE repository_credential ADD COLUMN project_id VARCHAR(26) NULL;
CREATE INDEX idx_repository_credential_type ON repository_credential(project_id, type, id);
ALTER TABLE repository_credential
    ADD CONSTRAINT fk_repository_credential_project
    FOREIGN KEY (project_id) REFERENCES project(id);

ALTER TABLE repository ADD COLUMN project_id VARCHAR(26) NULL;
CREATE INDEX idx_repository_project_id ON repository (project_id);
ALTER TABLE repository
    ADD CONSTRAINT fk_repository_project
    FOREIGN KEY (project_id) REFERENCES project(id);
