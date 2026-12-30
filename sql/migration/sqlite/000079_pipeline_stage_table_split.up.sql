PRAGMA foreign_keys = OFF;

CREATE TABLE pipeline_stage_template (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    artifacts TEXT NOT NULL DEFAULT '[]',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE pipeline_stage_node (
    id TEXT PRIMARY KEY,
    pipeline_id TEXT NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
    source_template_stage_id TEXT,
    source_template_stage_name TEXT,
    source_template_stage_version INTEGER,
    source_template_stage_description TEXT,
    name TEXT NOT NULL,
    image TEXT NOT NULL,
    script TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    artifacts TEXT NOT NULL DEFAULT '[]',
    depends_on TEXT NOT NULL DEFAULT '[]',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (pipeline_id, name)
);

CREATE INDEX idx_pipeline_stage_node_pipeline_sort ON pipeline_stage_node(pipeline_id, sort_order, id);
CREATE INDEX idx_pipeline_stage_node_source_template ON pipeline_stage_node(source_template_stage_id);

INSERT INTO pipeline_stage_template (
    id, name, image, script, description, version, artifacts, created_at, updated_at
)
SELECT
    id, name, image, script, description,
    COALESCE(version, 1),
    COALESCE(artifacts, '[]'),
    created_at, updated_at
FROM pipeline_stage
WHERE kind = 'template';

INSERT INTO pipeline_stage_node (
    id, pipeline_id, source_template_stage_id, source_template_stage_name,
    source_template_stage_version, source_template_stage_description,
    name, image, script, description, artifacts, depends_on, sort_order,
    created_at, updated_at
)
SELECT
    ps.id, ps.pipeline_id, ps.source_template_stage_id, ps.source_template_stage_name,
    ps.source_template_stage_version, ps.source_template_stage_description,
    ps.name, ps.image, ps.script, ps.description,
    COALESCE(ps.artifacts, '[]'),
    COALESCE(ps.depends_on, '[]'),
    ps.sort_order, ps.created_at, ps.updated_at
FROM pipeline_stage AS ps
WHERE ps.kind = 'application'
  AND ps.pipeline_id IS NOT NULL
  AND EXISTS (SELECT 1 FROM pipeline AS p WHERE p.id = ps.pipeline_id);

INSERT INTO pipeline_stage_node (
    id, pipeline_id, source_template_stage_id, source_template_stage_name,
    source_template_stage_version, source_template_stage_description,
    name, image, script, description, artifacts, depends_on, sort_order,
    created_at, updated_at
)
SELECT
    psr.id, psr.pipeline_id, psr.source_template_stage_id, psr.source_template_stage_name,
    psr.source_template_stage_version, psr.source_template_stage_description,
    psr.name, psr.image, psr.script, psr.description,
    COALESCE(psr.artifacts, '[]'),
    COALESCE(psr.depends_on, '[]'),
    psr.sort_order, psr.created_at, psr.updated_at
FROM pipeline_stage_reference AS psr
WHERE EXISTS (SELECT 1 FROM pipeline AS p WHERE p.id = psr.pipeline_id);

CREATE TABLE pipeline_stage_registry_new (
    stage_id TEXT NOT NULL REFERENCES pipeline_stage_node(id) ON DELETE CASCADE,
    registry_id TEXT NOT NULL REFERENCES artifact_registry(id),
    PRIMARY KEY (stage_id, registry_id)
);

INSERT INTO pipeline_stage_registry_new (stage_id, registry_id)
SELECT psr.stage_id, psr.registry_id
FROM pipeline_stage_registry AS psr
WHERE EXISTS (SELECT 1 FROM pipeline_stage_node AS n WHERE n.id = psr.stage_id)
  AND EXISTS (SELECT 1 FROM artifact_registry AS ar WHERE ar.id = psr.registry_id);

DROP TABLE pipeline_stage_registry;
ALTER TABLE pipeline_stage_registry_new RENAME TO pipeline_stage_registry;
CREATE INDEX idx_pipeline_stage_registry_target ON pipeline_stage_registry(registry_id);

DROP TABLE pipeline_stage_reference;
DROP TABLE pipeline_stage;

PRAGMA foreign_keys = ON;
