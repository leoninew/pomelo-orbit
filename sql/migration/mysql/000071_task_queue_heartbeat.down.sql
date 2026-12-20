DROP INDEX idx_background_task_entity ON background_task;
DROP INDEX idx_background_task_lease ON background_task;
DROP INDEX idx_background_task_claim ON background_task;

ALTER TABLE background_task DROP COLUMN entity_id;
ALTER TABLE background_task DROP COLUMN entity_type;
ALTER TABLE background_task DROP COLUMN available_at;
ALTER TABLE background_task DROP COLUMN lease_expires_at;
ALTER TABLE background_task DROP COLUMN heartbeat_at;
