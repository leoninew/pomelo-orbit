-- SQLC schema snapshot for the complete MySQL database.
-- It mirrors numbered DDL migrations through 000030. Business data migrations are excluded.

CREATE TABLE IF NOT EXISTS background_task (
    id TEXT PRIMARY KEY,
    task_type TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL,
    attempts BIGINT NOT NULL,
    max_attempts BIGINT NOT NULL,
    target_node_id VARCHAR(128) NOT NULL DEFAULT '',
    locked_by TEXT,
    locked_at DATETIME,
    heartbeat_at DATETIME,
    lease_expires_at DATETIME,
    available_at DATETIME,
    entity_type VARCHAR(64) NOT NULL DEFAULT '',
    entity_id VARCHAR(26) NOT NULL DEFAULT '',
    started_at DATETIME,
    finished_at DATETIME,
    error_message TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_background_task_poll ON background_task(status, target_node_id, available_at);


CREATE TABLE IF NOT EXISTS role (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL UNIQUE,
    description TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS permission (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS role_permission (
    role_id TEXT NOT NULL,
    permission_id TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, permission_id),
    FOREIGN KEY (role_id) REFERENCES role(id) ON DELETE CASCADE,
    FOREIGN KEY (permission_id) REFERENCES permission(id) ON DELETE CASCADE
);


CREATE TABLE IF NOT EXISTS user (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_login_at DATETIME,
    oauth_provider TEXT NOT NULL DEFAULT '',
    oauth_provider_id TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL,
    auth_source TEXT NOT NULL DEFAULT 'password',
    status TEXT NOT NULL DEFAULT 'enabled'
);


CREATE TABLE IF NOT EXISTS user_role (
    user_id TEXT NOT NULL,
    role_id TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, role_id),
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE,
    FOREIGN KEY (role_id) REFERENCES role(id)
);


CREATE TABLE IF NOT EXISTS login_history (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    username TEXT NOT NULL,
    ip_address TEXT,
    user_agent TEXT,
    login_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    success BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS mcp_access_token (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    encrypted_token TEXT NULL,
    expires_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE
);

CREATE INDEX idx_mcp_access_token_user_created ON mcp_access_token(user_id, created_at DESC);


CREATE TABLE IF NOT EXISTS project (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_active BOOLEAN NOT NULL DEFAULT 1
);


CREATE TABLE IF NOT EXISTS project_member (
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, user_id),
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE
);


CREATE TABLE IF NOT EXISTS repository_credential (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    subtype VARCHAR(64) NOT NULL DEFAULT '',
    encrypted_data TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_repository_credential_name UNIQUE (name)
);

CREATE INDEX idx_repository_credential_type ON repository_credential(type, id);

CREATE TABLE IF NOT EXISTS artifact_registry (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    host TEXT NOT NULL,
    namespace TEXT NOT NULL,
    push_credential_id TEXT NULL REFERENCES repository_credential(id) ON DELETE RESTRICT,
    pull_credential_id TEXT NULL REFERENCES repository_credential(id) ON DELETE RESTRICT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_artifact_registry_name UNIQUE (name)
);

CREATE INDEX idx_artifact_registry_push_credential ON artifact_registry(push_credential_id);
CREATE INDEX idx_artifact_registry_pull_credential ON artifact_registry(pull_credential_id);


CREATE TABLE IF NOT EXISTS pipeline (
    id TEXT PRIMARY KEY,
    project_id TEXT REFERENCES project(id),
    kind TEXT NOT NULL,
    source_pipeline_id TEXT,
    source_template_name TEXT,
    source_template_version BIGINT,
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
    version BIGINT NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (project_id, name)
);


CREATE TABLE IF NOT EXISTS pipeline_stage (
    id TEXT PRIMARY KEY,
    project_id TEXT,
    kind TEXT NOT NULL,
    pipeline_id TEXT,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    version BIGINT,
    source_template_stage_id TEXT,
    source_template_stage_name TEXT,
    source_template_stage_version BIGINT,
    source_template_stage_description TEXT,
    artifacts TEXT,
    depends_on TEXT,
    sort_order BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    UNIQUE (pipeline_id, name)
);


CREATE TABLE IF NOT EXISTS pipeline_stage_reference (
    id TEXT PRIMARY KEY,
    pipeline_id TEXT NOT NULL,
    source_template_stage_id TEXT NOT NULL,
    source_template_stage_name TEXT NOT NULL,
    source_template_stage_version BIGINT NOT NULL,
    source_template_stage_description TEXT NOT NULL,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    artifacts TEXT NOT NULL DEFAULT '[]',
    depends_on TEXT NOT NULL DEFAULT '[]',
    sort_order BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    UNIQUE (pipeline_id, name)
);


CREATE TABLE IF NOT EXISTS pipeline_snapshot (
    id TEXT PRIMARY KEY,
    project_id TEXT,
    pipeline_id TEXT NOT NULL,
    pipeline_name TEXT NOT NULL,
    pipeline_version BIGINT NOT NULL,
    source_pipeline_id TEXT NOT NULL,
    source_template_name TEXT NOT NULL,
    source_template_version BIGINT NOT NULL,
    application_id TEXT,
    application_name TEXT,
    repository_id TEXT NOT NULL,
    repository_name TEXT NOT NULL,
    version_fork_strategy TEXT,
    fixed_version_id TEXT,
    fixed_version_label TEXT,
    stages_snapshot TEXT NOT NULL DEFAULT '[]',
    variables_snapshot TEXT NOT NULL DEFAULT '[]',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (pipeline_id, pipeline_version)
);


CREATE TABLE IF NOT EXISTS repository (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    repository_type TEXT NOT NULL DEFAULT 'remote_git',
    repository_url TEXT NOT NULL,
    git_credential_id TEXT,
    variable_overrides TEXT NOT NULL DEFAULT '[]',
    default_branch TEXT NOT NULL DEFAULT 'master',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (git_credential_id) REFERENCES repository_credential(id)
);

CREATE UNIQUE INDEX uq_repository_code ON repository(code);


CREATE TABLE IF NOT EXISTS pipeline_run (
    id TEXT PRIMARY KEY,
    project_id TEXT,
    repository_id TEXT NOT NULL,
    repository_name TEXT NOT NULL DEFAULT '',
    snapshot_id TEXT NOT NULL,
    pipeline_id TEXT NOT NULL,
    pipeline_name TEXT NOT NULL,
    pipeline_version BIGINT NOT NULL,
    `trigger` TEXT NOT NULL,
    repository_ref TEXT NOT NULL,
    variables_snapshot TEXT NOT NULL DEFAULT '[]',
    status TEXT NOT NULL,
    retry_of TEXT,
    environment_id TEXT,
    environment_target_type TEXT,
    environment_target_revision BIGINT,
    environment_access_id VARCHAR(26),
    environment_access_revision BIGINT,
    ssh_credential_id TEXT,
    ssh_credential_revision BIGINT,
    started_at DATETIME,
    finished_at DATETIME,
    error_message TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);


CREATE TABLE IF NOT EXISTS pipeline_stage_registry (
    stage_id TEXT NOT NULL REFERENCES pipeline_stage(id) ON DELETE CASCADE,
    registry_id TEXT NOT NULL REFERENCES artifact_registry(id),
    PRIMARY KEY (stage_id, registry_id)
);
CREATE TABLE IF NOT EXISTS pipeline_run_archive (
    pipeline_run_id TEXT PRIMARY KEY REFERENCES pipeline_run(id) ON DELETE CASCADE,
    targets TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS pipeline_stage_run (
    id TEXT PRIMARY KEY,
    pipeline_run_id TEXT NOT NULL,
    stage_id TEXT NOT NULL,
    stage_name TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at DATETIME,
    finished_at DATETIME,
    exit_code BIGINT,
    error_message TEXT,
    FOREIGN KEY (pipeline_run_id) REFERENCES pipeline_run(id) ON DELETE CASCADE
);
CREATE INDEX idx_pipeline_stage_run_run_id ON pipeline_stage_run(pipeline_run_id);


CREATE TABLE IF NOT EXISTS pipeline_run_version_binding (
    pipeline_run_id TEXT PRIMARY KEY REFERENCES pipeline_run(id) ON DELETE CASCADE,
    application_id TEXT NOT NULL,
    application_name TEXT NOT NULL,
    source_version_id TEXT NOT NULL,
    source_version_label TEXT NOT NULL,
    generated_version_id TEXT,
    generated_version_label TEXT
);


CREATE TABLE IF NOT EXISTS registry_artifact (
    id VARCHAR(26) PRIMARY KEY,
    project_id VARCHAR(26) NOT NULL,
    storage_type VARCHAR(16) NOT NULL DEFAULT 'registry',
    artifact_registry_id VARCHAR(26) NULL,
    artifact_registry_name VARCHAR(255) NOT NULL,
    registry_host VARCHAR(255) NOT NULL,
    registry_namespace VARCHAR(255) NOT NULL DEFAULT '',
    image_name VARCHAR(255) NOT NULL,
    tag VARCHAR(255) NOT NULL,
    image_ref VARCHAR(512) NOT NULL,
    remote_digest VARCHAR(128) NULL,
    local_image_sha256 VARCHAR(128) NOT NULL,
    name VARCHAR(255) NOT NULL,
    pipeline_run_id VARCHAR(26) NOT NULL,
    repository_id VARCHAR(26) NOT NULL DEFAULT '',
    repository_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_id VARCHAR(26) NOT NULL DEFAULT '',
    pipeline_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_stage_id VARCHAR(26) NOT NULL,
    stage_name VARCHAR(255) NOT NULL,
    source_commit_sha VARCHAR(128) NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_registry_artifact_project (project_id, id),
    INDEX idx_registry_artifact_project_storage (project_id, storage_type, id),
    INDEX idx_registry_artifact_registry_project (artifact_registry_id, project_id, id),
    INDEX idx_registry_artifact_run (pipeline_run_id),
    INDEX idx_registry_artifact_repository (repository_id),
    INDEX idx_registry_artifact_pipeline (pipeline_id),
    CONSTRAINT chk_registry_artifact_storage_type CHECK (storage_type IN ('registry', 'local')),
    CONSTRAINT fk_registry_artifact_project FOREIGN KEY (project_id) REFERENCES project(id),
    CONSTRAINT fk_registry_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE SET NULL
);


CREATE TABLE IF NOT EXISTS pipeline_run_output (
    id VARCHAR(26) PRIMARY KEY,
    project_id VARCHAR(26) NULL,
    pipeline_run_id VARCHAR(26) NOT NULL,
    repository_id VARCHAR(26) NOT NULL DEFAULT '',
    repository_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_id VARCHAR(26) NOT NULL DEFAULT '',
    pipeline_name VARCHAR(255) NOT NULL DEFAULT '',
    pipeline_stage_id VARCHAR(26) NOT NULL,
    stage_name VARCHAR(255) NOT NULL,
    collector VARCHAR(64) NOT NULL,
    name VARCHAR(255) NOT NULL,
    location VARCHAR(1024) NULL,
    value TEXT NULL,
    value_format VARCHAR(64) NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_pipeline_run_output_run (pipeline_run_id),
    INDEX idx_pipeline_run_output_run_stage (pipeline_run_id, pipeline_stage_id),
    INDEX idx_pipeline_run_output_project (project_id),
    CONSTRAINT fk_pipeline_run_output_project FOREIGN KEY (project_id) REFERENCES project(id)
);


CREATE TABLE IF NOT EXISTS application (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'standard',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    project_id VARCHAR(26) REFERENCES project(id)
);

CREATE INDEX idx_application_project ON application(project_id);
CREATE UNIQUE INDEX uq_application_project_name ON application(project_id, name);
CREATE UNIQUE INDEX uq_application_project_code ON application(project_id, code);


CREATE TABLE IF NOT EXISTS version (
    id TEXT PRIMARY KEY,
    application_id TEXT NOT NULL,
    label TEXT NOT NULL,
    status TEXT NOT NULL,
    created_from_version_id TEXT,
    note TEXT,
    component_summary TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (application_id) REFERENCES application(id) ON DELETE CASCADE,
    FOREIGN KEY (created_from_version_id) REFERENCES version(id),
    UNIQUE(application_id, label)
);
CREATE INDEX idx_version_created_from_version_id ON version (created_from_version_id);


CREATE TABLE IF NOT EXISTS version_component (
    id TEXT PRIMARY KEY,
    version_id TEXT NOT NULL,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    artifact_registry_id TEXT NULL REFERENCES artifact_registry(id) ON DELETE RESTRICT,
    artifact_id TEXT,
    command_json TEXT NOT NULL DEFAULT '[]',
    pull_policy TEXT NOT NULL CHECK (pull_policy IN ('always', 'missing', 'never')),
    restart_policy TEXT,
    container_user TEXT,
    group_add_json TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    entrypoint_json TEXT NOT NULL DEFAULT '[]',
    artifact_name TEXT,
    artifact_image_ref TEXT,
    artifact_local_image_sha256 TEXT,
    artifact_source_commit_sha TEXT,
    FOREIGN KEY (version_id) REFERENCES version(id) ON DELETE CASCADE,
    UNIQUE(version_id, name)
);

CREATE INDEX idx_version_component_artifact_id ON version_component(artifact_id);
CREATE INDEX idx_version_component_artifact_registry ON version_component(artifact_registry_id);


CREATE TABLE IF NOT EXISTS version_component_env (
    component_id TEXT NOT NULL,
    env_key TEXT NOT NULL,
    value TEXT NOT NULL,
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, env_key),
    UNIQUE (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_endpoint (
    component_id TEXT NOT NULL,
    protocol TEXT NOT NULL,
    container_port BIGINT NOT NULL CHECK (container_port BETWEEN 1 AND 65535),
    mode TEXT NOT NULL DEFAULT 'internal' CHECK (mode IN ('internal', 'local', 'host', 'gateway')),
    bind_address TEXT,
    listen_port BIGINT CHECK (listen_port IS NULL OR listen_port BETWEEN 1 AND 65535),
    entrypoint TEXT,
    path_prefix TEXT,
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, protocol, container_port),
    UNIQUE (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_mount (
    component_id TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('directory', 'file', 'named_volume', 'controlled_file')),
    source TEXT NOT NULL,
    target TEXT NOT NULL,
    read_only BIGINT NOT NULL DEFAULT 0 CHECK (read_only IN (0, 1)),
    source_is_host_path BIGINT NOT NULL DEFAULT 0 CHECK (source_is_host_path IN (0, 1)),
    shared BIGINT NOT NULL DEFAULT 0 CHECK (shared IN (0, 1)),
    content TEXT,
    mode TEXT NOT NULL DEFAULT '',
    ignore_if_exists BIGINT NOT NULL DEFAULT 0 CHECK (ignore_if_exists IN (0, 1)),
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_dependency (
    component_id TEXT NOT NULL,
    depends_on_name TEXT NOT NULL,
    `condition` TEXT NOT NULL CHECK (`condition` IN ('service_started', 'service_healthy', 'service_completed_successfully')),
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, depends_on_name),
    UNIQUE (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_healthcheck (
    component_id TEXT PRIMARY KEY,
    test_mode TEXT CHECK (test_mode IN ('CMD', 'CMD-SHELL')),
    test TEXT NOT NULL DEFAULT '',
    `interval` TEXT,
    timeout TEXT,
    retries BIGINT,
    start_period TEXT,
    start_interval TEXT,
    disabled BIGINT NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_resource (
    component_id TEXT PRIMARY KEY,
    limit_cpus TEXT,
    limit_memory TEXT,
    reservation_cpus TEXT,
    reservation_memory TEXT,
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_tmpfs (
    component_id TEXT NOT NULL,
    target TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    mode TEXT NOT NULL,
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, position),
    UNIQUE (component_id, target),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_ulimit (
    component_id TEXT NOT NULL,
    name TEXT NOT NULL,
    soft BIGINT NOT NULL,
    hard BIGINT NOT NULL,
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, name),
    UNIQUE (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_component_device (
    component_id TEXT NOT NULL,
    driver TEXT NOT NULL,
    device_count TEXT NOT NULL,
    capabilities_json TEXT NOT NULL,
    position BIGINT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (component_id, position),
    FOREIGN KEY (component_id) REFERENCES version_component(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS gateway_config (
    application_id TEXT PRIMARY KEY,
    rest_api_url TEXT NOT NULL,
    rest_api_host_url TEXT NOT NULL,
    rest_ready_timeout_seconds BIGINT NOT NULL DEFAULT 20,
    internal_domain VARCHAR(255) NOT NULL,
    external_domain VARCHAR(255) NOT NULL DEFAULT '',
    default_entrypoint TEXT NOT NULL DEFAULT 'web',
    tls_mode TEXT NOT NULL DEFAULT 'none',
    acme_profile VARCHAR(16) NOT NULL DEFAULT '',
    acme_email VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (application_id) REFERENCES application(id)
);

CREATE TABLE IF NOT EXISTS gateway_acme_profile_version (
    application_id VARCHAR(26) NOT NULL,
    profile VARCHAR(16) NOT NULL CHECK (profile IN ('base', 'http', 'dns', 'http-dns')),
    version_id VARCHAR(26) NOT NULL,
    PRIMARY KEY (application_id, profile),
    UNIQUE (application_id, version_id),
    FOREIGN KEY (application_id) REFERENCES gateway_config(application_id) ON DELETE CASCADE,
    FOREIGN KEY (version_id) REFERENCES version(id)
);
CREATE INDEX idx_gateway_acme_profile_version_version_id ON gateway_acme_profile_version (version_id);

CREATE TABLE IF NOT EXISTS service (
    current_deployment_id VARCHAR(26),
    deployment_directory VARCHAR(2048) NOT NULL DEFAULT '',
    directory_target_revision BIGINT NOT NULL DEFAULT 0,
    runtime_directory VARCHAR(2048) NOT NULL DEFAULT '',
    runtime_target_revision BIGINT NOT NULL DEFAULT 0,
    id TEXT PRIMARY KEY,
    project_id VARCHAR(26) NOT NULL,
    application_id TEXT NOT NULL,
    code TEXT NOT NULL,
    version_id TEXT NOT NULL,
    status TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES project(id),
    FOREIGN KEY (application_id) REFERENCES application(id),
    FOREIGN KEY (version_id) REFERENCES version(id)
);
CREATE UNIQUE INDEX uq_service_project_code ON service(project_id, code);
CREATE INDEX idx_service_project_app ON service(project_id, application_id);
CREATE INDEX idx_service_version_id ON service(version_id);


CREATE TABLE IF NOT EXISTS service_env (
    service_id TEXT NOT NULL,
    env_key TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (service_id, env_key),
    FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS service_component (
    id TEXT PRIMARY KEY,
    service_id TEXT NOT NULL,
    source_version_component_id TEXT NOT NULL,
    component_name TEXT NOT NULL,
    entrypoint_json TEXT,
    command_json TEXT,
    container_user TEXT,
    group_add_json TEXT,
    pull_policy TEXT CHECK (pull_policy IS NULL OR pull_policy IN ('always', 'missing', 'never')),
    restart_policy TEXT CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active')),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (service_id, source_version_component_id),
    UNIQUE (service_id, component_name),
    FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE,
    FOREIGN KEY (source_version_component_id) REFERENCES version_component(id)
);
CREATE INDEX idx_service_component_source_version_component_id ON service_component (source_version_component_id);


CREATE TABLE IF NOT EXISTS service_component_env (
    service_component_id TEXT NOT NULL,
    env_key TEXT NOT NULL,
    value TEXT,
    state TEXT NOT NULL CHECK (state IN ('override', 'deleted')),
    PRIMARY KEY (service_component_id, env_key),
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE,
    CHECK (
        (state = 'override' AND value IS NOT NULL)
        OR (state = 'deleted' AND value IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS service_component_mount (
    id TEXT PRIMARY KEY,
    service_component_id TEXT NOT NULL,
    target VARCHAR(512) NOT NULL,
    source TEXT,
    source_is_host_path BIGINT,
    content TEXT,
    mode TEXT,
    ignore_if_exists BIGINT,
    read_only BIGINT,
    state TEXT NOT NULL CHECK (state IN ('override', 'deleted')),
    UNIQUE (service_component_id, target),
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE
);


CREATE TABLE IF NOT EXISTS service_component_resource (
    service_component_id TEXT PRIMARY KEY,
    limit_cpus TEXT,
    limit_memory TEXT,
    reservation_cpus TEXT,
    reservation_memory TEXT,
    state TEXT NOT NULL CHECK (state IN ('override', 'deleted')),
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE,
    CHECK (
        (state = 'deleted' AND limit_cpus IS NULL AND limit_memory IS NULL AND reservation_cpus IS NULL AND reservation_memory IS NULL)
        OR (state = 'override' AND (limit_cpus IS NOT NULL OR limit_memory IS NOT NULL OR reservation_cpus IS NOT NULL OR reservation_memory IS NOT NULL))
    )
);

CREATE TABLE IF NOT EXISTS service_component_endpoint (
    id TEXT PRIMARY KEY,
    service_component_id TEXT NOT NULL,
    protocol TEXT NOT NULL,
    container_port BIGINT NOT NULL CHECK (container_port BETWEEN 1 AND 65535),
    mode TEXT CHECK (mode IS NULL OR mode IN ('internal', 'local', 'host', 'gateway')),
    bind_address TEXT,
    listen_port BIGINT CHECK (listen_port IS NULL OR listen_port BETWEEN 1 AND 65535),
    entrypoint TEXT,
    path_prefix TEXT,
    state TEXT NOT NULL CHECK (state IN ('override', 'deleted')),
    UNIQUE (service_component_id, protocol, container_port),
    FOREIGN KEY (service_component_id) REFERENCES service_component(id) ON DELETE CASCADE,
    CHECK (
        (state = 'deleted' AND mode IS NULL AND bind_address IS NULL AND listen_port IS NULL AND entrypoint IS NULL AND path_prefix IS NULL)
        OR (state = 'override' AND (mode IS NOT NULL OR bind_address IS NOT NULL OR listen_port IS NOT NULL OR entrypoint IS NOT NULL OR path_prefix IS NOT NULL))
    )
);


CREATE TABLE IF NOT EXISTS deployment (
    working_directory VARCHAR(2048),
    id TEXT PRIMARY KEY,
    application_id TEXT,
    application_name TEXT NOT NULL,
    operation_type TEXT NOT NULL,
    trigger_type TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME,
    duration_ms BIGINT,
    log_text TEXT,
    error_message TEXT,
    is_rollback BIGINT NOT NULL,
    rollback_from_deployment_id TEXT,
    project_id TEXT REFERENCES project(id),
    version_id TEXT,
    service_id TEXT,
    environment_id TEXT,
    environment_target_type TEXT,
    environment_target_revision BIGINT,
    environment_access_id VARCHAR(26),
    environment_access_revision BIGINT,
    ssh_credential_id TEXT,
    ssh_credential_revision BIGINT,
    gateway_application_id TEXT,
    options_json TEXT,
    effective_plan_hash TEXT,
    command_text TEXT NOT NULL DEFAULT '',
    FOREIGN KEY (rollback_from_deployment_id) REFERENCES deployment(id)
);
CREATE INDEX idx_deployment_rollback_from_deployment_id ON deployment (rollback_from_deployment_id);
CREATE INDEX idx_deployment_service_id_id ON deployment(service_id, id);


CREATE TABLE IF NOT EXISTS route (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL DEFAULT 'http' CHECK (protocol IN ('http', 'tcp')),
    domain TEXT NOT NULL,
    path_prefix TEXT NOT NULL,
    target_url TEXT NOT NULL,
    listen_port BIGINT CHECK (listen_port IS NULL OR listen_port BETWEEN 1 AND 65535),
    service_id TEXT,
    component_name TEXT,
    endpoint_protocol TEXT,
    endpoint_container_port BIGINT CHECK (endpoint_container_port IS NULL OR endpoint_container_port BETWEEN 1 AND 65535),
    enabled BIGINT NOT NULL,
    https_enabled BIGINT NOT NULL DEFAULT 0,
    cert_pem TEXT,
    cert_key TEXT,
    cert_type TEXT NOT NULL,
    acme_challenge VARCHAR(16) NOT NULL DEFAULT 'http' CHECK (acme_challenge IN ('http', 'dns')),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    project_id TEXT REFERENCES project(id),
    synced_config_hash VARCHAR(64) NOT NULL DEFAULT '',
    synced_at DATETIME NULL,
    strip_prefix BOOLEAN NOT NULL DEFAULT 0,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1)
);
CREATE INDEX idx_route_service_id ON route(service_id);

CREATE TABLE IF NOT EXISTS deployment_dialogue_conversation (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    created_by_user_id TEXT NOT NULL,
    title TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS deployment_dialogue_message (
    id TEXT PRIMARY KEY,
    conversation_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    tool_calls_json LONGTEXT NULL,
    FOREIGN KEY (conversation_id) REFERENCES deployment_dialogue_conversation(id) ON DELETE CASCADE
);

CREATE INDEX idx_deployment_dialogue_conversation_project_updated
    ON deployment_dialogue_conversation(project_id, updated_at DESC, id DESC);
CREATE INDEX idx_deployment_dialogue_message_conversation_created
    ON deployment_dialogue_message(conversation_id, created_at, id);
CREATE TABLE IF NOT EXISTS environment (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL UNIQUE REFERENCES project(id),
    code TEXT NOT NULL UNIQUE,
    platform VARCHAR(16) NOT NULL,
    workspace_root TEXT,
    target_revision BIGINT NOT NULL,
    gateway_application_id TEXT UNIQUE REFERENCES application(id),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_environment_platform CHECK (platform IN ('linux', 'windows')),
    CONSTRAINT chk_environment_revision CHECK (target_revision >= 1)
);
CREATE TABLE IF NOT EXISTS environment_access (
    id VARCHAR(26) PRIMARY KEY,
    environment_id VARCHAR(26) NOT NULL,
    name VARCHAR(100) NOT NULL,
    target_type VARCHAR(16) NOT NULL,
    local_slot INT NULL,
    local_node_id VARCHAR(128) NULL,
    host VARCHAR(255) NULL,
    port BIGINT NULL,
    username VARCHAR(255) NULL,
    host_key_fingerprint VARCHAR(255) NULL,
    host_identity_policy VARCHAR(32) NOT NULL DEFAULT 'negotiated',
    revision BIGINT NOT NULL DEFAULT 1,
    last_probe_revision BIGINT NULL,
    last_probe_status VARCHAR(32) NULL,
    last_probe_at DATETIME NULL,
    last_probe_diagnostic TEXT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_environment_access_environment (environment_id),
    CONSTRAINT fk_environment_access_environment FOREIGN KEY (environment_id) REFERENCES environment(id) ON DELETE RESTRICT,
    CONSTRAINT uq_environment_access_env_name UNIQUE (environment_id, name),
    CONSTRAINT uq_environment_access_env_local_slot UNIQUE (environment_id, local_slot),
    CONSTRAINT chk_environment_access_target_type CHECK (target_type IN ('local', 'ssh')),
    CONSTRAINT chk_environment_access_port CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    CONSTRAINT chk_environment_access_host_identity_policy CHECK (host_identity_policy IN ('negotiated', 'stable')),
    CONSTRAINT chk_environment_access_revision CHECK (revision >= 1),
    CONSTRAINT chk_environment_access_local_slot CHECK (
        (target_type = 'local' AND local_slot = 1)
        OR (target_type = 'ssh' AND local_slot IS NULL AND local_node_id IS NULL)
    )
);
CREATE TABLE IF NOT EXISTS environment_credential (
    id TEXT PRIMARY KEY,
    access_id VARCHAR(26) NOT NULL UNIQUE REFERENCES environment_access(id) ON DELETE RESTRICT,
    public_key TEXT NOT NULL,
    encrypted_private_key TEXT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS environment_node_access (
    environment_id VARCHAR(26) NOT NULL,
    node_id VARCHAR(128) NOT NULL,
    access_id VARCHAR(26) NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (environment_id, node_id),
    INDEX idx_environment_node_access_access (access_id),
    CONSTRAINT fk_environment_node_access_environment FOREIGN KEY (environment_id) REFERENCES environment(id) ON DELETE CASCADE,
    CONSTRAINT fk_environment_node_access_access FOREIGN KEY (access_id) REFERENCES environment_access(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS project_dns_zone (
    project_id VARCHAR(26) NOT NULL,
    zone_id VARCHAR(64) NOT NULL,
    zone_name VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (project_id, zone_id),
    CONSTRAINT fk_project_dns_zone_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS project_dns_config (
    project_id VARCHAR(26) PRIMARY KEY,
    provider VARCHAR(32) NOT NULL DEFAULT 'cloudflare',
    api_token TEXT NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_project_dns_config_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);
