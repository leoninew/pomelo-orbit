-- 1. Drop dead FKs, old indexes, and 5 dead columns; rebuild idx_repository_credential_type(type, id).
ALTER TABLE repository DROP FOREIGN KEY fk_repository_project;
DROP INDEX idx_repository_project_id ON repository;
ALTER TABLE repository DROP COLUMN project_id;

ALTER TABLE repository_credential DROP FOREIGN KEY fk_repository_credential_project;
DROP INDEX idx_repository_credential_type ON repository_credential;
ALTER TABLE repository_credential DROP COLUMN project_id;
CREATE INDEX idx_repository_credential_type ON repository_credential(type, id);

ALTER TABLE pipeline_run_output DROP FOREIGN KEY fk_pipeline_run_output_source;
ALTER TABLE pipeline_run_output
    DROP COLUMN image_ref,
    DROP COLUMN local_image_sha256,
    DROP COLUMN source_output_id;

-- 2. Idempotent cleanup of orphan rows before adding strong-ownership foreign keys.
DELETE ur FROM user_role ur
LEFT JOIN user u ON u.id = ur.user_id
WHERE u.id IS NULL;

DELETE pm FROM project_member pm
LEFT JOIN user u ON u.id = pm.user_id
WHERE u.id IS NULL;

UPDATE service s
LEFT JOIN project p ON p.id = s.project_id
JOIN application a ON a.id = s.application_id
JOIN project ap ON ap.id = a.project_id
SET s.project_id = a.project_id
WHERE p.id IS NULL;

DELETE s FROM service s
LEFT JOIN project p ON p.id = s.project_id
WHERE p.id IS NULL;

DELETE ena FROM environment_node_access ena
JOIN environment e ON e.id = ena.environment_id
LEFT JOIN project p ON p.id = e.project_id
WHERE p.id IS NULL;

DELETE ec FROM environment_credential ec
JOIN environment_access ea ON ea.id = ec.access_id
JOIN environment e ON e.id = ea.environment_id
LEFT JOIN project p ON p.id = e.project_id
WHERE p.id IS NULL;

DELETE ea FROM environment_access ea
JOIN environment e ON e.id = ea.environment_id
LEFT JOIN project p ON p.id = e.project_id
WHERE p.id IS NULL;

DELETE e FROM environment e
LEFT JOIN project p ON p.id = e.project_id
WHERE p.id IS NULL;

UPDATE environment e
LEFT JOIN application a ON a.id = e.gateway_application_id
SET e.gateway_application_id = NULL
WHERE e.gateway_application_id IS NOT NULL
  AND a.id IS NULL;

DELETE psr FROM pipeline_stage_run psr
LEFT JOIN pipeline_run pr ON pr.id = psr.pipeline_run_id
WHERE pr.id IS NULL;

DELETE prvb FROM pipeline_run_version_binding prvb
LEFT JOIN pipeline_run pr ON pr.id = prvb.pipeline_run_id
WHERE pr.id IS NULL;

UPDATE pipeline pl
LEFT JOIN project p ON p.id = pl.project_id
SET pl.project_id = NULL
WHERE pl.project_id IS NOT NULL
  AND p.id IS NULL;

-- 3. Add 6 high-frequency indexes.
CREATE INDEX idx_background_task_poll ON background_task(status, target_node_id, available_at);
CREATE INDEX idx_pipeline_stage_run_run_id ON pipeline_stage_run(pipeline_run_id);
CREATE INDEX idx_service_project_app ON service(project_id, application_id);
CREATE INDEX idx_service_version_id ON service(version_id);
CREATE INDEX idx_route_service_id ON route(service_id);
CREATE INDEX idx_deployment_service_id_id ON deployment(service_id, id);

-- 4. Add 8 strong-ownership physical foreign keys.
ALTER TABLE user_role
    ADD CONSTRAINT fk_user_role_user
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE;
ALTER TABLE project_member
    ADD CONSTRAINT fk_project_member_user
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE;
ALTER TABLE service
    ADD CONSTRAINT fk_service_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE environment
    ADD CONSTRAINT fk_environment_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE environment
    ADD CONSTRAINT fk_environment_gateway_application
    FOREIGN KEY (gateway_application_id) REFERENCES application(id);
ALTER TABLE pipeline_stage_run
    ADD CONSTRAINT fk_pipeline_stage_run_pipeline_run
    FOREIGN KEY (pipeline_run_id) REFERENCES pipeline_run(id) ON DELETE CASCADE;
ALTER TABLE pipeline_run_version_binding
    ADD CONSTRAINT fk_pipeline_run_version_binding_pipeline_run
    FOREIGN KEY (pipeline_run_id) REFERENCES pipeline_run(id) ON DELETE CASCADE;
ALTER TABLE pipeline
    ADD CONSTRAINT fk_pipeline_project
    FOREIGN KEY (project_id) REFERENCES project(id);
