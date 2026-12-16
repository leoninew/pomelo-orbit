CREATE TABLE IF NOT EXISTS registry_artifact (
    id VARCHAR(26) PRIMARY KEY,
    project_id VARCHAR(26) NOT NULL,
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
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_registry_artifact_project (project_id, id),
    INDEX idx_registry_artifact_registry_project (artifact_registry_id, project_id, id),
    INDEX idx_registry_artifact_run (pipeline_run_id),
    INDEX idx_registry_artifact_repository (repository_id),
    INDEX idx_registry_artifact_pipeline (pipeline_id),
    CONSTRAINT fk_registry_artifact_project FOREIGN KEY (project_id) REFERENCES project(id),
    CONSTRAINT fk_registry_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE SET NULL
) ENGINE=InnoDB;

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
    image_ref VARCHAR(512) NULL,
    local_image_sha256 VARCHAR(128) NULL,
    source_output_id VARCHAR(26) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_pipeline_run_output_run (pipeline_run_id),
    INDEX idx_pipeline_run_output_run_stage (pipeline_run_id, pipeline_stage_id),
    INDEX idx_pipeline_run_output_project (project_id),
    CONSTRAINT fk_pipeline_run_output_project FOREIGN KEY (project_id) REFERENCES project(id),
    CONSTRAINT fk_pipeline_run_output_source FOREIGN KEY (source_output_id) REFERENCES pipeline_run_output(id) ON DELETE SET NULL
) ENGINE=InnoDB;

INSERT INTO registry_artifact (
    id, project_id, artifact_registry_id, artifact_registry_name,
    registry_host, registry_namespace, image_name, tag, image_ref,
    remote_digest, local_image_sha256, name, pipeline_run_id,
    repository_id, repository_name, pipeline_id, pipeline_name,
    pipeline_stage_id, stage_name, source_commit_sha, created_at
)
WITH pushed AS (
    SELECT
        a.id,
        COALESCE(a.project_id, pr.project_id, (SELECT id FROM project ORDER BY id LIMIT 1)) AS project_id,
        a.artifact_registry_id,
        COALESCE(NULLIF(a.artifact_registry_name, ''), ar.name, '') AS artifact_registry_name,
        ar.id AS matched_registry_id,
        COALESCE(ar.host, '') AS matched_host,
        COALESCE(ar.namespace, '') AS matched_namespace,
        COALESCE(a.image_ref, '') AS ref,
        COALESCE(a.local_image_sha256, '') AS local_image_sha256,
        a.name,
        a.pipeline_run_id,
        a.repository_id,
        a.repository_name,
        a.pipeline_id,
        a.pipeline_name,
        a.pipeline_stage_id,
        a.stage_name,
        sa.value AS source_commit_sha,
        a.created_at
    FROM artifact AS a
    LEFT JOIN pipeline_run AS pr ON pr.id = a.pipeline_run_id
    LEFT JOIN artifact_registry AS ar ON ar.id = a.artifact_registry_id
    LEFT JOIN artifact AS sa ON sa.id = a.source_artifact_id AND sa.value_format = 'git_object_id'
    WHERE a.collector = 'docker_image'
      AND (a.artifact_registry_id IS NOT NULL OR a.artifact_registry_name IS NOT NULL)
),
split_host AS (
    SELECT
        pushed.*,
        CASE WHEN LOCATE('/', ref) > 0 THEN SUBSTRING_INDEX(ref, '/', 1) ELSE '' END AS ref_host,
        CASE WHEN LOCATE('/', ref) > 0 THEN SUBSTRING(ref, LOCATE('/', ref) + 1) ELSE ref END AS ref_rest
    FROM pushed
),
split_tag AS (
    SELECT
        split_host.*,
        CASE WHEN LOCATE(':', ref_rest) > 0 THEN SUBSTRING_INDEX(ref_rest, ':', 1) ELSE ref_rest END AS ref_path,
        CASE WHEN LOCATE(':', ref_rest) > 0 THEN SUBSTRING(ref_rest, LOCATE(':', ref_rest) + 1) ELSE '' END AS ref_tag
    FROM split_host
)
SELECT
    id,
    project_id,
    artifact_registry_id,
    artifact_registry_name,
    CASE WHEN matched_registry_id IS NOT NULL THEN matched_host ELSE ref_host END,
    CASE
        WHEN matched_registry_id IS NOT NULL THEN matched_namespace
        WHEN LOCATE('/', ref_path) > 0 THEN LEFT(ref_path, CHAR_LENGTH(ref_path) - CHAR_LENGTH(SUBSTRING_INDEX(ref_path, '/', -1)) - 1)
        ELSE ''
    END,
    COALESCE(
        NULLIF(
            CASE
                WHEN matched_registry_id IS NOT NULL
                    AND matched_namespace <> ''
                    AND LEFT(ref_path, CHAR_LENGTH(matched_namespace) + 1) = CONCAT(matched_namespace, '/')
                    THEN SUBSTRING(ref_path, CHAR_LENGTH(matched_namespace) + 2)
                WHEN matched_registry_id IS NOT NULL
                    AND matched_namespace = ''
                    AND LOWER(matched_host) IN ('docker.io', 'index.docker.io')
                    AND LEFT(ref_path, 8) = 'library/'
                    THEN SUBSTRING(ref_path, 9)
                WHEN matched_registry_id IS NOT NULL THEN ref_path
                WHEN LOCATE('/', ref_path) > 0 THEN SUBSTRING_INDEX(ref_path, '/', -1)
                ELSE ref_path
            END,
            ''
        ),
        name
    ),
    ref_tag,
    ref,
    NULL,
    local_image_sha256,
    name,
    pipeline_run_id,
    repository_id,
    repository_name,
    pipeline_id,
    pipeline_name,
    pipeline_stage_id,
    stage_name,
    source_commit_sha,
    created_at
FROM split_tag;

INSERT INTO pipeline_run_output (
    id, project_id, pipeline_run_id, repository_id, repository_name,
    pipeline_id, pipeline_name, pipeline_stage_id, stage_name, collector,
    name, location, value, value_format, image_ref, local_image_sha256,
    source_output_id, created_at
)
SELECT
    a.id, a.project_id, a.pipeline_run_id, a.repository_id, a.repository_name,
    a.pipeline_id, a.pipeline_name, a.pipeline_stage_id, a.stage_name, a.collector,
    a.name, a.location, a.value, a.value_format, a.image_ref, a.local_image_sha256,
    NULL, a.created_at
FROM artifact AS a
WHERE NOT (
    a.collector = 'docker_image'
    AND (a.artifact_registry_id IS NOT NULL OR a.artifact_registry_name IS NOT NULL)
);

UPDATE pipeline_run_output AS o
INNER JOIN artifact AS a ON a.id = o.id
INNER JOIN pipeline_run_output AS src ON src.id = a.source_artifact_id
SET o.source_output_id = src.id
WHERE a.source_artifact_id IS NOT NULL;

UPDATE version_component
SET artifact_id = NULL
WHERE artifact_id IS NOT NULL
  AND artifact_id NOT IN (SELECT id FROM registry_artifact);

DROP TABLE artifact;
