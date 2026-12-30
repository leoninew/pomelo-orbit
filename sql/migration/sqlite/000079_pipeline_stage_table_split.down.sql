PRAGMA foreign_keys = OFF;

CREATE TABLE pipeline_stage (
    id TEXT PRIMARY KEY,
    project_id TEXT,
    kind TEXT NOT NULL,
    pipeline_id TEXT,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    version INTEGER,
    source_template_stage_id TEXT,
    source_template_stage_name TEXT,
    source_template_stage_version INTEGER,
    source_template_stage_description TEXT,
    artifacts TEXT,
    depends_on TEXT,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    UNIQUE (pipeline_id, name)
);

CREATE INDEX idx_pipeline_stage_project_kind_name ON pipeline_stage(project_id, kind, name);

CREATE TABLE pipeline_stage_reference (
    id TEXT PRIMARY KEY,
    pipeline_id TEXT NOT NULL,
    source_template_stage_id TEXT NOT NULL,
    source_template_stage_name TEXT NOT NULL,
    source_template_stage_version INTEGER NOT NULL,
    source_template_stage_description TEXT NOT NULL,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    artifacts TEXT NOT NULL DEFAULT '[]',
    depends_on TEXT NOT NULL DEFAULT '[]',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    UNIQUE (pipeline_id, name)
);

INSERT INTO pipeline_stage (
    id, project_id, kind, pipeline_id, name, image, script, description,
    version, source_template_stage_id, source_template_stage_name,
    source_template_stage_version, source_template_stage_description,
    artifacts, depends_on, sort_order, created_at, updated_at
)
SELECT
    id, NULL, 'template', NULL, name, image, script, description,
    version, NULL, NULL, NULL, NULL,
    artifacts, NULL, 0, created_at, updated_at
FROM pipeline_stage_template;

INSERT INTO pipeline_stage (
    id, project_id, kind, pipeline_id, name, image, script, description,
    version, source_template_stage_id, source_template_stage_name,
    source_template_stage_version, source_template_stage_description,
    artifacts, depends_on, sort_order, created_at, updated_at
)
SELECT
    n.id, p.project_id, 'application', n.pipeline_id, n.name, n.image, n.script, n.description,
    NULL, n.source_template_stage_id, n.source_template_stage_name,
    n.source_template_stage_version, n.source_template_stage_description,
    n.artifacts, n.depends_on, n.sort_order, n.created_at, n.updated_at
FROM pipeline_stage_node AS n
JOIN pipeline AS p ON p.id = n.pipeline_id
WHERE p.kind = 'application';

INSERT INTO pipeline_stage_reference (
    id, pipeline_id, source_template_stage_id, source_template_stage_name,
    source_template_stage_version, source_template_stage_description,
    name, image, script, description, artifacts, depends_on, sort_order,
    created_at, updated_at
)
SELECT
    n.id, n.pipeline_id,
    COALESCE(n.source_template_stage_id, ''),
    COALESCE(n.source_template_stage_name, ''),
    COALESCE(n.source_template_stage_version, 0),
    COALESCE(n.source_template_stage_description, ''),
    n.name, n.image, n.script, n.description, n.artifacts, n.depends_on, n.sort_order,
    n.created_at, n.updated_at
FROM pipeline_stage_node AS n
JOIN pipeline AS p ON p.id = n.pipeline_id
WHERE p.kind = 'template';

CREATE TABLE pipeline_stage_registry_old (
    stage_id TEXT NOT NULL REFERENCES pipeline_stage(id) ON DELETE CASCADE,
    registry_id TEXT NOT NULL REFERENCES artifact_registry(id),
    PRIMARY KEY (stage_id, registry_id)
);

INSERT INTO pipeline_stage_registry_old (stage_id, registry_id)
SELECT psr.stage_id, psr.registry_id
FROM pipeline_stage_registry AS psr
WHERE EXISTS (SELECT 1 FROM pipeline_stage AS ps WHERE ps.id = psr.stage_id)
  AND EXISTS (SELECT 1 FROM artifact_registry AS ar WHERE ar.id = psr.registry_id);

DROP TABLE pipeline_stage_registry;
ALTER TABLE pipeline_stage_registry_old RENAME TO pipeline_stage_registry;
CREATE INDEX idx_pipeline_stage_registry_target ON pipeline_stage_registry(registry_id);

DROP TABLE pipeline_stage_node;
DROP TABLE pipeline_stage_template;

PRAGMA foreign_keys = ON;
