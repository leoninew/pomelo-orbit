-- 1. Drop all 39 foreign keys before dropping supporting indexes (avoids MySQL error 1553).
ALTER TABLE deployment_dialogue_conversation DROP FOREIGN KEY fk_deployment_dialogue_conversation_project;
ALTER TABLE deployment_dialogue_message DROP FOREIGN KEY fk_deployment_dialogue_message_conversation;
ALTER TABLE gateway_acme_profile_version DROP FOREIGN KEY fk_gateway_acme_profile_version_application;
ALTER TABLE mcp_access_token DROP FOREIGN KEY fk_mcp_access_token_user;
ALTER TABLE pipeline_stage DROP FOREIGN KEY fk_pipeline_stage_pipeline;
ALTER TABLE pipeline_stage_reference DROP FOREIGN KEY fk_pipeline_stage_reference_pipeline;
ALTER TABLE project_member DROP FOREIGN KEY fk_project_member_project;
ALTER TABLE role_permission DROP FOREIGN KEY fk_role_permission_permission;
ALTER TABLE role_permission DROP FOREIGN KEY fk_role_permission_role;
ALTER TABLE service_component DROP FOREIGN KEY fk_service_component_service;
ALTER TABLE service_component_endpoint DROP FOREIGN KEY fk_service_component_endpoint_component;
ALTER TABLE service_component_env DROP FOREIGN KEY fk_service_component_env_component;
ALTER TABLE service_component_mount DROP FOREIGN KEY fk_service_component_mount_component;
ALTER TABLE service_component_resource DROP FOREIGN KEY fk_service_component_resource_component;
ALTER TABLE service_env DROP FOREIGN KEY fk_service_env_service;
ALTER TABLE version DROP FOREIGN KEY fk_version_application;
ALTER TABLE version_component DROP FOREIGN KEY fk_version_component_version;
ALTER TABLE version_component_dependency DROP FOREIGN KEY fk_version_component_dependency_component;
ALTER TABLE version_component_device DROP FOREIGN KEY fk_version_component_device_component;
ALTER TABLE version_component_endpoint DROP FOREIGN KEY fk_version_component_endpoint_component;
ALTER TABLE version_component_env DROP FOREIGN KEY fk_version_component_env_component;
ALTER TABLE version_component_healthcheck DROP FOREIGN KEY fk_version_component_healthcheck_component;
ALTER TABLE version_component_mount DROP FOREIGN KEY fk_version_component_mount_component;
ALTER TABLE version_component_resource DROP FOREIGN KEY fk_version_component_resource_component;
ALTER TABLE version_component_tmpfs DROP FOREIGN KEY fk_version_component_tmpfs_component;
ALTER TABLE version_component_ulimit DROP FOREIGN KEY fk_version_component_ulimit_component;

ALTER TABLE application DROP FOREIGN KEY fk_application_project;
ALTER TABLE deployment DROP FOREIGN KEY fk_deployment_project;
ALTER TABLE deployment DROP FOREIGN KEY fk_deployment_rollback_from;
ALTER TABLE gateway_acme_profile_version DROP FOREIGN KEY fk_gateway_acme_profile_version_version;
ALTER TABLE gateway_config DROP FOREIGN KEY fk_gateway_config_application;
ALTER TABLE repository DROP FOREIGN KEY fk_repository_project;
ALTER TABLE repository_credential DROP FOREIGN KEY fk_repository_credential_project;
ALTER TABLE route DROP FOREIGN KEY fk_route_project;
ALTER TABLE service DROP FOREIGN KEY fk_service_application;
ALTER TABLE service DROP FOREIGN KEY fk_service_version;
ALTER TABLE service_component DROP FOREIGN KEY fk_service_component_source_version_component;
ALTER TABLE user_role DROP FOREIGN KEY fk_user_role_role;
ALTER TABLE version DROP FOREIGN KEY fk_version_created_from_version;

-- 2. Drop the 5 supporting indexes.
DROP INDEX idx_deployment_rollback_from_deployment_id ON deployment;
DROP INDEX idx_gateway_acme_profile_version_version_id ON gateway_acme_profile_version;
DROP INDEX idx_repository_project_id ON repository;
DROP INDEX idx_service_component_source_version_component_id ON service_component;
DROP INDEX idx_version_created_from_version_id ON version;
