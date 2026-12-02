DROP INDEX idx_repository_credential_type ON repository_credential;

UPDATE repository_credential
SET type = subtype
WHERE project_id IS NULL
  AND type = 'git'
  AND subtype IN ('git_ssh', 'github_token', 'gitee_token', 'gitea_token');

UPDATE repository_credential
SET type = 'registry_token'
WHERE project_id IS NULL
  AND type = 'registry';

ALTER TABLE repository_credential DROP COLUMN subtype;

ALTER TABLE repository DROP FOREIGN KEY fk_repository_git_credential;
