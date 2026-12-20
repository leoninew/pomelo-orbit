ALTER TABLE background_task ADD COLUMN heartbeat_at DATETIME(3);
ALTER TABLE background_task ADD COLUMN lease_expires_at DATETIME(3);
ALTER TABLE background_task ADD COLUMN available_at DATETIME(3);
ALTER TABLE background_task ADD COLUMN entity_type VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE background_task ADD COLUMN entity_id VARCHAR(26) NOT NULL DEFAULT '';

UPDATE background_task
SET heartbeat_at = COALESCE(locked_at, updated_at),
    lease_expires_at = updated_at
WHERE status = 'running' AND lease_expires_at IS NULL;

CREATE INDEX idx_background_task_claim ON background_task (status, target_node_id, available_at, created_at, id);
CREATE INDEX idx_background_task_lease ON background_task (status, lease_expires_at);
CREATE INDEX idx_background_task_entity ON background_task (entity_type, entity_id);
