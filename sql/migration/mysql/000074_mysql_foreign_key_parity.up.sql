-- 1. Top-down cleanup of CASCADE-owned orphans and nullable self-references only.
-- NO ACTION cross-domain orphans are deliberately preserved so FK creation fails fast.

DELETE child FROM service_component child
LEFT JOIN service parent ON parent.id = child.service_id
WHERE parent.id IS NULL;

DELETE child FROM service_component_endpoint child
LEFT JOIN service_component parent ON parent.id = child.service_component_id
WHERE parent.id IS NULL;

DELETE child FROM service_component_env child
LEFT JOIN service_component parent ON parent.id = child.service_component_id
WHERE parent.id IS NULL;

DELETE child FROM service_component_mount child
LEFT JOIN service_component parent ON parent.id = child.service_component_id
WHERE parent.id IS NULL;

DELETE child FROM service_component_resource child
LEFT JOIN service_component parent ON parent.id = child.service_component_id
WHERE parent.id IS NULL;

DELETE child FROM service_env child
LEFT JOIN service parent ON parent.id = child.service_id
WHERE parent.id IS NULL;

DELETE child FROM gateway_acme_profile_version child
LEFT JOIN gateway_config parent ON parent.application_id = child.application_id
WHERE parent.application_id IS NULL;

UPDATE version v
LEFT JOIN version parent ON parent.id = v.created_from_version_id
LEFT JOIN application parent_app ON parent_app.id = parent.application_id
LEFT JOIN service svc_ref ON svc_ref.version_id = parent.id
LEFT JOIN gateway_acme_profile_version gw_ref ON gw_ref.version_id = parent.id
SET v.created_from_version_id = NULL
WHERE v.created_from_version_id IS NOT NULL
  AND (
    parent.id IS NULL
    OR (parent_app.id IS NULL AND svc_ref.id IS NULL AND gw_ref.version_id IS NULL)
  );

DELETE v FROM version v
LEFT JOIN application a ON a.id = v.application_id
LEFT JOIN service s ON s.version_id = v.id
LEFT JOIN gateway_acme_profile_version g ON g.version_id = v.id
WHERE a.id IS NULL
  AND s.id IS NULL
  AND g.version_id IS NULL;

DELETE vc FROM version_component vc
LEFT JOIN version v ON v.id = vc.version_id
LEFT JOIN service_component sc ON sc.source_version_component_id = vc.id
WHERE v.id IS NULL
  AND sc.id IS NULL;

DELETE child FROM version_component_dependency child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_device child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_endpoint child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_env child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_healthcheck child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_mount child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_resource child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_tmpfs child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

DELETE child FROM version_component_ulimit child
LEFT JOIN version_component parent ON parent.id = child.component_id
WHERE parent.id IS NULL;

UPDATE deployment d
LEFT JOIN deployment parent ON parent.id = d.rollback_from_deployment_id
SET d.rollback_from_deployment_id = NULL
WHERE d.rollback_from_deployment_id IS NOT NULL
  AND parent.id IS NULL;

DELETE child FROM deployment_dialogue_conversation child
LEFT JOIN project parent ON parent.id = child.project_id
WHERE parent.id IS NULL;

DELETE child FROM deployment_dialogue_message child
LEFT JOIN deployment_dialogue_conversation parent ON parent.id = child.conversation_id
WHERE parent.id IS NULL;

DELETE child FROM pipeline_stage child
LEFT JOIN pipeline parent ON parent.id = child.pipeline_id
WHERE child.pipeline_id IS NOT NULL
  AND parent.id IS NULL;

DELETE child FROM pipeline_stage_reference child
LEFT JOIN pipeline parent ON parent.id = child.pipeline_id
WHERE parent.id IS NULL;

DELETE child FROM project_member child
LEFT JOIN project parent ON parent.id = child.project_id
WHERE parent.id IS NULL;

DELETE child FROM mcp_access_token child
LEFT JOIN user parent ON parent.id = child.user_id
WHERE parent.id IS NULL;

DELETE child FROM role_permission child
LEFT JOIN role parent_role ON parent_role.id = child.role_id
LEFT JOIN permission parent_perm ON parent_perm.id = child.permission_id
WHERE parent_role.id IS NULL
   OR parent_perm.id IS NULL;

-- 2. Add 5 missing supporting indexes for InnoDB foreign keys.
CREATE INDEX idx_deployment_rollback_from_deployment_id ON deployment (rollback_from_deployment_id);
CREATE INDEX idx_gateway_acme_profile_version_version_id ON gateway_acme_profile_version (version_id);
CREATE INDEX idx_repository_project_id ON repository (project_id);
CREATE INDEX idx_service_component_source_version_component_id ON service_component (source_version_component_id);
CREATE INDEX idx_version_created_from_version_id ON version (created_from_version_id);

