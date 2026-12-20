DROP INDEX idx_background_task_entity;
DROP INDEX idx_background_task_lease;
DROP INDEX idx_background_task_claim;

ALTER TABLE background_task DROP COLUMN entity_id;
ALTER TABLE background_task DROP COLUMN entity_type;
ALTER TABLE background_task DROP COLUMN available_at;
ALTER TABLE background_task DROP COLUMN lease_expires_at;
ALTER TABLE background_task DROP COLUMN heartbeat_at;
