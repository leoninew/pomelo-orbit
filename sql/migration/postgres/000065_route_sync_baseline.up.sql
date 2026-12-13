ALTER TABLE route
    ADD COLUMN synced_config_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN synced_at TIMESTAMP NULL;