-- 3. Add 26 ON DELETE CASCADE physical foreign keys.
ALTER TABLE deployment_dialogue_conversation
    ADD CONSTRAINT fk_deployment_dialogue_conversation_project
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE;
ALTER TABLE deployment_dialogue_message
    ADD CONSTRAINT fk_deployment_dialogue_message_conversation
    FOREIGN KEY (conversation_id) REFERENCES deployment_dialogue_conversation(id) ON DELETE CASCADE;
ALTER TABLE gateway_acme_profile_version
    ADD CONSTRAINT fk_gateway_acme_profile_version_application
    FOREIGN KEY (application_id) REFERENCES gateway_config(application_id) ON DELETE CASCADE;
ALTER TABLE mcp_access_token
    ADD CONSTRAINT fk_mcp_access_token_user
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE;
ALTER TABLE pipeline_stage
    ADD CONSTRAINT fk_pipeline_stage_pipeline
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE;
ALTER TABLE pipeline_stage_reference
    ADD CONSTRAINT fk_pipeline_stage_reference_pipeline
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE;
ALTER TABLE project_member
    ADD CONSTRAINT fk_project_member_project
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE;
ALTER TABLE role_permission
    ADD CONSTRAINT fk_role_permission_permission
    FOREIGN KEY (permission_id) REFERENCES permission(id) ON DELETE CASCADE;
ALTER TABLE role_permission
    ADD CONSTRAINT fk_role_permission_role
    FOREIGN KEY (role_id) REFERENCES role(id) ON DELETE CASCADE;
ALTER TABLE service_component
    ADD CONSTRAINT fk_service_component_service
    FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE;
ALTER TABLE service_component_endpoint
    ADD CONSTRAINT fk_service_component_endpoint_component
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE;
ALTER TABLE service_component_env
    ADD CONSTRAINT fk_service_component_env_component
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE;
ALTER TABLE service_component_mount
    ADD CONSTRAINT fk_service_component_mount_component
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE;
ALTER TABLE service_component_resource
    ADD CONSTRAINT fk_service_component_resource_component
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE;
ALTER TABLE service_env
    ADD CONSTRAINT fk_service_env_service
    FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE;
ALTER TABLE version
    ADD CONSTRAINT fk_version_application
    FOREIGN KEY (application_id) REFERENCES application(id) ON DELETE CASCADE;
ALTER TABLE version_component
    ADD CONSTRAINT fk_version_component_version
    FOREIGN KEY (version_id) REFERENCES version(id) ON DELETE CASCADE;
ALTER TABLE version_component_dependency
    ADD CONSTRAINT fk_version_component_dependency_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_device
    ADD CONSTRAINT fk_version_component_device_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_endpoint
    ADD CONSTRAINT fk_version_component_endpoint_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_env
    ADD CONSTRAINT fk_version_component_env_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_healthcheck
    ADD CONSTRAINT fk_version_component_healthcheck_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_mount
    ADD CONSTRAINT fk_version_component_mount_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_resource
    ADD CONSTRAINT fk_version_component_resource_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_tmpfs
    ADD CONSTRAINT fk_version_component_tmpfs_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;
ALTER TABLE version_component_ulimit
    ADD CONSTRAINT fk_version_component_ulimit_component
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE;

-- 4. Add 13 NO ACTION physical foreign keys.
ALTER TABLE application
    ADD CONSTRAINT fk_application_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE deployment
    ADD CONSTRAINT fk_deployment_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE deployment
    ADD CONSTRAINT fk_deployment_rollback_from
    FOREIGN KEY (rollback_from_deployment_id) REFERENCES deployment(id);
ALTER TABLE gateway_acme_profile_version
    ADD CONSTRAINT fk_gateway_acme_profile_version_version
    FOREIGN KEY (version_id) REFERENCES version(id);
ALTER TABLE gateway_config
    ADD CONSTRAINT fk_gateway_config_application
    FOREIGN KEY (application_id) REFERENCES application(id);
ALTER TABLE repository
    ADD CONSTRAINT fk_repository_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE repository_credential
    ADD CONSTRAINT fk_repository_credential_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE route
    ADD CONSTRAINT fk_route_project
    FOREIGN KEY (project_id) REFERENCES project(id);
ALTER TABLE service
    ADD CONSTRAINT fk_service_application
    FOREIGN KEY (application_id) REFERENCES application(id);
ALTER TABLE service
    ADD CONSTRAINT fk_service_version
    FOREIGN KEY (version_id) REFERENCES version(id);
ALTER TABLE service_component
    ADD CONSTRAINT fk_service_component_source_version_component
    FOREIGN KEY (source_version_component_id) REFERENCES version_component(id);
ALTER TABLE user_role
    ADD CONSTRAINT fk_user_role_role
    FOREIGN KEY (role_id) REFERENCES role(id);
ALTER TABLE version
    ADD CONSTRAINT fk_version_created_from_version
    FOREIGN KEY (created_from_version_id) REFERENCES version(id);
