-- 1. Drop dead columns and rebuild idx_repository_credential_type(type, id).
ALTER TABLE repository DROP COLUMN project_id;

DROP INDEX IF EXISTS idx_repository_credential_type;
ALTER TABLE repository_credential DROP COLUMN project_id;
CREATE INDEX idx_repository_credential_type ON repository_credential(type, id);

ALTER TABLE pipeline_run_output
    DROP COLUMN image_ref,
    DROP COLUMN local_image_sha256,
    DROP COLUMN source_output_id;

-- 2. Idempotent cleanup of orphan rows before adding strong-ownership foreign keys.
DELETE FROM user_role
WHERE NOT EXISTS (SELECT 1 FROM "user" WHERE "user".id = user_role.user_id);

DELETE FROM project_member
WHERE NOT EXISTS (SELECT 1 FROM "user" WHERE "user".id = project_member.user_id);

UPDATE service AS s
SET project_id = a.project_id
FROM application AS a
JOIN project AS p ON p.id = a.project_id
WHERE a.id = s.application_id
  AND NOT EXISTS (SELECT 1 FROM project AS sp WHERE sp.id = s.project_id);

DELETE FROM service
WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = service.project_id);

DELETE FROM environment_node_access
WHERE environment_id IN (
    SELECT e.id
    FROM environment AS e
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment_credential
WHERE access_id IN (
    SELECT ea.id
    FROM environment_access AS ea
    JOIN environment AS e ON e.id = ea.environment_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment_access
WHERE environment_id IN (
    SELECT e.id
    FROM environment AS e
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment
WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = environment.project_id);

UPDATE environment
SET gateway_application_id = NULL
WHERE gateway_application_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM application AS a WHERE a.id = environment.gateway_application_id);

DELETE FROM pipeline_stage_run
WHERE NOT EXISTS (SELECT 1 FROM pipeline_run AS pr WHERE pr.id = pipeline_stage_run.pipeline_run_id);

DELETE FROM pipeline_run_version_binding
WHERE NOT EXISTS (SELECT 1 FROM pipeline_run AS pr WHERE pr.id = pipeline_run_version_binding.pipeline_run_id);

UPDATE pipeline
SET project_id = NULL
WHERE project_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = pipeline.project_id);

-- 3. Add 8 strong-ownership physical foreign keys.
ALTER TABLE user_role
    ADD CONSTRAINT fk_user_role_user
    FOREIGN KEY (user_id) REFERENCES "user"(id) ON DELETE CASCADE;
ALTER TABLE project_member
    ADD CONSTRAINT fk_project_member_user
    FOREIGN KEY (user_id) REFERENCES "user"(id) ON DELETE CASCADE;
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

-- 4. Add 6 high-frequency indexes.
CREATE INDEX idx_background_task_poll ON background_task(status, target_node_id, available_at);
CREATE INDEX idx_pipeline_stage_run_run_id ON pipeline_stage_run(pipeline_run_id);
CREATE INDEX idx_service_project_app ON service(project_id, application_id);
CREATE INDEX idx_service_version_id ON service(version_id);
CREATE INDEX idx_route_service_id ON route(service_id);
CREATE INDEX idx_deployment_service_id_id ON deployment(service_id, id);
