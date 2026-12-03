ALTER TABLE version_component_endpoint
    ADD CONSTRAINT version_component_endpoint_protocol_check CHECK (protocol IN ('http', 'tcp'));
ALTER TABLE service_component_endpoint
    ADD CONSTRAINT service_component_endpoint_protocol_check CHECK (protocol IN ('http', 'tcp'));
