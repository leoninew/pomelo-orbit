ALTER TABLE repository ADD CONSTRAINT fk_repository_git_credential
    FOREIGN KEY (git_credential_id) REFERENCES repository_credential(id);

ALTER TABLE repository_credential ADD COLUMN subtype VARCHAR(64) NOT NULL DEFAULT '';

UPDATE repository_credential
SET subtype = type, type = 'git'
WHERE project_id IS NULL
  AND type IN ('git_ssh', 'github_token', 'gitee_token', 'gitea_token');

UPDATE repository_credential
SET subtype = '', type = 'registry'
WHERE project_id IS NULL
  AND type = 'registry_token';

CREATE INDEX idx_repository_credential_type ON repository_credential(project_id, type, id);
