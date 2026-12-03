ALTER TABLE version_component_endpoint
    ADD CONSTRAINT chk_version_component_endpoint_protocol CHECK (protocol IN ('http', 'tcp'));
ALTER TABLE service_component_endpoint
    ADD CONSTRAINT chk_service_component_endpoint_protocol CHECK (protocol IN ('http', 'tcp'));
