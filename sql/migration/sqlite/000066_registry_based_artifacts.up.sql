CREATE TABLE IF NOT EXISTS registry_artifact (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project(id),
    artifact_registry_id TEXT REFERENCES artifact_registry(id) ON DELETE SET NULL,
    artifact_registry_name TEXT NOT NULL,
    registry_host TEXT NOT NULL,
    registry_namespace TEXT NOT NULL DEFAULT '',
    image_name TEXT NOT NULL,
    tag TEXT NOT NULL,
    image_ref TEXT NOT NULL,
    remote_digest TEXT,
    local_image_sha256 TEXT NOT NULL,
    name TEXT NOT NULL,
    pipeline_run_id TEXT NOT NULL,
    repository_id TEXT NOT NULL DEFAULT '',
    repository_name TEXT NOT NULL DEFAULT '',
    pipeline_id TEXT NOT NULL DEFAULT '',
    pipeline_name TEXT NOT NULL DEFAULT '',
    pipeline_stage_id TEXT NOT NULL,
    stage_name TEXT NOT NULL,
    source_commit_sha TEXT,
    created_at DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_registry_artifact_project ON registry_artifact(project_id, id);
CREATE INDEX IF NOT EXISTS idx_registry_artifact_registry_project ON registry_artifact(artifact_registry_id, project_id, id);
CREATE INDEX IF NOT EXISTS idx_registry_artifact_run ON registry_artifact(pipeline_run_id);
CREATE INDEX IF NOT EXISTS idx_registry_artifact_repository ON registry_artifact(repository_id);
CREATE INDEX IF NOT EXISTS idx_registry_artifact_pipeline ON registry_artifact(pipeline_id);

CREATE TABLE IF NOT EXISTS pipeline_run_output (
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
    image_ref TEXT,
    local_image_sha256 TEXT,
    source_output_id TEXT REFERENCES pipeline_run_output(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_pipeline_run_output_run ON pipeline_run_output(pipeline_run_id);
CREATE INDEX IF NOT EXISTS idx_pipeline_run_output_run_stage ON pipeline_run_output(pipeline_run_id, pipeline_stage_id);
CREATE INDEX IF NOT EXISTS idx_pipeline_run_output_project ON pipeline_run_output(project_id);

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
        CASE WHEN INSTR(ref, '/') > 0 THEN SUBSTR(ref, 1, INSTR(ref, '/') - 1) ELSE '' END AS ref_host,
        CASE WHEN INSTR(ref, '/') > 0 THEN SUBSTR(ref, INSTR(ref, '/') + 1) ELSE ref END AS ref_rest
    FROM pushed
),
split_tag AS (
    SELECT
        split_host.*,
        CASE WHEN INSTR(ref_rest, ':') > 0 THEN SUBSTR(ref_rest, 1, INSTR(ref_rest, ':') - 1) ELSE ref_rest END AS ref_path,
        CASE WHEN INSTR(ref_rest, ':') > 0 THEN SUBSTR(ref_rest, INSTR(ref_rest, ':') + 1) ELSE '' END AS ref_tag
    FROM split_host
),
split_path AS (
    SELECT
        split_tag.*,
        LENGTH(RTRIM(ref_path, REPLACE(ref_path, '/', ''))) AS last_slash_pos
    FROM split_tag
)
INSERT INTO registry_artifact (
    id, project_id, artifact_registry_id, artifact_registry_name,
    registry_host, registry_namespace, image_name, tag, image_ref,
    remote_digest, local_image_sha256, name, pipeline_run_id,
    repository_id, repository_name, pipeline_id, pipeline_name,
    pipeline_stage_id, stage_name, source_commit_sha, created_at
)
SELECT
    id,
    project_id,
    artifact_registry_id,
    artifact_registry_name,
    CASE WHEN matched_registry_id IS NOT NULL THEN matched_host ELSE ref_host END,
    CASE
        WHEN matched_registry_id IS NOT NULL THEN matched_namespace
        WHEN last_slash_pos > 0 THEN SUBSTR(ref_path, 1, last_slash_pos - 1)
        ELSE ''
    END,
    COALESCE(
        NULLIF(
            CASE
                WHEN matched_registry_id IS NOT NULL
                    AND matched_namespace <> ''
                    AND SUBSTR(ref_path, 1, LENGTH(matched_namespace) + 1) = matched_namespace || '/'
                    THEN SUBSTR(ref_path, LENGTH(matched_namespace) + 2)
                WHEN matched_registry_id IS NOT NULL
                    AND matched_namespace = ''
                    AND LOWER(matched_host) IN ('docker.io', 'index.docker.io')
                    AND SUBSTR(ref_path, 1, 8) = 'library/'
                    THEN SUBSTR(ref_path, 9)
                WHEN matched_registry_id IS NOT NULL THEN ref_path
                WHEN last_slash_pos > 0 THEN SUBSTR(ref_path, last_slash_pos + 1)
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
FROM split_path;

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

UPDATE pipeline_run_output
SET source_output_id = (
    SELECT a.source_artifact_id
    FROM artifact AS a
    WHERE a.id = pipeline_run_output.id
      AND a.source_artifact_id IN (SELECT id FROM pipeline_run_output)
)
WHERE id IN (
    SELECT a.id
    FROM artifact AS a
    WHERE a.source_artifact_id IS NOT NULL
      AND a.source_artifact_id IN (SELECT id FROM pipeline_run_output)
);

UPDATE version_component
SET artifact_id = NULL
WHERE artifact_id IS NOT NULL
  AND artifact_id NOT IN (SELECT id FROM registry_artifact);

DROP TABLE artifact;
