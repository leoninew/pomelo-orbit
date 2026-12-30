CREATE TABLE pipeline_stage (
    id VARCHAR(26) PRIMARY KEY,
    project_id VARCHAR(26),
    kind VARCHAR(16) NOT NULL,
    pipeline_id VARCHAR(26),
    name VARCHAR(255) NOT NULL,
    image VARCHAR(512) NOT NULL,
    script LONGTEXT NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    version INT,
    source_template_stage_id VARCHAR(26),
    source_template_stage_name VARCHAR(255),
    source_template_stage_version INT,
    source_template_stage_description VARCHAR(1024),
    artifacts LONGTEXT,
    depends_on LONGTEXT,
    sort_order INT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_pipeline_stage_pipeline FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    CONSTRAINT uq_pipeline_stage_pipeline_name UNIQUE (pipeline_id, name)
) ENGINE=InnoDB;

CREATE INDEX idx_pipeline_stage_project_kind_name ON pipeline_stage(project_id, kind, name);

CREATE TABLE pipeline_stage_reference (
    id VARCHAR(26) PRIMARY KEY,
    pipeline_id VARCHAR(26) NOT NULL,
    source_template_stage_id VARCHAR(26) NOT NULL,
    source_template_stage_name VARCHAR(255) NOT NULL,
    source_template_stage_version INT NOT NULL,
    source_template_stage_description VARCHAR(1024) NOT NULL,
    name VARCHAR(255) NOT NULL,
    image VARCHAR(512) NOT NULL,
    script LONGTEXT NOT NULL,
    description VARCHAR(1024) NOT NULL DEFAULT '',
    artifacts LONGTEXT NOT NULL,
    depends_on LONGTEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    CONSTRAINT fk_pipeline_stage_reference_pipeline FOREIGN KEY (pipeline_id) REFERENCES pipeline(id) ON DELETE CASCADE,
    CONSTRAINT uq_pipeline_stage_reference_name UNIQUE (pipeline_id, name)
) ENGINE=InnoDB;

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
    stage_id VARCHAR(26) NOT NULL,
    registry_id VARCHAR(26) NOT NULL,
    PRIMARY KEY (stage_id, registry_id),
    FOREIGN KEY (stage_id) REFERENCES pipeline_stage(id) ON DELETE CASCADE,
    FOREIGN KEY (registry_id) REFERENCES artifact_registry(id)
) ENGINE=InnoDB;

INSERT INTO pipeline_stage_registry_old (stage_id, registry_id)
SELECT psr.stage_id, psr.registry_id
FROM pipeline_stage_registry AS psr
WHERE EXISTS (SELECT 1 FROM pipeline_stage AS ps WHERE ps.id = psr.stage_id)
  AND EXISTS (SELECT 1 FROM artifact_registry AS ar WHERE ar.id = psr.registry_id);

DROP TABLE pipeline_stage_registry;
RENAME TABLE pipeline_stage_registry_old TO pipeline_stage_registry;

DROP TABLE pipeline_stage_node;
DROP TABLE pipeline_stage_template;
