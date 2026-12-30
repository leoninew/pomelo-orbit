CREATE TABLE pipeline_stage_template (
    id VARCHAR(26) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    image VARCHAR(512) NOT NULL,
    script LONGTEXT NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    version INT NOT NULL DEFAULT 1,
    artifacts LONGTEXT NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uq_pipeline_stage_template_name (name)
) ENGINE=InnoDB;

CREATE TABLE pipeline_stage_node (
    id VARCHAR(26) PRIMARY KEY,
    pipeline_id VARCHAR(26) NOT NULL,
    source_template_stage_id VARCHAR(26),
    source_template_stage_name VARCHAR(255),
    source_template_stage_version INT,
    source_template_stage_description VARCHAR(1024),
    name VARCHAR(255) NOT NULL,
    image VARCHAR(512) NOT NULL,
    script LONGTEXT NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    artifacts LONGTEXT NOT NULL,
    depends_on LONGTEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_pipeline_stage_node_pipeline FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    CONSTRAINT uq_pipeline_stage_node_pipeline_name UNIQUE (pipeline_id, name)
) ENGINE=InnoDB;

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
    stage_id VARCHAR(26) NOT NULL,
    registry_id VARCHAR(26) NOT NULL,
    PRIMARY KEY (stage_id, registry_id),
    CONSTRAINT fk_pipeline_stage_registry_stage FOREIGN KEY (stage_id) REFERENCES pipeline_stage_node(id) ON DELETE CASCADE,
    CONSTRAINT fk_pipeline_stage_registry_registry FOREIGN KEY (registry_id) REFERENCES artifact_registry(id)
) ENGINE=InnoDB;

INSERT INTO pipeline_stage_registry_new (stage_id, registry_id)
SELECT psr.stage_id, psr.registry_id
FROM pipeline_stage_registry AS psr
WHERE EXISTS (SELECT 1 FROM pipeline_stage_node AS n WHERE n.id = psr.stage_id)
  AND EXISTS (SELECT 1 FROM artifact_registry AS ar WHERE ar.id = psr.registry_id);

DROP TABLE pipeline_stage_registry;
RENAME TABLE pipeline_stage_registry_new TO pipeline_stage_registry;

DROP TABLE pipeline_stage_reference;
DROP TABLE pipeline_stage;
