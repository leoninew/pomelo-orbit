PRAGMA foreign_keys = OFF;
BEGIN TRANSACTION;

-- 1. Idempotent cleanup of orphan rows before adding strong-ownership foreign keys.
DELETE FROM user_role
WHERE NOT EXISTS (SELECT 1 FROM user WHERE user.id = user_role.user_id);

DELETE FROM project_member
WHERE NOT EXISTS (SELECT 1 FROM user WHERE user.id = project_member.user_id);

UPDATE service
SET project_id = (
    SELECT a.project_id
    FROM application AS a
    WHERE a.id = service.application_id
)
WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = service.project_id)
  AND EXISTS (
      SELECT 1
      FROM application AS a
      JOIN project AS p ON p.id = a.project_id
      WHERE a.id = service.application_id
  );

DELETE FROM service_component_env
WHERE service_component_id IN (
    SELECT sc.id
    FROM service_component AS sc
    JOIN service AS s ON s.id = sc.service_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service_component_mount
WHERE service_component_id IN (
    SELECT sc.id
    FROM service_component AS sc
    JOIN service AS s ON s.id = sc.service_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service_component_resource
WHERE service_component_id IN (
    SELECT sc.id
    FROM service_component AS sc
    JOIN service AS s ON s.id = sc.service_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service_component_endpoint
WHERE service_component_id IN (
    SELECT sc.id
    FROM service_component AS sc
    JOIN service AS s ON s.id = sc.service_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service_component
WHERE service_id IN (
    SELECT s.id
    FROM service AS s
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service_env
WHERE service_id IN (
    SELECT s.id
    FROM service AS s
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = s.project_id)
);

DELETE FROM service
WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = service.project_id);

DELETE FROM environment_node_access
WHERE environment_id IN (
    SELECT e.id
    FROM environment AS e
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment_credential
WHERE access_id IN (
    SELECT ea.id
    FROM environment_access AS ea
    JOIN environment AS e ON e.id = ea.environment_id
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment_access
WHERE environment_id IN (
    SELECT e.id
    FROM environment AS e
    WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = e.project_id)
);

DELETE FROM environment
WHERE NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = environment.project_id);

UPDATE environment
SET gateway_application_id = NULL
WHERE gateway_application_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM application AS a WHERE a.id = environment.gateway_application_id);

DELETE FROM pipeline_stage_run
WHERE NOT EXISTS (SELECT 1 FROM pipeline_run AS pr WHERE pr.id = pipeline_stage_run.pipeline_run_id);

DELETE FROM pipeline_run_version_binding
WHERE NOT EXISTS (SELECT 1 FROM pipeline_run AS pr WHERE pr.id = pipeline_run_version_binding.pipeline_run_id);

UPDATE pipeline
SET project_id = NULL
WHERE project_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM project AS p WHERE p.id = pipeline.project_id);

-- 2. Rebuild repository without dead project_id column and FK.
CREATE TABLE repository_new (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    repository_type TEXT NOT NULL DEFAULT 'remote_git',
    repository_url TEXT NOT NULL,
    git_credential_id TEXT,
    variable_overrides TEXT NOT NULL DEFAULT '[]',
    default_branch TEXT NOT NULL DEFAULT 'master',
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (git_credential_id) REFERENCES repository_credential(id)
);

INSERT INTO repository_new (
    id, name, code, repository_type, repository_url, git_credential_id,
    variable_overrides, default_branch, created_at, updated_at
)
SELECT
    id, name, code, repository_type, repository_url, git_credential_id,
    variable_overrides, default_branch, created_at, updated_at
FROM repository;

DROP TABLE repository;
ALTER TABLE repository_new RENAME TO repository;
CREATE INDEX idx_repository_name ON repository(name);
CREATE INDEX idx_repository_credential ON repository(git_credential_id);
CREATE UNIQUE INDEX uq_repository_code ON repository(code);

-- 3. Rebuild repository_credential without dead project_id column and rebuild idx_repository_credential_type.
CREATE TABLE repository_credential_new (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    subtype TEXT NOT NULL DEFAULT '',
    encrypted_data TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    CONSTRAINT uq_repository_credential_name UNIQUE (name)
);

INSERT INTO repository_credential_new (
    id, name, type, subtype, encrypted_data, revision, created_at, updated_at
)
SELECT
    id, name, type, subtype, encrypted_data, revision, created_at, updated_at
FROM repository_credential;

DROP TABLE repository_credential;
ALTER TABLE repository_credential_new RENAME TO repository_credential;
CREATE INDEX idx_repository_credential_type ON repository_credential(type, id);

-- 4. Rebuild pipeline_run_output without dead image_ref, local_image_sha256, source_output_id columns.
CREATE TABLE pipeline_run_output_new (
    id TEXT PRIMARY KEY,
    project_id TEXT REFERENCES project(id),
    pipeline_run_id TEXT NOT NULL,
    repository_id TEXT NOT NULL DEFAULT '',
    repository_name TEXT NOT NULL DEFAULT '',
    pipeline_id TEXT NOT NULL DEFAULT '',
    pipeline_name TEXT NOT NULL DEFAULT '',
    pipeline_stage_id TEXT NOT NULL,
    stage_name TEXT NOT NULL,
    collector TEXT NOT NULL,
    name TEXT NOT NULL,
    location TEXT,
    value TEXT,
    value_format TEXT,
    created_at DATETIME NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO pipeline_run_output_new (
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, created_at
)
SELECT
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, created_at
FROM pipeline_run_output;

DROP TABLE pipeline_run_output;
ALTER TABLE pipeline_run_output_new RENAME TO pipeline_run_output;
CREATE INDEX idx_pipeline_run_output_run ON pipeline_run_output(pipeline_run_id);
CREATE INDEX idx_pipeline_run_output_run_stage ON pipeline_run_output(pipeline_run_id, pipeline_stage_id);
CREATE INDEX idx_pipeline_run_output_project ON pipeline_run_output(project_id);

-- 5. Rebuild 7 tables to enforce 8 strong-ownership physical foreign keys.
CREATE TABLE user_role_new (
    user_id TEXT NOT NULL,
    role_id TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (user_id, role_id),
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE,
    FOREIGN KEY (role_id) REFERENCES role(id)
);

INSERT INTO user_role_new (user_id, role_id, created_at)
SELECT user_id, role_id, created_at
FROM user_role;

DROP TABLE user_role;
ALTER TABLE user_role_new RENAME TO user_role;
CREATE INDEX idx_user_role_role_id ON user_role(role_id);

CREATE TABLE project_member_new (
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (project_id, user_id),
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE
);

INSERT INTO project_member_new (project_id, user_id, created_at)
SELECT project_id, user_id, created_at
FROM project_member;

DROP TABLE project_member;
ALTER TABLE project_member_new RENAME TO project_member;
CREATE INDEX idx_project_member_user_id ON project_member(user_id);

CREATE TABLE service_new (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    application_id TEXT NOT NULL,
    code TEXT NOT NULL,
    version_id TEXT NOT NULL,
    status TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    deployment_directory TEXT NOT NULL DEFAULT '',
    directory_target_revision BIGINT NOT NULL DEFAULT 0,
    runtime_directory TEXT NOT NULL DEFAULT '',
    runtime_target_revision BIGINT NOT NULL DEFAULT 0,
    current_deployment_id TEXT,
    FOREIGN KEY (project_id) REFERENCES project(id),
    FOREIGN KEY (application_id) REFERENCES application(id),
    FOREIGN KEY (version_id) REFERENCES version(id)
);

INSERT INTO service_new (
    id, project_id, application_id, code, version_id, status,
    created_at, updated_at, deployment_directory, directory_target_revision,
    runtime_directory, runtime_target_revision, current_deployment_id
)
SELECT
    id, project_id, application_id, code, version_id, status,
    created_at, updated_at, deployment_directory, directory_target_revision,
    runtime_directory, runtime_target_revision, current_deployment_id
FROM service;

DROP TABLE service;
ALTER TABLE service_new RENAME TO service;
CREATE UNIQUE INDEX uq_service_project_code ON service(project_id, code);
CREATE INDEX idx_service_version ON service(version_id);
CREATE INDEX idx_service_application ON service(application_id);

CREATE TABLE environment_new (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL UNIQUE REFERENCES project(id),
    code TEXT NOT NULL UNIQUE,
    platform TEXT NOT NULL CHECK (platform IN ('linux', 'windows')),
    workspace_root TEXT,
    target_revision INTEGER NOT NULL CHECK (target_revision >= 1),
    gateway_application_id TEXT UNIQUE REFERENCES application(id),
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO environment_new (
    id, project_id, code, platform, workspace_root, target_revision,
    gateway_application_id, created_at, updated_at
)
SELECT
    id, project_id, code, platform, workspace_root, target_revision,
    gateway_application_id, created_at, updated_at
FROM environment;

DROP TABLE environment;
ALTER TABLE environment_new RENAME TO environment;

CREATE TABLE pipeline_stage_run_new (
    id TEXT PRIMARY KEY,
    pipeline_run_id TEXT NOT NULL,
    stage_id TEXT NOT NULL,
    stage_name TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at DATETIME,
    finished_at DATETIME,
    exit_code INTEGER,
    error_message TEXT,
    FOREIGN KEY (pipeline_run_id) REFERENCES pipeline_run(id) ON DELETE CASCADE
);

INSERT INTO pipeline_stage_run_new (
    id, pipeline_run_id, stage_id, stage_name, status,
    started_at, finished_at, exit_code, error_message
)
SELECT
    id, pipeline_run_id, stage_id, stage_name, status,
    started_at, finished_at, exit_code, error_message
FROM pipeline_stage_run;

DROP TABLE pipeline_stage_run;
ALTER TABLE pipeline_stage_run_new RENAME TO pipeline_stage_run;
CREATE INDEX idx_pipeline_stage_run_status ON pipeline_stage_run(status);
CREATE UNIQUE INDEX uq_pipeline_stage_run_run_stage ON pipeline_stage_run(pipeline_run_id, stage_id);

CREATE TABLE pipeline_run_version_binding_new (
    pipeline_run_id TEXT PRIMARY KEY REFERENCES pipeline_run(id) ON DELETE CASCADE,
    application_id TEXT NOT NULL,
    application_name TEXT NOT NULL,
    source_version_id TEXT NOT NULL,
    source_version_label TEXT NOT NULL,
    generated_version_id TEXT,
    generated_version_label TEXT
);

INSERT INTO pipeline_run_version_binding_new (
    pipeline_run_id, application_id, application_name, source_version_id,
    source_version_label, generated_version_id, generated_version_label
)
SELECT
    pipeline_run_id, application_id, application_name, source_version_id,
    source_version_label, generated_version_id, generated_version_label
FROM pipeline_run_version_binding;

DROP TABLE pipeline_run_version_binding;
ALTER TABLE pipeline_run_version_binding_new RENAME TO pipeline_run_version_binding;
CREATE INDEX idx_pipeline_run_version_binding_source_version ON pipeline_run_version_binding(source_version_id);
CREATE INDEX idx_pipeline_run_version_binding_generated_version ON pipeline_run_version_binding(generated_version_id);

CREATE TABLE pipeline_new (
    id TEXT PRIMARY KEY,
    project_id TEXT REFERENCES project(id),
    kind TEXT NOT NULL,
    source_pipeline_id TEXT,
    source_template_name TEXT,
    source_template_version INTEGER,
    application_id TEXT,
    application_name TEXT,
    repository_id TEXT,
    repository_name TEXT,
    version_fork_strategy TEXT,
    fixed_version_id TEXT,
    fixed_version_label TEXT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    variable_declarations TEXT NOT NULL DEFAULT '[]',
    version INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
    UNIQUE (project_id, name)
);

INSERT INTO pipeline_new (
    id, project_id, kind, source_pipeline_id, source_template_name, source_template_version,
    application_id, application_name, repository_id, repository_name,
    version_fork_strategy, fixed_version_id, fixed_version_label, name,
    description, variable_declarations, version, created_at, updated_at
)
SELECT
    id, project_id, kind, source_pipeline_id, source_template_name, source_template_version,
    application_id, application_name, repository_id, repository_name,
    version_fork_strategy, fixed_version_id, fixed_version_label, name,
    description, variable_declarations, version, created_at, updated_at
FROM pipeline;

DROP TABLE pipeline;
ALTER TABLE pipeline_new RENAME TO pipeline;
CREATE INDEX idx_pipeline_project ON pipeline(project_id);
CREATE INDEX idx_pipeline_kind ON pipeline(kind);
CREATE INDEX idx_pipeline_source_pipeline ON pipeline(source_pipeline_id);
CREATE INDEX idx_pipeline_application ON pipeline(application_id);
CREATE INDEX idx_pipeline_repository ON pipeline(repository_id);

-- 6. Add 6 high-frequency composite/single-column indexes.
CREATE INDEX idx_background_task_poll ON background_task(status, target_node_id, available_at);
CREATE INDEX idx_pipeline_stage_run_run_id ON pipeline_stage_run(pipeline_run_id);
CREATE INDEX idx_service_project_app ON service(project_id, application_id);
CREATE INDEX idx_service_version_id ON service(version_id);
CREATE INDEX idx_route_service_id ON route(service_id);
CREATE INDEX idx_deployment_service_id_id ON deployment(service_id, id);

COMMIT;
PRAGMA foreign_keys = ON;
