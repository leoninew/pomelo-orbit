#!/usr/bin/env python3
# /// script
# requires-python = ">=3.12"
# dependencies = ["cryptography"]
# ///
"""Reconcile Orbit projects and global CI data between two PostgreSQL databases through dbtalk."""

from __future__ import annotations

import argparse
from collections import Counter
import copy
import hashlib
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile
from datetime import datetime, timezone
from urllib.parse import urlparse


PLAN_FORMAT = 3
SIDES = ('left', 'right')
EXCLUDED = {'user', 'user_role', 'role', 'role_permission', 'permission', 'login_history', 'mcp_access_token', 'schema_migrations'}
GLOBAL_TABLES = {'repository', 'repository_credential', 'artifact_registry'}
GLOBAL_UNIQUE_COLUMNS = (
    ('repository_credential', 'name'),
    ('artifact_registry', 'name'),
    ('repository', 'code'),
)
PRESERVE_SIDE_TABLES = {'environment', 'environment_access', 'environment_node_access', 'environment_credential'}
HISTORICAL_STAGE_REF_TABLES = {'pipeline_snapshot', 'pipeline_stage_run', 'pipeline_run_archive', 'registry_artifact', 'pipeline_run_output'}
NATURAL_KEYS = [
    ('project', ('code',)),
    ('environment', ('project_id',)),
    ('repository_credential', ('name',)),
    ('artifact_registry', ('name',)),
    ('repository', ('code',)),
    ('application', ('project_id', 'code')),
    ('version', ('application_id', 'label')),
    ('service', ('project_id', 'code')),
    ('version_component', ('version_id', 'name')),
    ('service_component', ('service_id', 'component_name')),
    ('service_component_mount', ('service_component_id', 'target')),
    ('service_component_endpoint', ('service_component_id', 'protocol', 'container_port')),
    ('route', ('project_id', 'protocol', 'domain', 'path_prefix', 'listen_port')),
    ('pipeline', ('project_id', 'kind', 'name')),
    ('pipeline_stage', ('project_id', 'kind', 'pipeline_id', 'name')),
    ('pipeline_stage_reference', ('pipeline_id', 'name')),
    ('pipeline_snapshot', ('pipeline_id', 'pipeline_version')),
    ('pipeline_stage_run', ('pipeline_run_id', 'stage_id')),
]
REFERENCES = {
    'project_id': 'project',
    'application_id': 'application',
    'gateway_application_id': 'application',
    'environment_id': 'environment',
    'access_id': 'environment_access',
    'environment_access_id': 'environment_access',
    'ssh_credential_id': 'environment_credential',
    'service_id': 'service',
    'version_id': 'version',
    'source_version_id': 'version',
    'generated_version_id': 'version',
    'fixed_version_id': 'version',
    'created_from_version_id': 'version',
    'component_id': 'version_component',
    'source_version_component_id': 'version_component',
    'service_component_id': 'service_component',
    'pipeline_id': 'pipeline',
    'source_pipeline_id': 'pipeline',
    'pipeline_run_id': 'pipeline_run',
    'retry_of': 'pipeline_run',
    'snapshot_id': 'pipeline_snapshot',
    'stage_id': 'pipeline_stage',
    'pipeline_stage_id': 'pipeline_stage',
    'source_template_stage_id': 'pipeline_stage',
    'repository_id': 'repository',
    'git_credential_id': 'repository_credential',
    'credential_id': 'repository_credential',
    'registry_id': 'artifact_registry',
    'artifact_registry_id': 'artifact_registry',
    'artifact_id': 'registry_artifact',
    'source_output_id': 'pipeline_run_output',
    'current_deployment_id': 'deployment',
    'rollback_from_deployment_id': 'deployment',
    'conversation_id': 'deployment_dialogue_conversation',
    'user_id': 'user',
    'created_by_user_id': 'user',
}


class MergeError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise MergeError(message)


def encode(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(',', ':'))


def fingerprint(value):
    return hashlib.sha256(encode(value).encode('utf-8')).hexdigest()


def table_hashes(tables):
    return {table: fingerprint(sorted(rows, key=encode)) for table, rows in tables.items()}


def write_report(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary = tempfile.mkstemp(prefix=path.name + '.', dir=path.parent)
    try:
        with os.fdopen(descriptor, 'w', encoding='utf-8') as stream:
            json.dump(value, stream, ensure_ascii=False, indent=2)
            stream.write('\n')
        Path(temporary).replace(path)
    finally:
        Path(temporary).unlink(missing_ok=True)


def quote(value):
    return "'" + value.replace("'", "''") + "'"


def ident(value):
    require(re.fullmatch(r'[a-z_][a-z_0-9]*', value), 'Unsupported SQL identifier')
    return '"' + value + '"'


def timestamp(value):
    if not value:
        return datetime.min.replace(tzinfo=timezone.utc)
    parsed = datetime.fromisoformat(value)
    return parsed if parsed.tzinfo else parsed.replace(tzinfo=timezone.utc)


def latest(row):
    return timestamp(row.get('updated_at') or row.get('finished_at') or row.get('started_at') or row.get('created_at'))


def is_global_row(table, row):
    if table == 'artifact_registry':
        return True
    if table in ('repository', 'repository_credential', 'pipeline', 'pipeline_stage'):
        return row.get('project_id') is None
    return False


ENV_KEY_NAME = 'POMELO_ORBIT_JWT__SECRET_KEY'
DUMMY_MIGRATE_FERNET_KEY = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA='
IDENTITY_SQL = (
    'SELECT current_database() AS database_name,'
    'inet_server_addr()::text AS server_address,'
    'inet_server_port() AS server_port,'
    'pg_postmaster_start_time() AS server_started_at,'
    '(SELECT system_identifier FROM pg_control_system())::text AS system_identifier'
)
PREFLIGHT_CORE_COUNT_TABLES = (
    'project',
    'environment',
    'environment_credential',
    'repository',
    'repository_credential',
    'artifact_registry',
    'pipeline',
    'pipeline_run',
)
PREFLIGHT_COUNT_TABLES = (
    'project',
    'environment',
    'environment_access',
    'environment_node_access',
    'environment_credential',
    'repository',
    'repository_credential',
    'artifact_registry',
    'pipeline',
    'pipeline_run',
    'registry_artifact',
    'pipeline_run_output',
)


def log_step(message):
    print(message, file=sys.stderr, flush=True)


def parse_dotenv(path):
    values = {}
    path = Path(path)
    if not path.is_file():
        return values
    for raw_line in path.read_text(encoding='utf-8').splitlines():
        line = raw_line.strip()
        if not line or line.startswith('#') or '=' not in line:
            continue
        key, value = line.split('=', 1)
        key = key.strip()
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in ('"', "'"):
            value = value[1:-1]
        values[key] = value
    return values


def resolve_dsn_raw(dsn_env, cwd):
    require(re.fullmatch(r'DBTALK_DSN_[A-Z0-9_]+', dsn_env), 'Use an existing DBTALK_DSN_* variable name')
    if dsn_env in os.environ:
        raw = os.environ.get(dsn_env, '').strip()
        require(raw, f'{dsn_env}: process variable is empty')
        return raw, 'process_env'
    dotenv_path = Path(cwd).resolve() / '.env'
    values = parse_dotenv(dotenv_path)
    raw = values.get(dsn_env, '').strip()
    require(raw, f'{dsn_env}: not found in process environment or {dotenv_path}')
    return raw, '.env'


def sanitize_dsn(raw):
    parsed = urlparse(raw)
    return {
        'scheme': parsed.scheme,
        'host': parsed.hostname or '',
        'port': parsed.port or 5432,
        'database': parsed.path.lstrip('/'),
    }


def probe_tcp(host, port, timeout=5.0):
    if not host:
        return 'invalid_host'
    try:
        with socket.create_connection((host, port), timeout=timeout):
            return 'ok'
    except TimeoutError:
        return 'timeout'
    except ConnectionRefusedError:
        return 'refused'
    except socket.gaierror:
        return 'dns_error'
    except OSError:
        return 'unreachable'


def repo_latest_migration(cwd):
    migrations_dir = Path(cwd).resolve() / 'sql' / 'migration' / 'postgres'
    if not migrations_dir.is_dir():
        return None
    versions = []
    for path in migrations_dir.glob('*.up.sql'):
        match = re.match(r'^0*([0-9]+)_', path.name)
        if match:
            versions.append(int(match.group(1)))
    return max(versions) if versions else None


def resolve_key_sources(args):
    sources = {}
    shared_env = getattr(args, 'key_env', None)
    shared_file = getattr(args, 'key_env_file', None)
    require(not (shared_env and shared_file), 'Use either --key-env or --key-env-file, not both')
    for side in SIDES:
        side_env = getattr(args, f'{side}_key_env', None)
        side_file = getattr(args, f'{side}_key_env_file', None)
        require(not (side_env and side_file), f'{side}: use either --{side}-key-env or --{side}-key-env-file, not both')
        if side_env:
            sources[side] = {'kind': 'env', 'value': side_env}
        elif side_file:
            sources[side] = {'kind': 'file', 'value': str(Path(side_file))}
        elif shared_env:
            sources[side] = {'kind': 'env', 'value': shared_env}
        elif shared_file:
            sources[side] = {'kind': 'file', 'value': str(Path(shared_file))}
        else:
            sources[side] = None
    return sources


def read_key_material(side, source):
    if source is None:
        return None
    if isinstance(source, str):
        source = {'kind': 'env', 'value': source}
    if source['kind'] == 'env':
        raw = os.environ.get(source['value'])
        require(raw, f'{side}: process key variable {source["value"]} is unset or empty')
        return raw
    path = Path(source['value'])
    require(path.is_file(), f'{side}: key env file not found: {path}')
    values = parse_dotenv(path)
    raw = values.get(ENV_KEY_NAME, '').strip()
    require(raw, f'{side}: {ENV_KEY_NAME} is unset or empty in {path}')
    return raw


def load_codecs(key_sources, data, required=True):
    has_encrypted = any(
        row.get('encrypted_data')
        for tables in data.values()
        for row in tables.get('repository_credential', [])
    )
    if not has_encrypted:
        return {}
    if not all(key_sources.values()):
        if not required:
            return {}
        raise MergeError(
            'Encrypted repository credentials require Fernet keys '
            '(--key-env-file, --left-key-env-file/--right-key-env-file, or --left-key-env/--right-key-env)'
        )
    try:
        from cryptography.fernet import Fernet
    except ImportError:
        raise MergeError('Install cryptography (or run with `uv run scripts/merge_orbit_databases.py ...`)') from None
    codecs = {}
    for side in SIDES:
        raw = read_key_material(side, key_sources[side])
        try:
            codecs[side] = Fernet(raw.encode('utf-8'))
        except Exception:
            raise MergeError(f'{side}: invalid Fernet key') from None
    return codecs


def decrypt_secret(codecs, side, token):
    if not token:
        return ''
    require(side in codecs, f'{side}: missing Fernet key for credential decryption')
    try:
        return codecs[side].decrypt(token.encode('utf-8')).decode('utf-8')
    except Exception:
        raise MergeError(f'{side}: repository_credential cannot be decrypted with {side} key') from None


def try_decrypt_secret(codecs, side, token):
    if not token or side not in codecs:
        return None
    try:
        return codecs[side].decrypt(token.encode('utf-8')).decode('utf-8')
    except Exception:
        return None


def comparable_row(side, row, table, codecs=None):
    if table != 'repository_credential' or not codecs or not row.get('encrypted_data'):
        return row
    copied = copy.deepcopy(row)
    copied['encrypted_data'] = fingerprint(decrypt_secret(codecs, side, row['encrypted_data']))
    return copied


def logical_table_hashes(tables, side, codecs):
    if not codecs or not tables.get('repository_credential'):
        return table_hashes(tables)
    normalized = copy.deepcopy(tables)
    normalized['repository_credential'] = [
        comparable_row(side, row, 'repository_credential', codecs)
        for row in normalized['repository_credential']
    ]
    return table_hashes(normalized)


def choose(entries, table, key, codecs=None):
    ordered = sorted(entries, key=lambda entry: latest(entry[1]), reverse=True)
    side, winner = ordered[0]
    winner_comparable = comparable_row(side, winner, table, codecs)
    for other_side, row in ordered[1:]:
        row_comparable = comparable_row(other_side, row, table, codecs)
        if latest(row) == latest(winner) and row_comparable != winner_comparable:
            fields = sorted(field for field in row_comparable if row_comparable[field] != winner_comparable.get(field))
            raise MergeError(f'Equal-time conflict: {table} key={encode(key)} fields={fields}; no source chosen')
    return side, copy.deepcopy(winner)


def classify_dbtalk_failure(output):
    lower = output.lower()
    if 'password authentication failed' in lower or 'authentication failed' in lower:
        return 'auth_failed'
    if 'connectiontimeout' in lower or 'timeout expired' in lower or 'timed out' in lower:
        return 'connection_timeout'
    if 'connection refused' in lower:
        return 'connection_refused'
    if 'does not exist' in lower:
        return 'database_or_role_missing'
    if 'ssl is not enabled' in lower:
        return 'ssl_not_enabled'
    return 'query_or_exec_error'


def query_union(database, parts, max_chars=12000):
    rows, chunk, size = [], [], 0
    for part in parts:
        separator = 11 if chunk else 0
        if chunk and size + separator + len(part) > max_chars:
            rows.extend(database.query(' UNION ALL '.join(chunk)))
            chunk, size = [], 0
        chunk.append(part)
        size += (11 if len(chunk) > 1 else 0) + len(part)
    if chunk:
        rows.extend(database.query(' UNION ALL '.join(chunk)))
    return rows


class Database:
    def __init__(self, side, dsn_env, cwd):
        require(re.fullmatch(r'DBTALK_DSN_[A-Z0-9_]+', dsn_env), 'Use an existing DBTALK_DSN_* variable name')
        self.side, self.dsn_env, self.cwd = side, dsn_env, Path(cwd).resolve()

    def call(self, operation, arguments):
        command = ['dbtalk', operation, '--dsn-env', self.dsn_env, '--connect-timeout', '12', '--timeout', '120', *arguments]
        try:
            result = subprocess.run(command, cwd=self.cwd, capture_output=True, encoding='utf-8', errors='replace', timeout=150)
        except subprocess.TimeoutExpired:
            raise MergeError(f'{self.side}: dbtalk {operation} timed out') from None
        except OSError as exc:
            raise MergeError(f'{self.side}: dbtalk {operation} os error ({exc.errno})') from None
        if result.returncode:
            combined = result.stdout + '\n' + result.stderr
            safe = re.findall(r'(?:Concurrent modification|Outside reference|Outside change|Result mismatch|Primary key collision): [a-z_]+', combined)
            reason = classify_dbtalk_failure(combined)
            detail = f'{reason}; {safe}' if safe else reason
            raise MergeError(f'{self.side}: dbtalk {operation} failed ({detail}); raw output suppressed')
        return result.stdout

    def query(self, sql):
        return json.loads(self.call('query', ['--sql', sql.replace('%', '%%'), '--format', 'json']))['rows']

    def identity(self):
        return self.query(IDENTITY_SQL)[0]

    def backup(self, output_path, database_name):
        output_path = Path(output_path)
        output_path.parent.mkdir(parents=True, exist_ok=True)
        command = ['dbtalk', 'postgres', 'dump', '--dsn-env', self.dsn_env, '--database', database_name, '--output', str(output_path)]
        try:
            result = subprocess.run(command, cwd=self.cwd, capture_output=True, encoding='utf-8', errors='replace', timeout=300)
        except subprocess.TimeoutExpired:
            raise MergeError(f'{self.side}: dbtalk postgres dump timed out') from None
        except OSError as exc:
            raise MergeError(f'{self.side}: dbtalk postgres dump os error ({exc.errno})') from None
        if result.returncode or not output_path.is_file() or output_path.stat().st_size == 0:
            reason = classify_dbtalk_failure(result.stdout + '\n' + result.stderr)
            raise MergeError(f'{self.side}: dbtalk postgres dump failed ({reason}); raw output suppressed')
        return {'path': str(output_path), 'bytes': output_path.stat().st_size}

    def execute(self, sql):
        descriptor, temporary = tempfile.mkstemp(prefix='orbit-merge-', suffix='.sql')
        try:
            with os.fdopen(descriptor, 'w', encoding='utf-8') as stream:
                stream.write(sql.replace('%', '%%'))
            self.call('exec', ['--file', temporary])
        finally:
            Path(temporary).unlink(missing_ok=True)

    def migration_state(self):
        rows = self.query('SELECT version,dirty FROM public.schema_migrations ORDER BY version')
        require(rows, f'{self.side}: schema_migrations is empty')
        require(not any(row['dirty'] for row in rows), f'{self.side}: schema_migrations is dirty; finish migrations first')
        return rows

    def metadata(self):
        columns = self.query("SELECT table_name,column_name,data_type,udt_name,is_nullable,column_default,is_generated,is_identity FROM information_schema.columns WHERE table_schema='public' ORDER BY table_name,ordinal_position")
        constraints = self.query("SELECT source.relname AS table_name,constraint_record.contype AS kind,pg_get_constraintdef(constraint_record.oid) AS definition,target.relname AS target,ARRAY(SELECT attribute.attname FROM unnest(constraint_record.conkey) WITH ORDINALITY key_column(attnum,ordinality) JOIN pg_attribute attribute ON attribute.attrelid=constraint_record.conrelid AND attribute.attnum=key_column.attnum ORDER BY key_column.ordinality) AS columns FROM pg_constraint constraint_record JOIN pg_class source ON source.oid=constraint_record.conrelid JOIN pg_namespace namespace ON namespace.oid=source.relnamespace LEFT JOIN pg_class target ON target.oid=constraint_record.confrelid WHERE namespace.nspname='public' ORDER BY source.relname,constraint_record.contype,pg_get_constraintdef(constraint_record.oid)")
        triggers = self.query("SELECT source.relname AS table_name FROM pg_trigger trigger_record JOIN pg_class source ON source.oid=trigger_record.tgrelid JOIN pg_namespace namespace ON namespace.oid=source.relnamespace WHERE namespace.nspname='public' AND NOT trigger_record.tgisinternal")
        require(not triggers, 'Custom database triggers require a separate review')
        return {'columns': columns, 'constraints': constraints}

    def snapshot(self, conditions):
        digest = "md5(coalesce(jsonb_agg(to_jsonb(entry) ORDER BY to_jsonb(entry)::text),'[]'::jsonb)::text)"
        parts = [
            f"SELECT '{table}' AS table_name,coalesce(jsonb_agg(to_jsonb(entry) ORDER BY to_jsonb(entry)::text),'[]'::jsonb) AS rows,{digest} AS digest FROM public.{ident(table)} entry WHERE {condition}"
            for table, condition in sorted(conditions.items())
        ]
        rows = query_union(self, parts)
        return {row['table_name']: row['rows'] for row in rows}, {row['table_name']: row['digest'] for row in rows}


def primary_keys(metadata):
    keys = {row['table_name']: row['columns'] for row in metadata['constraints'] if row['kind'] == 'p'}
    tables = {row['table_name'] for row in metadata['columns']} - EXCLUDED
    require(tables <= keys.keys(), 'Every business table needs a primary key')
    require(all(row['is_generated'] == 'NEVER' and row['is_identity'] == 'NO' for row in metadata['columns'] if row['table_name'] in tables), 'Generated/identity columns are unsupported')
    return keys


def select_projects(projects, field, selector):
    if field == 'all':
        return {row['id'] for side in SIDES for row in projects[side]}
    require(field in ('name', 'code'), 'Select all projects or one project by exact name or code')
    matches = [(side, row) for side in SIDES for row in projects[side] if row[field] == selector]
    require(matches, f'Project {field} did not match either database')
    require(all(sum(side == candidate for side, row in matches) <= 1 for candidate in SIDES), f'Project {field} is ambiguous')
    ids = {row['id'] for side, row in matches}
    codes = {row['code'] for side, row in matches}
    while True:
        expanded = [(side, row) for side in SIDES for row in projects[side] if row['id'] in ids or row['code'] in codes]
        expanded_ids = {row['id'] for side, row in expanded}
        expanded_codes = {row['code'] for side, row in expanded}
        if expanded_ids == ids and expanded_codes == codes:
            break
        ids, codes = expanded_ids, expanded_codes
    require(all(sum(side == candidate for side, row in expanded) <= 1 for candidate in SIDES), 'Ambiguous project identity; use a project code to disambiguate')
    if len(expanded) == len(SIDES):
        selected = dict(expanded)
        require(selected['left']['id'] == selected['right']['id'] or selected['left']['code'] == selected['right']['code'], 'Selected projects do not share an ID or code')
    return ids


def scopes(metadata, project_ids):
    tables = {}
    for row in metadata['columns']:
        if row['table_name'] not in EXCLUDED:
            tables.setdefault(row['table_name'], set()).add(row['column_name'])
    has_projects = bool(project_ids)
    project_ids_sql = ','.join(quote(value) for value in sorted(project_ids))
    project = f'SELECT id FROM public.project WHERE id IN ({project_ids_sql})' if has_projects else None
    project_match = f'project_id IN ({project})' if has_projects else 'false'
    apps = f'SELECT id FROM public.application WHERE {project_match}' if has_projects else None
    versions = f'SELECT id FROM public.version WHERE application_id IN ({apps})' if has_projects else None
    components = f'SELECT id FROM public.version_component WHERE version_id IN ({versions})' if has_projects else None
    services = f'SELECT id FROM public.service WHERE {project_match}' if has_projects else None
    service_components = f'SELECT id FROM public.service_component WHERE service_id IN ({services})' if has_projects else None
    runs = f'SELECT id FROM public.pipeline_run WHERE {project_match}' if has_projects else None
    deployments = f'SELECT id FROM public.deployment WHERE {project_match}' if has_projects else None
    pipelines_cond = f"(kind='template' AND project_id IS NULL) OR ({project_match})" if has_projects else "kind='template' AND project_id IS NULL"
    pipelines = f'SELECT id FROM public.pipeline WHERE {pipelines_cond}'
    pipeline_stages_cond = f"(kind='template' AND project_id IS NULL AND pipeline_id IS NULL) OR pipeline_id IN ({pipelines})" + (f' OR ({project_match})' if has_projects else '')
    pipeline_stages = f'SELECT id FROM public.pipeline_stage WHERE {pipeline_stages_cond}'
    conditions = {'project': f'id IN ({project})' if has_projects else 'false'}
    for table, columns in tables.items():
        if table == 'project':
            continue
        if table == 'artifact_registry':
            conditions[table] = 'true'
        elif table in ('repository', 'repository_credential'):
            conditions[table] = f'project_id IS NULL OR ({project_match})' if has_projects else 'project_id IS NULL'
        elif table == 'pipeline':
            conditions[table] = pipelines_cond
        elif table == 'pipeline_stage':
            conditions[table] = pipeline_stages_cond
        elif table == 'pipeline_stage_reference':
            conditions[table] = f'pipeline_id IN ({pipelines})'
        elif table == 'pipeline_stage_registry':
            conditions[table] = f'stage_id IN ({pipeline_stages})'
        elif table == 'pipeline_run_output':
            conditions[table] = f'({project_match}) OR pipeline_run_id IN ({runs})' if has_projects else 'false'
        elif 'project_id' in columns:
            conditions[table] = project_match
        elif table in ('version', 'gateway_config', 'gateway_acme_profile_version'):
            conditions[table] = f'application_id IN ({apps})' if has_projects else 'false'
        elif table == 'version_component':
            conditions[table] = f'version_id IN ({versions})' if has_projects else 'false'
        elif table.startswith('version_component_'):
            conditions[table] = f'component_id IN ({components})' if has_projects else 'false'
        elif table in ('service_component', 'service_env'):
            conditions[table] = f'service_id IN ({services})' if has_projects else 'false'
        elif table.startswith('service_component_'):
            conditions[table] = f'service_component_id IN ({service_components})' if has_projects else 'false'
        elif table in ('environment_access', 'environment_node_access'):
            conditions[table] = f'environment_id IN (SELECT id FROM public.environment WHERE {project_match})' if has_projects else 'false'
        elif table == 'environment_credential':
            conditions[table] = (
                f'access_id IN (SELECT id FROM public.environment_access WHERE environment_id IN (SELECT id FROM public.environment WHERE {project_match}))'
                if has_projects else 'false'
            )
        elif table in ('pipeline_stage_run', 'pipeline_run_archive', 'pipeline_run_version_binding'):
            conditions[table] = f'pipeline_run_id IN ({runs})' if has_projects else 'false'
        elif table == 'deployment_dialogue_message':
            conditions[table] = f'conversation_id IN (SELECT id FROM public.deployment_dialogue_conversation WHERE {project_match})' if has_projects else 'false'
        elif table == 'background_task':
            conditions[table] = f"payload_json::jsonb->>'project_id' IN ({project}) OR payload_json::jsonb->>'deployment_id' IN ({deployments}) OR payload_json::jsonb->>'pipeline_run_id' IN ({runs})" if has_projects else 'false'
        else:
            raise MergeError(f'Unclassified business table: {table}')
    return conditions


def expand_dependencies(databases, data, conditions):
    repository_ids = {
        row['repository_id']
        for tables in data.values()
        for table in ('pipeline', 'pipeline_snapshot', 'pipeline_run', 'registry_artifact', 'pipeline_run_output')
        for row in tables.get(table, [])
        if row.get('repository_id')
    }
    if repository_ids:
        values = ','.join(quote(value) for value in sorted(repository_ids))
        conditions['repository'] = f"({conditions['repository']}) OR id IN ({values})"
    credential_ids = {
        row['credential_id']
        for tables in data.values()
        for row in tables.get('artifact_registry', [])
        if row.get('credential_id')
    }
    for tables in data.values():
        for row in tables.get('pipeline_run_archive', []):
            targets = row.get('targets')
            if isinstance(targets, str):
                try:
                    parsed = json.loads(targets)
                except json.JSONDecodeError:
                    parsed = []
            else:
                parsed = targets or []
            if isinstance(parsed, list):
                for item in parsed:
                    if isinstance(item, dict) and item.get('credential_id'):
                        credential_ids.add(item['credential_id'])
    if repository_ids:
        values = ','.join(quote(value) for value in sorted(repository_ids))
        for database in databases.values():
            for row in database.query(f'SELECT git_credential_id FROM public.repository WHERE id IN ({values})'):
                if row['git_credential_id']:
                    credential_ids.add(row['git_credential_id'])
    if credential_ids:
        values = ','.join(quote(value) for value in sorted(credential_ids))
        conditions['repository_credential'] = f"({conditions['repository_credential']}) OR id IN ({values})"


def remap(value, mapping):
    if isinstance(value, dict):
        return {key: remap(item, mapping) for key, item in value.items()}
    if isinstance(value, list):
        return [remap(item, mapping) for item in value]
    if isinstance(value, str):
        if value in mapping:
            return mapping[value]
        if value.startswith(('{', '[')):
            try:
                parsed = json.loads(value)
            except json.JSONDecodeError:
                return value
            rewritten = remap(parsed, mapping)
            if rewritten != parsed:
                return encode(rewritten)
    return value


def resolve_project_codes(working):
    groups = []
    for side in SIDES:
        for row in working[side].get('project', []):
            matches = [group for group in groups if any(entry['id'] == row['id'] or entry['code'] == row['code'] for origin, entry in group)]
            group = [(side, row)]
            for matching in matches:
                group.extend(matching)
                groups.remove(matching)
            groups.append(group)
    codes = {}
    for group in groups:
        require(all(sum(origin == side for origin, row in group) <= 1 for side in SIDES), 'Ambiguous same-side natural identity: project')
        _, winner = choose(group, 'project', sorted({entry['id'] for _, entry in group}))
        newest = max(latest(entry[1]) for entry in group)
        canonical = min(entry[1]['id'] for entry in group if latest(entry[1]) == newest)
        codes[canonical] = winner['code']
        for _, entry in group:
            codes[entry['id']] = winner['code']
    return codes


def merge_project(data, keys, codecs=None):
    working = copy.deepcopy(data)
    project_codes = resolve_project_codes(working)
    mapping = {}
    for table, fields in NATURAL_KEYS:
        if table not in working['left']:
            continue
        groups = []
        for side in SIDES:
            for original in working[side][table]:
                row = remap(original, mapping)
                if table == 'environment' and row['project_id'] in project_codes:
                    row['code'] = project_codes[row['project_id']]
                matches = [group for group in groups if any(entry['id'] == row['id'] or tuple(entry[field] for field in fields) == tuple(row[field] for field in fields) for origin, entry in group)]
                group = [(side, row)]
                for matching in matches:
                    group.extend(matching)
                    groups.remove(matching)
                groups.append(group)
        for group in groups:
            require(all(sum(origin == side for origin, row in group) <= 1 for side in SIDES), f'Ambiguous same-side natural identity: {table}')
            newest = max(latest(entry[1]) for entry in group)
            canonical = min(entry[1]['id'] for entry in group if latest(entry[1]) == newest)
            for side, row in group:
                if row['id'] != canonical:
                    mapping[row['id']] = canonical
    for source in mapping:
        seen = {source}
        while mapping[source] in mapping:
            require(mapping[source] not in seen, 'Identity mapping cycle')
            seen.add(mapping[source])
            mapping[source] = mapping[mapping[source]]
    normalized = {side: remap(tables, mapping) for side, tables in working.items()}
    for tables in normalized.values():
        for environment in tables.get('environment', []):
            if environment['project_id'] in project_codes:
                environment['code'] = project_codes[environment['project_id']]
    owners = {}
    for table, key_field in (
        ('version', 'id'),
        ('service', 'id'),
        ('gateway_config', 'application_id'),
        ('pipeline', 'id'),
        ('pipeline_run', 'id'),
    ):
        if table not in normalized['left']:
            continue
        groups = {}
        for side in SIDES:
            for row in normalized[side][table]:
                groups.setdefault(row[key_field], []).append((side, row))
        owners[table] = {key: choose(entries, table, key, codecs)[0] for key, entries in groups.items()}
        for key, entries in groups.items():
            if len(entries) == 2 and entries[0][1] == entries[1][1]:
                require(aggregate(normalized['left'], table, key) == aggregate(normalized['right'], table, key), f'Equal parent with differing child configuration: {table} {key}')
    filtered = copy.deepcopy(normalized)
    for side, tables in filtered.items():
        for parent, component, foreign, prefix in (('version', 'version_component', 'version_id', 'component_id'), ('service', 'service_component', 'service_id', 'service_component_id')):
            if parent in owners and component in tables:
                tables[component] = [row for row in tables[component] if owners[parent][row[foreign]] == side]
                selected_ids = {row['id'] for row in tables[component]}
                for table in tables:
                    if table.startswith(component + '_'):
                        tables[table] = [row for row in tables[table] if row[prefix] in selected_ids]
        if 'service' in owners and 'service_env' in tables:
            tables['service_env'] = [row for row in tables['service_env'] if owners['service'][row['service_id']] == side]
        if 'gateway_config' in owners and 'gateway_acme_profile_version' in tables:
            tables['gateway_acme_profile_version'] = [row for row in tables['gateway_acme_profile_version'] if owners['gateway_config'].get(row['application_id'], side) == side]
        if 'pipeline' in owners:
            if 'pipeline_stage' in tables:
                tables['pipeline_stage'] = [
                    row for row in tables['pipeline_stage']
                    if row['pipeline_id'] is None or owners['pipeline'][row['pipeline_id']] == side
                ]
            kept_stage_ids = {row['id'] for row in tables.get('pipeline_stage', [])}
            if 'pipeline_stage_registry' in tables:
                tables['pipeline_stage_registry'] = [
                    row for row in tables['pipeline_stage_registry']
                    if row['stage_id'] in kept_stage_ids
                ]
            if 'pipeline_stage_reference' in tables:
                tables['pipeline_stage_reference'] = [
                    row for row in tables['pipeline_stage_reference']
                    if owners['pipeline'][row['pipeline_id']] == side
                ]
        if 'pipeline_run' in owners:
            for child in ('pipeline_stage_run', 'pipeline_run_archive', 'pipeline_run_version_binding', 'pipeline_run_output'):
                if child in tables:
                    tables[child] = [
                        row for row in tables[child]
                        if owners['pipeline_run'].get(row['pipeline_run_id'], side) == side
                    ]
    merged, decisions, credential_winners = {}, [], {}
    for table in filtered['left']:
        if table in PRESERVE_SIDE_TABLES:
            continue
        groups = {}
        for side in SIDES:
            for row in filtered[side][table]:
                groups.setdefault(tuple(row[field] for field in keys[table]), []).append((side, row))
        merged[table] = []
        for key, entries in groups.items():
            side, winner = choose(entries, table, key, codecs)
            merged[table].append(winner)
            if table == 'repository_credential':
                credential_winners[winner['id']] = side
            if len(entries) == 2:
                left_cmp = comparable_row(entries[0][0], entries[0][1], table, codecs)
                right_cmp = comparable_row(entries[1][0], entries[1][1], table, codecs)
                if left_cmp != right_cmp:
                    decisions.append({'table': table, 'key': key, 'winner': side, 'fields': sorted(field for field in left_cmp if left_cmp[field] != right_cmp.get(field))})
    return merged, mapping, decisions, credential_winners


def merged_rows_by_side(data, merged, credential_winners, mapping, codecs):
    projects_by_id = {row['id']: row for row in merged.get('project', [])}
    before_credentials = {
        side: {mapping.get(row['id'], row['id']): row for row in data[side].get('repository_credential', [])}
        for side in SIDES
    }
    result = {}
    for side in SIDES:
        result[side] = copy.deepcopy(merged)
        for table in PRESERVE_SIDE_TABLES:
            if table in data[side]:
                result[side][table] = copy.deepcopy(data[side][table])
        for environment in result[side].get('environment', []):
            for field in ('id', 'project_id', 'gateway_application_id'):
                environment[field] = mapping.get(environment[field], environment[field])
            project = projects_by_id.get(environment['project_id'])
            if project:
                environment['code'] = project['code']
        for access in result[side].get('environment_access', []):
            for field in ('id', 'environment_id'):
                access[field] = mapping.get(access[field], access[field])
        for binding in result[side].get('environment_node_access', []):
            for field in ('environment_id', 'access_id'):
                binding[field] = mapping.get(binding[field], binding[field])
        for credential in result[side].get('environment_credential', []):
            for field in ('id', 'access_id'):
                credential[field] = mapping.get(credential[field], credential[field])
        if codecs and 'repository_credential' in result[side]:
            for credential in result[side]['repository_credential']:
                token = credential.get('encrypted_data')
                if not token:
                    continue
                origin = credential_winners[credential['id']]
                if origin == side:
                    decrypt_secret(codecs, side, token)
                    continue
                plaintext = decrypt_secret(codecs, origin, token)
                existing = before_credentials[side].get(credential['id'])
                if existing and existing.get('encrypted_data'):
                    if try_decrypt_secret(codecs, side, existing['encrypted_data']) == plaintext:
                        credential['encrypted_data'] = existing['encrypted_data']
                        continue
                if try_decrypt_secret(codecs, side, token) == plaintext:
                    continue
                credential['encrypted_data'] = codecs[side].encrypt(plaintext.encode('utf-8')).decode('utf-8')
    return result


def aggregate(tables, parent, parent_id):
    if parent in ('version', 'service'):
        component = parent + '_component'
        rows = [row for row in tables.get(component, []) if row[parent + '_id'] == parent_id]
        ids = {row['id'] for row in rows}
        foreign = 'component_id' if parent == 'version' else 'service_component_id'
        result = {component: sorted(rows, key=encode)}
        for table in tables:
            if table.startswith(component + '_'):
                result[table] = sorted((row for row in tables[table] if row[foreign] in ids), key=encode)
        if parent == 'service':
            result['service_env'] = sorted((row for row in tables.get('service_env', []) if row['service_id'] == parent_id), key=encode)
        return result
    if parent == 'gateway_config':
        return {
            'gateway_acme_profile_version': sorted(
                (row for row in tables.get('gateway_acme_profile_version', []) if row['application_id'] == parent_id),
                key=encode,
            ),
        }
    if parent == 'pipeline':
        stages = [row for row in tables.get('pipeline_stage', []) if row.get('pipeline_id') == parent_id]
        stage_ids = {row['id'] for row in stages}
        return {
            'pipeline_stage': sorted(stages, key=encode),
            'pipeline_stage_registry': sorted(
                (row for row in tables.get('pipeline_stage_registry', []) if row['stage_id'] in stage_ids),
                key=encode,
            ),
            'pipeline_stage_reference': sorted(
                (row for row in tables.get('pipeline_stage_reference', []) if row['pipeline_id'] == parent_id),
                key=encode,
            ),
        }
    if parent == 'pipeline_run':
        return {
            child: sorted((row for row in tables.get(child, []) if row['pipeline_run_id'] == parent_id), key=encode)
            for child in ('pipeline_stage_run', 'pipeline_run_archive', 'pipeline_run_version_binding', 'pipeline_run_output')
        }
    raise MergeError(f'Unsupported aggregate parent: {parent}')


def audit(databases, before, merged, mapping, conditions):
    removed = {
        side: ({row['id'] for rows in before[side].values() for row in rows if 'id' in row}
               - {row['id'] for rows in merged[side].values() for row in rows if 'id' in row})
        for side in SIDES
    }
    superseded_stage_ids = {
        side: {
            row['id']
            for row in before[side].get('pipeline_stage', [])
            if row['id'] in removed[side] and row['id'] not in mapping
        }
        for side in SIDES
    }
    all_superseded_stage_ids = superseded_stage_ids['left'] | superseded_stage_ids['right']
    for side in SIDES:
        strict_removed = removed[side] - superseded_stage_ids[side]
        require(not any(value in encode(merged[side]) for value in strict_removed), f'{side}: merged data still contains a removed ID, including JSON/text references')
        if superseded_stage_ids[side]:
            active_tables = {table: rows for table, rows in merged[side].items() if table not in HISTORICAL_STAGE_REF_TABLES}
            require(not any(value in encode(active_tables) for value in superseded_stage_ids[side]), f'{side}: active configuration still references a superseded pipeline_stage ID')
    inherited, catalogs = set(), {}
    for side, database in databases.items():
        rows = query_union(database, [f"SELECT '{table}' AS table_name,id FROM public.{ident(table)}" for table in sorted(set(REFERENCES.values()))])
        catalogs[side] = {table: {row['id'] for row in rows if row['table_name'] == table} for table in set(REFERENCES.values())}
        for table, entries in before[side].items():
            for row in entries:
                for field, target in REFERENCES.items():
                    if table in ('deployment', 'pipeline_run') and field in ('environment_id', 'environment_access_id', 'ssh_credential_id'):
                        continue
                    if table == 'registry_artifact' and field in ('pipeline_run_id', 'repository_id', 'pipeline_id', 'pipeline_stage_id'):
                        continue
                    if table == 'pipeline_run_output' and field in ('repository_id', 'pipeline_id', 'pipeline_stage_id'):
                        continue
                    if row.get(field) and row[field] not in catalogs[side][target]:
                        inherited.add((table, field, mapping.get(row[field], row[field])))
    all_environments = catalogs['left']['environment'] | catalogs['right']['environment']
    all_environments |= {row['id'] for side in SIDES for row in merged[side].get('environment', [])}
    missing = set()
    for side, database in databases.items():
        known = {table: (ids - removed[side]) | {row.get('id') for row in merged[side].get(table, [])} for table, ids in catalogs[side].items()}
        for table, entries in merged[side].items():
            for row in entries:
                for field, target in REFERENCES.items():
                    value = row.get(field)
                    if not value:
                        continue
                    if table in ('deployment', 'pipeline_run') and field in ('environment_access_id', 'ssh_credential_id'):
                        continue
                    if table in ('deployment', 'pipeline_run') and field == 'environment_id':
                        if value in all_environments:
                            continue
                    if table == 'registry_artifact' and field in ('pipeline_run_id', 'repository_id', 'pipeline_id', 'pipeline_stage_id'):
                        continue
                    if table == 'pipeline_run_output' and field in ('repository_id', 'pipeline_id', 'pipeline_stage_id'):
                        continue
                    if table in HISTORICAL_STAGE_REF_TABLES and target == 'pipeline_stage' and value in all_superseded_stage_ids:
                        continue
                    if value not in known[target]:
                        missing.add((table, field, value))
        if removed[side]:
            pattern = quote('|'.join(sorted(removed[side])))
            outside = query_union(database, [f"SELECT '{table}' AS table_name,count(*) AS count FROM public.{ident(table)} entry WHERE NOT coalesce(({condition}),false) AND to_jsonb(entry)::text ~ {pattern} HAVING count(*)>0" for table, condition in sorted(conditions.items())])
            require(not outside, f'{side}: references to removed IDs outside selected scope; rerun with --all-projects to merge all referencing projects')
    require(not missing - inherited, 'Merge would introduce missing business references')
    for side in SIDES:
        semantic_audit(merged[side])
    return sorted(missing), sorted(removed['left'] | removed['right']), removed


def semantic_audit(tables):
    indexes = {
        table: {row['id']: row for row in tables.get(table, [])}
        for table in (
            'application', 'version', 'service', 'deployment',
            'repository', 'repository_credential', 'artifact_registry',
            'pipeline', 'pipeline_stage', 'pipeline_snapshot', 'pipeline_run', 'registry_artifact', 'pipeline_run_output',
        )
    }
    for service in tables.get('service', []):
        version = indexes['version'].get(service['version_id'])
        app = indexes['application'].get(service['application_id'])
        deployment = indexes['deployment'].get(service.get('current_deployment_id'))
        require(not version or version['application_id'] == service['application_id'], 'Service/version application mismatch')
        require(not app or app['project_id'] == service['project_id'], 'Service/application project mismatch')
        require(not deployment or (deployment['service_id'] == service['id'] and deployment['project_id'] == service['project_id']), 'Current deployment/service mismatch')
    for repo in tables.get('repository', []):
        credential = indexes['repository_credential'].get(repo.get('git_credential_id'))
        require(not credential or credential['type'] == 'git', 'Repository git credential type mismatch')
    for registry in tables.get('artifact_registry', []):
        credential = indexes['repository_credential'].get(registry.get('credential_id'))
        require(not credential or credential['type'] == 'registry', 'Artifact registry credential type mismatch')
    for pipeline in tables.get('pipeline', []):
        if pipeline['kind'] == 'template':
            require(pipeline.get('project_id') is None, 'Template pipeline must be global')
        else:
            app = indexes['application'].get(pipeline.get('application_id'))
            fixed = indexes['version'].get(pipeline.get('fixed_version_id'))
            source = indexes['pipeline'].get(pipeline.get('source_pipeline_id'))
            require(not app or app['project_id'] == pipeline['project_id'], 'Pipeline/application project mismatch')
            require(not fixed or not pipeline.get('application_id') or fixed['application_id'] == pipeline['application_id'], 'Pipeline fixed version application mismatch')
            require(not source or source['kind'] == 'template', 'Pipeline source must be a template pipeline')
    for stage in tables.get('pipeline_stage', []):
        if stage['kind'] == 'template':
            require(stage.get('project_id') is None and stage.get('pipeline_id') is None, 'Template pipeline stage must be global')
        else:
            pipeline = indexes['pipeline'].get(stage.get('pipeline_id'))
            require(not pipeline or (pipeline['kind'] == 'application' and pipeline['project_id'] == stage['project_id']), 'Application stage/pipeline mismatch')
    for ref in tables.get('pipeline_stage_reference', []):
        pipeline = indexes['pipeline'].get(ref.get('pipeline_id'))
        require(not pipeline or pipeline['kind'] == 'template', 'Stage reference must belong to a template pipeline')
    for binding in tables.get('pipeline_stage_registry', []):
        require(binding['stage_id'] in indexes['pipeline_stage'], 'Stage registry binding references missing stage')
        require(binding['registry_id'] in indexes['artifact_registry'], 'Stage registry binding references missing registry')
    for snapshot in tables.get('pipeline_snapshot', []):
        pipeline = indexes['pipeline'].get(snapshot.get('pipeline_id'))
        require(not pipeline or pipeline['project_id'] == snapshot['project_id'], 'Pipeline snapshot/pipeline project mismatch')
    for run in tables.get('pipeline_run', []):
        pipeline = indexes['pipeline'].get(run.get('pipeline_id'))
        snapshot = indexes['pipeline_snapshot'].get(run.get('snapshot_id'))
        require(not pipeline or pipeline['project_id'] == run['project_id'], 'Pipeline run/pipeline project mismatch')
        require(not snapshot or (snapshot['pipeline_id'] == run['pipeline_id'] and snapshot['project_id'] == run['project_id']), 'Pipeline run/snapshot mismatch')
    for binding in tables.get('pipeline_run_version_binding', []):
        source_version = indexes['version'].get(binding.get('source_version_id'))
        generated_version = indexes['version'].get(binding.get('generated_version_id'))
        require(not source_version or source_version['application_id'] == binding['application_id'], 'Run version binding source version mismatch')
        require(not generated_version or generated_version['application_id'] == binding['application_id'], 'Run version binding generated version mismatch')
    for artifact in tables.get('registry_artifact', []):
        run = indexes['pipeline_run'].get(artifact.get('pipeline_run_id'))
        require(not run or run['project_id'] == artifact['project_id'], 'Registry artifact/pipeline run project mismatch')
    for output in tables.get('pipeline_run_output', []):
        run = indexes['pipeline_run'].get(output.get('pipeline_run_id'))
        source = indexes['pipeline_run_output'].get(output.get('source_output_id'))
        require(not run or not output.get('project_id') or run['project_id'] == output['project_id'], 'Pipeline run output/pipeline run project mismatch')
        require(not source or source['pipeline_run_id'] == output['pipeline_run_id'], 'Pipeline run output source lineage run mismatch')


def table_order(metadata, conditions):
    pending, ordered = set(conditions), []
    edges = [row for row in metadata['constraints'] if row['kind'] == 'f']
    while pending:
        ready = sorted(table for table in pending if not any(row['table_name'] == table and row['target'] in pending and row['target'] != table for row in edges))
        require(ready, 'Cyclic foreign keys need a separate migration')
        ordered.extend(ready)
        pending.difference_update(ready)
    return ordered


def order_self_referenced_rows(table, rows, metadata):
    if len(rows) <= 1 or not rows or 'id' not in rows[0]:
        return rows
    self_columns = [
        column
        for row in metadata.get('constraints', [])
        if row['kind'] == 'f' and row['table_name'] == table and row['target'] == table
        for column in row['columns']
    ]
    if not self_columns:
        return rows
    by_id = {row['id']: row for row in rows}
    ordered, visited, active = [], set(), set()

    def visit(row_id):
        if row_id in visited:
            return
        require(row_id not in active, f'Cyclic self-reference in {table}')
        active.add(row_id)
        row = by_id[row_id]
        for column in self_columns:
            parent_id = row.get(column)
            if parent_id and parent_id != row_id and parent_id in by_id:
                visit(parent_id)
        active.remove(row_id)
        visited.add(row_id)
        ordered.append(row)

    for row in sorted(rows, key=encode):
        visit(row['id'])
    return ordered


def transaction_sql(before, merged, conditions, keys, order, hashes, removed, metadata, rehearsal):
    ordered_merged = {table: order_self_referenced_rows(table, rows, metadata) for table, rows in merged.items()}
    payload = encode(ordered_merged)
    require('$orbit_merge$' not in payload, 'Unsupported SQL delimiter in data')
    digest = "md5(coalesce(jsonb_agg(to_jsonb(entry) ORDER BY to_jsonb(entry)::text),'[]'::jsonb)::text)"
    statements = [
        "PERFORM set_config('search_path','public,pg_temp',true);",
        "PERFORM set_config('lock_timeout','10s',true);",
        "PERFORM set_config('statement_timeout','120s',true);",
        'LOCK TABLE ' + ','.join('public.' + ident(table) for table in sorted(conditions)) + ' IN SHARE ROW EXCLUSIVE MODE;',
        'CREATE TEMP TABLE orbit_merge_outside(table_name text PRIMARY KEY,digest text) ON COMMIT DROP;',
    ]
    for table, condition in sorted(conditions.items()):
        statements.append(f"IF (SELECT {digest} FROM {ident(table)} entry WHERE {condition}) <> {quote(hashes[table])} THEN RAISE EXCEPTION 'Concurrent modification: {table}'; END IF;")
        statements.append(f"INSERT INTO orbit_merge_outside SELECT '{table}',{digest} FROM {ident(table)} entry WHERE NOT coalesce(({condition}),false);")
        if removed:
            pattern = quote('|'.join(sorted(removed)))
            statements.append(f"IF EXISTS (SELECT 1 FROM {ident(table)} entry WHERE NOT coalesce(({condition}),false) AND to_jsonb(entry)::text ~ {pattern}) THEN RAISE EXCEPTION 'Outside reference: {table}'; END IF;")
        if ordered_merged[table]:
            matches = ' AND '.join(f'original.{ident(field)}=incoming.{ident(field)}' for field in keys[table])
            original_keys = ','.join(f'original.{ident(field)}' for field in keys[table])
            selected_keys = ','.join(ident(field) for field in keys[table])
            statements.append(f"IF EXISTS (SELECT 1 FROM {ident(table)} original JOIN jsonb_populate_recordset(NULL::{ident(table)},payload->'{table}') incoming ON {matches} WHERE ({original_keys}) NOT IN (SELECT {selected_keys} FROM {ident(table)} WHERE {condition})) THEN RAISE EXCEPTION 'Primary key collision: {table}'; END IF;")
    # Step 1: Delete all non-global in-scope rows in reverse FK order.
    for table in reversed(order):
        rows = [row for row in before[table] if not is_global_row(table, row)]
        if rows:
            values = encode([{field: row[field] for field in keys[table]} for row in rows])
            matches = ' AND '.join(f'existing.{ident(field)}=original.{ident(field)}' for field in keys[table])
            statements.append(f'DELETE FROM {ident(table)} existing USING jsonb_populate_recordset(NULL::{ident(table)},{quote(values)}::jsonb) original WHERE {matches};')
    # Step 2: Free unique natural-key values on removed or renamed global rows before upserting.
    for table, unique_column in GLOBAL_UNIQUE_COLUMNS:
        if table not in before:
            continue
        merged_by_id = {row['id']: row for row in ordered_merged[table] if is_global_row(table, row)}
        rename_ids = [
            row['id'] for row in before[table]
            if is_global_row(table, row)
            and (row['id'] not in merged_by_id or merged_by_id[row['id']][unique_column] != row[unique_column])
        ]
        if rename_ids:
            id_list = ','.join(quote(value) for value in sorted(rename_ids))
            statements.append(f"UPDATE {ident(table)} SET {ident(unique_column)}='__orbit_merge_tmp_'||id WHERE id IN ({id_list});")
    # Step 3: Upsert all global rows in forward FK order so kept global rows move to canonical FKs without being deleted.
    for table in order:
        global_rows = [row for row in ordered_merged[table] if is_global_row(table, row)]
        if global_rows:
            columns = ','.join(ident(field) for field in keys[table])
            updates = ','.join(f'{ident(field)}=excluded.{ident(field)}' for field in global_rows[0] if field not in keys[table])
            conflict = 'DO UPDATE SET ' + updates if updates else 'DO NOTHING'
            statements.append(f"INSERT INTO {ident(table)} SELECT * FROM jsonb_populate_recordset(NULL::{ident(table)},{quote(encode(global_rows))}::jsonb) WHERE true ON CONFLICT ({columns}) {conflict};")
    # Step 4: Delete removed global rows in reverse FK order now that kept global rows reference canonical parents.
    for table in reversed(order):
        merged_pks = {tuple(row[field] for field in keys[table]) for row in ordered_merged[table]}
        removed_global = [
            row for row in before[table]
            if is_global_row(table, row) and tuple(row[field] for field in keys[table]) not in merged_pks
        ]
        if removed_global:
            values = encode([{field: row[field] for field in keys[table]} for row in removed_global])
            matches = ' AND '.join(f'existing.{ident(field)}=original.{ident(field)}' for field in keys[table])
            statements.append(f'DELETE FROM {ident(table)} existing USING jsonb_populate_recordset(NULL::{ident(table)},{quote(values)}::jsonb) original WHERE {matches};')
    # Step 5: Insert all non-global rows in forward FK order.
    for table in order:
        non_global_rows = [row for row in ordered_merged[table] if not is_global_row(table, row)]
        if non_global_rows:
            columns = ','.join(ident(field) for field in keys[table])
            updates = ','.join(f'{ident(field)}=excluded.{ident(field)}' for field in non_global_rows[0] if field not in keys[table])
            conflict = 'DO UPDATE SET ' + updates if updates else 'DO NOTHING'
            statements.append(f"INSERT INTO {ident(table)} SELECT * FROM jsonb_populate_recordset(NULL::{ident(table)},{quote(encode(non_global_rows))}::jsonb) WHERE true ON CONFLICT ({columns}) {conflict};")
    for table, condition in sorted(conditions.items()):
        statements.append(f"IF (SELECT {digest} FROM {ident(table)} entry WHERE NOT coalesce(({condition}),false)) <> (SELECT digest FROM orbit_merge_outside WHERE table_name='{table}') THEN RAISE EXCEPTION 'Outside change: {table}'; END IF;")
        statements.append(f"IF (SELECT coalesce(jsonb_agg(to_jsonb(entry) ORDER BY to_jsonb(entry)::text),'[]'::jsonb) FROM {ident(table)} entry WHERE {condition}) <> (SELECT coalesce(jsonb_agg(value ORDER BY value::text),'[]'::jsonb) FROM jsonb_array_elements(payload->'{table}')) THEN RAISE EXCEPTION 'Result mismatch: {table}'; END IF;")
    body = '\n'.join(statements)
    if rehearsal:
        body = "BEGIN\n" + body + "\nRAISE EXCEPTION 'ORBIT_MERGE_ROLLBACK';\nEXCEPTION WHEN raise_exception THEN IF SQLERRM <> 'ORBIT_MERGE_ROLLBACK' THEN RAISE; END IF;\nEND;"
    return 'DO $orbit_merge$ DECLARE payload jsonb := ' + quote(payload) + '::jsonb; BEGIN\n' + body + '\nEND $orbit_merge$;'


def load_scope(databases, metadata, selector, saved_ids=None, dependency_ids=None):
    if saved_ids is None:
        projects = {side: database.query('SELECT id,name,code FROM public.project') for side, database in databases.items()}
        saved_ids = sorted(select_projects(projects, selector['field'], selector['value']))
    conditions = scopes(metadata, saved_ids)
    snapshots = {side: database.snapshot(conditions) for side, database in databases.items()}
    data = {side: value[0] for side, value in snapshots.items()}
    before_conditions = dict(conditions)
    if dependency_ids is None:
        expand_dependencies(databases, data, conditions)
    else:
        for table in ('repository', 'repository_credential'):
            if dependency_ids.get(table):
                values = ','.join(quote(value) for value in dependency_ids[table])
                conditions[table] = f'({conditions[table]}) OR id IN ({values})'
    if conditions != before_conditions:
        snapshots = {side: database.snapshot(conditions) for side, database in databases.items()}
    return saved_ids, conditions, {side: value[0] for side, value in snapshots.items()}, {side: value[1] for side, value in snapshots.items()}


def add_common_args(subparser):
    subparser.add_argument('--left-dsn-env', required=True, help='Existing DBTALK_DSN_* variable for left database')
    subparser.add_argument('--right-dsn-env', required=True, help='Existing DBTALK_DSN_* variable for right database')
    subparser.add_argument('--cwd', type=Path, default=Path.cwd(), help='Directory containing dbtalk .env and Orbit repo')
    subparser.add_argument('--key-env-file', type=Path, help='Dotenv file with shared POMELO_ORBIT_JWT__SECRET_KEY for both sides')
    subparser.add_argument('--left-key-env-file', type=Path, help='Dotenv file with POMELO_ORBIT_JWT__SECRET_KEY for left side')
    subparser.add_argument('--right-key-env-file', type=Path, help='Dotenv file with POMELO_ORBIT_JWT__SECRET_KEY for right side')
    subparser.add_argument('--key-env', help='Process env var containing shared Fernet key for both sides')
    subparser.add_argument('--left-key-env', help='Process env var containing left instance Fernet key')
    subparser.add_argument('--right-key-env', help='Process env var containing right instance Fernet key')
    subparser.add_argument('--json', action='store_true', help='Output raw JSON summary instead of human-readable text')


def add_selector_args(subparser, required=False):
    selector = subparser.add_mutually_exclusive_group(required=required)
    selector.add_argument('--all-projects', action='store_true', help='Reconcile all projects and all global CI resources (default)')
    selector.add_argument('--project-code', help='Exact project code on either side, plus all global CI resources')
    selector.add_argument('--project-name', help='Exact project name on either side, plus all global CI resources')


def selector_from_args(args):
    if getattr(args, 'project_code', None) is not None:
        return {'field': 'code', 'value': args.project_code}
    if getattr(args, 'project_name', None) is not None:
        return {'field': 'name', 'value': args.project_name}
    return {'field': 'all', 'value': None}


def selector_slug(selector):
    if selector['field'] == 'all':
        return 'all'
    cleaned = re.sub(r'[^A-Za-z0-9._-]+', '-', str(selector['value'])).strip('-')
    return cleaned or 'selected'


def options_parser():
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest='command', required=True)

    check_parser = subparsers.add_parser('check', help='Read-only preflight check: TCP, auth, instance identity, migrations, keys')
    add_common_args(check_parser)

    backup_parser = subparsers.add_parser('backup', help='Dump both PostgreSQL databases with dbtalk postgres dump')
    add_common_args(backup_parser)
    backup_parser.add_argument('--output-dir', type=Path, default=Path('data/orbit-db-merge/backups'), help='Backup directory')
    backup_parser.add_argument('--tag', help='Optional filename timestamp tag')

    plan_parser = subparsers.add_parser('plan', help='Read-only merge plan generation and audit')
    add_common_args(plan_parser)
    add_selector_args(plan_parser, required=False)
    plan_parser.add_argument('--output', type=Path, default=Path('data/orbit-db-merge/all.plan.json'), help='Output JSON plan path')

    apply_parser = subparsers.add_parser('apply', help='Rehearse, commit and verify a reviewed merge plan')
    add_common_args(apply_parser)
    apply_parser.add_argument('--plan', type=Path, required=True, help='Reviewed plan JSON file')

    verify_parser = subparsers.add_parser('verify', help='Independently verify both databases after merge')
    add_common_args(verify_parser)
    add_selector_args(verify_parser, required=False)
    verify_parser.add_argument('--output', type=Path, default=Path('data/orbit-db-merge/all.verify.json'), help='Output JSON verify report path')

    run_parser = subparsers.add_parser('run', help='Preview merge (default dry-run) or execute with --no-dry-run: check -> [backup] -> [migrate] -> plan -> apply -> verify')
    add_common_args(run_parser)
    add_selector_args(run_parser, required=False)
    run_parser.add_argument('--work-dir', type=Path, default=Path('data/orbit-db-merge'), help='Directory for plan, execution journal, verify report and optional backups')
    run_parser.add_argument('--no-dry-run', action='store_true', help='Execute migration alignment, merge apply, and verification (default is dry-run)')
    run_parser.add_argument('--backup', action='store_true', help='Back up both databases with dbtalk postgres dump before database writes (requires --no-dry-run)')
    return parser


def check_credentials_for_side(side, rows, codecs):
    encrypted_rows = [row for row in rows if row.get('encrypted_data')]
    result = {'total': len(rows), 'encrypted': len(encrypted_rows), 'decrypted': 0, 'failed': 0}
    if not encrypted_rows or side not in codecs:
        return result
    for row in encrypted_rows:
        if try_decrypt_secret(codecs, side, row['encrypted_data']) is not None:
            result['decrypted'] += 1
        else:
            result['failed'] += 1
    return result


def build_go_postgres_url(raw_dsn, sslmode_disable=False):
    url = raw_dsn
    if url.startswith('postgresql+psycopg://'):
        url = 'postgres://' + url[len('postgresql+psycopg://'):]
    elif url.startswith('postgresql://'):
        url = 'postgres://' + url[len('postgresql://'):]
    if sslmode_disable and 'sslmode=' not in url:
        url += ('&' if '?' in url else '?') + 'sslmode=disable'
    return url


def migrate_database(side, dsn_env, cwd, key_source):
    cwd_path = Path(cwd).resolve()
    raw_dsn, _ = resolve_dsn_raw(dsn_env, cwd_path)
    key_value = read_key_material(side, key_source) if key_source else DUMMY_MIGRATE_FERNET_KEY
    base_env = os.environ.copy()
    base_env[ENV_KEY_NAME] = key_value

    def run_go_migrate(url, status_only=False):
        env = base_env.copy()
        env['POMELO_ORBIT_DATABASE__URL'] = url
        cmd = ['go', 'run', './cmd/migrate'] + (['-status'] if status_only else [])
        return subprocess.run(cmd, cwd=cwd_path, env=env, capture_output=True, encoding='utf-8', errors='replace', timeout=180)

    url = build_go_postgres_url(raw_dsn, sslmode_disable=False)
    probe = run_go_migrate(url, status_only=True)
    if probe.returncode and 'ssl is not enabled on the server' in (probe.stdout + '\n' + probe.stderr).lower():
        url = build_go_postgres_url(raw_dsn, sslmode_disable=True)
        probe = run_go_migrate(url, status_only=True)
    if probe.returncode:
        reason = classify_dbtalk_failure(probe.stdout + '\n' + probe.stderr)
        raise MergeError(f'{side}: cmd/migrate -status failed ({reason}); raw output suppressed')
    before_status = probe.stdout.strip()
    applied = run_go_migrate(url, status_only=False)
    if applied.returncode:
        reason = classify_dbtalk_failure(applied.stdout + '\n' + applied.stderr)
        raise MergeError(f'{side}: cmd/migrate failed ({reason}); raw output suppressed')
    after = run_go_migrate(url, status_only=True)
    if after.returncode:
        raise MergeError(f'{side}: cmd/migrate post-check failed')
    return {'before': before_status, 'after': after.stdout.strip()}


def run_preflight(args, key_sources):
    cwd_path = Path(args.cwd).resolve()
    repo_latest = repo_latest_migration(cwd_path)
    sides_info = {}
    blockers = []
    cred_rows_by_side = {}

    if args.left_dsn_env == args.right_dsn_env:
        blockers.append({
            'code': 'same_dsn_env',
            'side': 'both',
            'message': 'left and right DSN variable names are identical',
            'action': 'Pass two distinct DBTALK_DSN_* variable names via --left-dsn-env and --right-dsn-env.',
        })

    for side in SIDES:
        dsn_env = getattr(args, f'{side}_dsn_env')
        info = {'dsn_env': dsn_env, 'status': 'ok'}
        sides_info[side] = info
        try:
            raw_dsn, dsn_source = resolve_dsn_raw(dsn_env, cwd_path)
        except MergeError as error:
            info['status'] = 'blocked'
            blockers.append({
                'code': 'dsn_missing',
                'side': side,
                'message': str(error),
                'action': f'Configure {dsn_env} in {cwd_path / ".env"} or process environment.',
            })
            continue
        target = sanitize_dsn(raw_dsn)
        info['dsn_source'] = dsn_source
        info['target'] = target
        tcp_state = probe_tcp(target['host'], target['port'])
        info['tcp'] = tcp_state
        if tcp_state != 'ok':
            info['status'] = 'blocked'
            blockers.append({
                'code': f'tcp_{tcp_state}',
                'side': side,
                'message': f'{target["host"]}:{target["port"]} TCP {tcp_state}',
                'action': f'Verify network/VPN reachability, firewall rules, and PostgreSQL listening port for {target["host"]}:{target["port"]}.',
            })
            continue

        db = Database(side, dsn_env, cwd_path)
        try:
            identity = db.identity()
        except MergeError as error:
            info['status'] = 'blocked'
            code = 'auth_failed' if 'auth_failed' in str(error) else 'db_query_failed'
            action = (
                f'Verify PostgreSQL username/password for {dsn_env} in {cwd_path / ".env"}.'
                if code == 'auth_failed'
                else f'Inspect PostgreSQL availability for {dsn_env}.'
            )
            blockers.append({'code': code, 'side': side, 'message': str(error), 'action': action})
            continue
        info['identity'] = identity

        try:
            migrations = db.migration_state()
            current_ver = migrations[-1]['version']
            info['migration'] = {'version': current_ver, 'dirty': any(row['dirty'] for row in migrations), 'count': len(migrations)}
        except MergeError as error:
            info['status'] = 'blocked'
            blockers.append({
                'code': 'migration_state_invalid',
                'side': side,
                'message': str(error),
                'action': f'Fix dirty or missing schema_migrations on {side} before merging.',
            })
            continue

        count_tables = (
            PREFLIGHT_CORE_COUNT_TABLES
            if repo_latest is not None and current_ver < repo_latest
            else PREFLIGHT_COUNT_TABLES
        )
        count_sql = ' UNION ALL '.join(
            f"SELECT '{table}' AS tbl, COUNT(*)::int AS cnt FROM public.{ident(table)}"
            for table in count_tables
        )
        try:
            count_rows = db.query(count_sql)
            info['counts'] = {row['tbl']: row['cnt'] for row in count_rows}
            cred_rows = db.query('SELECT id, name, encrypted_data FROM public.repository_credential ORDER BY id')
            cred_rows_by_side[side] = cred_rows
        except MergeError as error:
            info['status'] = 'blocked'
            blockers.append({'code': 'table_probe_failed', 'side': side, 'message': str(error), 'action': f'Verify schema completeness on {side}.'})

    left_id = sides_info.get('left', {}).get('identity')
    right_id = sides_info.get('right', {}).get('identity')
    if left_id and right_id and left_id == right_id:
        blockers.append({
            'code': 'same_instance',
            'side': 'both',
            'message': f'Both DSNs resolve to the exact same PostgreSQL instance (system_identifier={left_id.get("system_identifier")}, db={left_id.get("database_name")})',
            'action': 'Update --left-dsn-env / --right-dsn-env hosts or ports in .env so they point to two distinct PostgreSQL instances.',
        })

    left_ver = sides_info.get('left', {}).get('migration', {}).get('version')
    right_ver = sides_info.get('right', {}).get('migration', {}).get('version')
    needs_migration = []
    if repo_latest is not None:
        for side, ver in (('left', left_ver), ('right', right_ver)):
            if ver is not None and ver < repo_latest:
                needs_migration.append(side)
    if left_ver is not None and right_ver is not None and left_ver != right_ver:
        blockers.append({
            'code': 'migration_mismatch',
            'side': 'both',
            'message': f'schema_migrations mismatch: left={left_ver}, right={right_ver}, repo_latest={repo_latest}',
            'action': 'Re-run with `run --no-dry-run` (add `--backup` to back up first) to upgrade lagging DB via cmd/migrate, or migrate manually.',
        })
    elif needs_migration:
        blockers.append({
            'code': 'migration_behind_repo',
            'side': ','.join(needs_migration),
            'message': f'Database(s) behind repo migration {repo_latest}: left={left_ver}, right={right_ver}',
            'action': 'Re-run with `run --no-dry-run` (add `--backup` to back up first) to upgrade via cmd/migrate, or migrate manually.',
        })

    if cred_rows_by_side:
        has_encrypted = any(row.get('encrypted_data') for rows in cred_rows_by_side.values() for row in rows)
        if has_encrypted:
            try:
                codecs = load_codecs(key_sources, {side: {'repository_credential': rows} for side, rows in cred_rows_by_side.items()}, required=True)
                for side, rows in cred_rows_by_side.items():
                    cred_check = check_credentials_for_side(side, rows, codecs)
                    sides_info[side]['credentials'] = cred_check
                    if cred_check['failed']:
                        sides_info[side]['status'] = 'blocked'
                        blockers.append({
                            'code': 'key_decrypt_failed',
                            'side': side,
                            'message': f'{side}: {cred_check["failed"]}/{cred_check["encrypted"]} repository_credential rows failed Fernet decryption',
                            'action': f'Provide the matching POMELO_ORBIT_JWT__SECRET_KEY for {side} via --{side}-key-env-file or --{side}-key-env.',
                        })
            except MergeError as error:
                blockers.append({
                    'code': 'key_missing_or_invalid',
                    'side': 'both',
                    'message': str(error),
                    'action': 'Provide Fernet keys via --key-env-file .env.development (shared) or --left-key-env-file / --right-key-env-file (separate).',
                })
        else:
            for side, rows in cred_rows_by_side.items():
                sides_info[side]['credentials'] = {'total': len(rows), 'encrypted': 0, 'decrypted': 0, 'failed': 0}

    return {
        'command': 'check',
        'status': 'ready' if not blockers else 'blocked',
        'repo_latest_migration': repo_latest,
        'needs_migration': needs_migration,
        'sides': sides_info,
        'blockers': blockers,
    }


def run_backup(args):
    cwd_path = Path(args.cwd).resolve()
    tag = getattr(args, 'tag', None) or datetime.now().strftime('%Y%m%d-%H%M%S')
    output_dir = Path(args.output_dir)
    backups = {}
    for side in SIDES:
        dsn_env = getattr(args, f'{side}_dsn_env')
        raw_dsn, _ = resolve_dsn_raw(dsn_env, cwd_path)
        target = sanitize_dsn(raw_dsn)
        require(target['database'], f'{side}: DSN must include a database name for backup')
        db = Database(side, dsn_env, cwd_path)
        out_path = output_dir / f'{side}-{tag}.dump'
        log_step(f'[backup] dumping {side} ({target["host"]}:{target["port"]}/{target["database"]}) -> {out_path}')
        backups[side] = db.backup(out_path, target['database'])
    return {'command': 'backup', 'status': 'ok', 'backups': backups}


def summarize_plan(report, plan_path):
    lb, rb = report['counts_before']['left'], report['counts_before']['right']
    la, ra = report['counts_after_by_side']['left'], report['counts_after_by_side']['right']
    left_ops = Counter((c['table'], c['operation']) for c in report['changes_by_side']['left'])
    right_ops = Counter((c['table'], c['operation']) for c in report['changes_by_side']['right'])
    changed_tables = {}
    for table in sorted(set(lb) | set(rb)):
        l_map = {op: cnt for (tbl, op), cnt in left_ops.items() if tbl == table}
        r_map = {op: cnt for (tbl, op), cnt in right_ops.items() if tbl == table}
        if l_map or r_map or lb.get(table, 0) != la.get(table, 0) or rb.get(table, 0) != ra.get(table, 0):
            changed_tables[table] = {
                'left': {'before': lb.get(table, 0), 'after': la.get(table, 0), 'ops': l_map},
                'right': {'before': rb.get(table, 0), 'after': ra.get(table, 0), 'ops': r_map},
            }
    preserved_changes = {
        table: {
            'left': sum(cnt for (tbl, _), cnt in left_ops.items() if tbl == table),
            'right': sum(cnt for (tbl, _), cnt in right_ops.items() if tbl == table),
        }
        for table in sorted(PRESERVE_SIDE_TABLES)
    }
    return {
        'command': 'plan',
        'status': report['status'],
        'plan_path': str(plan_path),
        'projects': len(report['project_ids']),
        'total_tables': len(lb),
        'changed_table_count': len(changed_tables),
        'changed_tables': changed_tables,
        'preserved_tables_changes': preserved_changes,
        'id_mapping_count': len(report['id_mapping']),
        'removed_ids_count': {side: len(ids) for side, ids in report['removed_ids_by_side'].items()},
    }


def summarize_apply(journal, plan_path, journal_path):
    return {
        'command': 'apply',
        'status': 'ok',
        'plan_path': str(plan_path),
        'execution_path': str(journal_path),
        'sides': journal['sides'],
        'verification_differences_count': {side: len(diffs) for side, diffs in journal['verification_differences'].items()},
    }


def summarize_verify(report, verify_path, credentials_summary):
    total_tables = len(report['counts_before']['left'])
    unexpected = report['unexpected_different_tables']
    preserved = report['preserved_different_tables']
    return {
        'command': 'verify',
        'status': 'ok' if report['business_identical'] else 'different',
        'verify_path': str(verify_path),
        'total_tables': total_tables,
        'business_tables_identical': total_tables - len(preserved) - len(unexpected),
        'business_identical': report['business_identical'],
        'all_identical': report['identical'],
        'unexpected_different_tables': unexpected,
        'preserved_different_tables': preserved,
        'different_tables': report['different_tables'],
        'credentials_decrypted': credentials_summary,
    }


def execute_command(args):
    key_sources = resolve_key_sources(args)
    if args.command == 'check':
        summary = run_preflight(args, key_sources)
        return (0 if summary['status'] == 'ready' else 1), summary
    if args.command == 'backup':
        summary = run_backup(args)
        return 0, summary
    if args.command == 'run':
        return run_pipeline(args, key_sources)

    require(args.left_dsn_env != args.right_dsn_env, 'Choose two different DSN variable names')
    databases = {side: Database(side, getattr(args, side + '_dsn_env'), args.cwd) for side in SIDES}
    identities = {side: database.identity() for side, database in databases.items()}
    require(identities['left'] != identities['right'], 'Both DSN variables resolve to the same database')
    migrations = {side: database.migration_state() for side, database in databases.items()}
    require(migrations['left'] == migrations['right'], f'Database migration versions differ: left={migrations["left"][-1]["version"]}, right={migrations["right"][-1]["version"]}')
    migration_state = migrations['left']
    migration_hash = fingerprint(migration_state)
    metadata = databases['left'].metadata()
    keys = primary_keys(metadata)
    endpoints = {side: database.dsn_env for side, database in databases.items()}
    saved = None
    if args.command == 'apply':
        saved = json.loads(args.plan.read_text(encoding='utf-8'))
        require(saved.get('format') == PLAN_FORMAT and saved.get('status') == 'ready', 'A successful plan in the current format is required')
        require(saved['endpoints'] == endpoints and saved['cwd'] == str(args.cwd.resolve()), 'Plan endpoints or dbtalk directory changed')
        require(saved['database_identities'] == identities, 'DSN variables now resolve to different database endpoints')
        require(saved['migration_state'] == migration_state and saved['migration_hash'] == migration_hash, 'Database migration version changed since plan')
    selector = saved['project_selector'] if saved else selector_from_args(args)
    ids, conditions, data, hashes = load_scope(databases, metadata, selector, saved['project_ids'] if saved else None, saved['dependency_ids'] if saved else None)
    report = {
        'format': PLAN_FORMAT,
        'observed_at': datetime.now(timezone.utc).isoformat(),
        'project_selector': selector,
        'project_ids': ids,
        'endpoints': endpoints,
        'database_identities': identities,
        'cwd': str(args.cwd.resolve()),
        'migration_state': migration_state,
        'migration_hash': migration_hash,
        'before': {side: table_hashes(tables) for side, tables in data.items()},
        'before_rows': data,
        'differences': row_differences(data['left'], data['right'], keys),
        'counts_before': {side: {table: len(rows) for table, rows in tables.items()} for side, tables in data.items()},
        'environment_config_policy': 'preserve_per_database',
        'credential_policy': 'reencrypt_per_database',
    }
    if args.command == 'verify':
        codecs = load_codecs(key_sources, data, required=False)
        left_hashes = logical_table_hashes(data['left'], 'left', codecs)
        right_hashes = logical_table_hashes(data['right'], 'right', codecs)
        different = [table for table in sorted(data['left']) if left_hashes[table] != right_hashes[table]]
        preserved_diff = [table for table in different if table in PRESERVE_SIDE_TABLES]
        unexpected_diff = [table for table in different if table not in PRESERVE_SIDE_TABLES]
        creds_summary = {
            side: check_credentials_for_side(side, data[side].get('repository_credential', []), codecs)
            for side in SIDES
        }
        report['identical'] = not different
        report['business_identical'] = not unexpected_diff
        report['different_tables'] = different
        report['preserved_different_tables'] = preserved_diff
        report['unexpected_different_tables'] = unexpected_diff
        report['credentials_decrypted'] = creds_summary
        write_report(args.output, report)
        return (0 if report['business_identical'] else 2), summarize_verify(report, args.output, creds_summary)
    codecs = load_codecs(key_sources, data, required=True)
    if saved:
        require(
            all(table_hashes(saved['before_rows'][side]) == saved['before'][side] for side in SIDES)
            and all(table_hashes(saved['merged_rows_by_side'][side]) == saved['expected_by_side'][side] for side in SIDES),
            'Plan rows do not match plan fingerprints',
        )
        states = {side: classify_state(report['before'][side], saved['before'][side], saved['expected_by_side'][side]) for side in SIDES}
        committed = [side for side in SIDES if states[side] == 'expected']
        merged_by_side = copy.deepcopy(saved['merged_rows_by_side'])
        mapping, decisions = saved['id_mapping'], saved['decisions']
        if not committed:
            merged, mapping, decisions, credential_winners = merge_project(data, keys, codecs)
            recomputed = merged_rows_by_side(data, merged, credential_winners, mapping, codecs)
            require(
                all(logical_table_hashes(recomputed[side], side, codecs) == logical_table_hashes(saved['merged_rows_by_side'][side], side, codecs) for side in SIDES),
                'Recomputed merge differs from reviewed plan',
            )
    else:
        report.update({'status': 'blocked', 'blocker': 'Plan validation has not completed'})
        write_report(args.output, report)
        try:
            merged, mapping, decisions, credential_winners = merge_project(data, keys, codecs)
            merged_by_side = merged_rows_by_side(data, merged, credential_winners, mapping, codecs)
        except MergeError as error:
            report.update({'status': 'blocked', 'blocker': str(error)})
            write_report(args.output, report)
            raise
    try:
        inherited, removed, removed_by_side = audit(databases, data, merged_by_side, mapping, conditions)
    except MergeError as error:
        if not saved:
            report.update({'status': 'blocked', 'blocker': str(error)})
            write_report(args.output, report)
        raise
    if not saved:
        report.pop('blocker', None)
        report.update({
            'status': 'ready',
            'expected_by_side': {side: table_hashes(merged_by_side[side]) for side in SIDES},
            'merged_rows_by_side': merged_by_side,
            'changes_by_side': {side: row_differences(data[side], merged_by_side[side], keys) for side in SIDES},
            'dependency_ids': {table: sorted({row['id'] for tables in data.values() for row in tables.get(table, [])}) for table in GLOBAL_TABLES},
            'counts_after_by_side': {side: {table: len(rows) for table, rows in tables.items()} for side, tables in merged_by_side.items()},
            'id_mapping': mapping,
            'decisions': decisions,
            'inherited_missing_references': inherited,
            'removed_ids_by_side': {side: sorted(values) for side, values in removed_by_side.items()},
        })
        write_report(args.output, report)
        return 0, summarize_plan(report, args.output)
    order = table_order(metadata, conditions)
    pending = [side for side in SIDES if states[side] != 'expected']
    journal_path = args.plan.with_suffix('.execution.json')
    journal = {'plan': str(args.plan.resolve()), 'plan_hash': fingerprint(saved), 'started_at': datetime.now(timezone.utc).isoformat(), 'sides': {side: states[side] for side in SIDES}, 'actual_rows': {}, 'verification_differences': {}}
    write_report(journal_path, journal)
    for side in pending:
        log_step(f'[apply] rehearsal {side}')
        databases[side].execute(transaction_sql(data[side], merged_by_side[side], conditions, keys, order, hashes[side], removed_by_side[side], metadata, True))
        current, current_hashes = databases[side].snapshot(conditions)
        require(current_hashes == hashes[side], f'{side}: rehearsal did not leave the original snapshot unchanged')
        journal['sides'][side] = 'rehearsed'
        write_report(journal_path, journal)
    for side in pending:
        log_step(f'[apply] commit {side}')
        databases[side].execute(transaction_sql(data[side], merged_by_side[side], conditions, keys, order, hashes[side], removed_by_side[side], metadata, False))
        journal['sides'][side] = 'committed'
        write_report(journal_path, journal)
    for side in SIDES:
        log_step(f'[apply] read-back verify {side}')
        actual, current_hashes = databases[side].snapshot(conditions)
        journal['actual_rows'][side] = actual
        journal['verification_differences'][side] = row_differences(merged_by_side[side], actual, keys)
        write_report(journal_path, journal)
        require(table_hashes(actual) == saved['expected_by_side'][side], f'{side}: post-commit verification differs; inspect execution journal')
        journal['sides'][side] = 'verified'
        write_report(journal_path, journal)
    return 0, summarize_apply(journal, args.plan, journal_path)


def run_pipeline(args, key_sources):
    dry_run = not args.no_dry_run
    require(args.no_dry_run or not args.backup, '--backup requires --no-dry-run')
    selector = selector_from_args(args)
    slug = selector_slug(selector)
    work_dir = Path(args.work_dir)
    plan_path = work_dir / f'{slug}.plan.json'
    verify_path = work_dir / f'{slug}.verify.json'
    total_steps = 2 if dry_run else (6 if args.backup else 5)
    step = 0

    def advance(label):
        nonlocal step
        step += 1
        log_step(f'[{step}/{total_steps}] {label}')

    pipeline_result = {
        'command': 'run',
        'mode': 'dry_run' if dry_run else 'apply',
        'work_dir': str(work_dir),
    }

    advance('Preflight check')
    preflight = run_preflight(args, key_sources)
    pipeline_result['check'] = preflight
    migratable_codes = {'migration_mismatch', 'migration_behind_repo'}
    blocking = [
        b for b in preflight['blockers']
        if not (not dry_run and b['code'] in migratable_codes and preflight['needs_migration'])
    ]
    if blocking:
        pipeline_result['status'] = 'blocked'
        pipeline_result['blockers'] = blocking
        return 1, pipeline_result

    backed_up = False
    if not dry_run:
        will_migrate = bool(preflight['needs_migration'])
        if args.backup and will_migrate:
            advance('Backup both databases')
            backup_args = argparse.Namespace(**vars(args), output_dir=work_dir / 'backups', tag=None)
            pipeline_result['backup'] = run_backup(backup_args)
            backed_up = True

        if will_migrate:
            advance(f'Migrate lagging database(s): {", ".join(preflight["needs_migration"])}')
            migrated = {}
            for side in preflight['needs_migration']:
                migrated[side] = migrate_database(side, getattr(args, f'{side}_dsn_env'), args.cwd, key_sources[side])
            pipeline_result['migrate'] = {'status': 'ok', 'sides': migrated}
        else:
            advance('Schema migrations already aligned')
            pipeline_result['migrate'] = {'status': 'skipped', 'reason': 'already_aligned'}

    advance(f'Generate merge plan -> {plan_path}')
    plan_args = argparse.Namespace(**vars(args))
    plan_args.command = 'plan'
    plan_args.output = plan_path
    plan_code, plan_summary = execute_command(plan_args)
    pipeline_result['plan'] = plan_summary
    if plan_code != 0:
        pipeline_result['status'] = 'blocked'
        return plan_code, pipeline_result
    if dry_run:
        pipeline_result['status'] = 'ready'
        return 0, pipeline_result

    if args.backup and not backed_up:
        advance('Backup both databases')
        backup_args = argparse.Namespace(**vars(args), output_dir=work_dir / 'backups', tag=None)
        pipeline_result['backup'] = run_backup(backup_args)

    advance(f'Apply merge plan <- {plan_path}')
    apply_args = argparse.Namespace(**vars(args))
    apply_args.command = 'apply'
    apply_args.plan = plan_path
    apply_code, apply_summary = execute_command(apply_args)
    pipeline_result['apply'] = apply_summary
    if apply_code != 0:
        pipeline_result['status'] = 'failed'
        return apply_code, pipeline_result

    advance(f'Verify merged state & credentials -> {verify_path}')
    verify_args = argparse.Namespace(**vars(args))
    verify_args.command = 'verify'
    verify_args.output = verify_path
    verify_code, verify_summary = execute_command(verify_args)
    pipeline_result['verify'] = verify_summary
    pipeline_result['status'] = 'ok' if verify_code == 0 else 'different'
    return verify_code, pipeline_result


def run_command(args):
    code, _ = execute_command(args)
    return code


def classify_state(current, before, expected):
    if current == expected:
        return 'expected'
    require(current == before, 'Data changed since plan; generate a new plan instead of overwriting it')
    return 'before'


def row_differences(left, right, keys):
    changes = []
    for table in sorted(left.keys() | right.keys()):
        sources = [{tuple(row[field] for field in keys[table]): row for row in tables.get(table, [])} for tables in (left, right)]
        for key in sorted(sources[0].keys() | sources[1].keys(), key=encode):
            previous, following = sources[0].get(key), sources[1].get(key)
            if previous == following:
                continue
            fields = sorted(field for field in (previous or {}).keys() | (following or {}).keys() if previous is None or following is None or previous.get(field) != following.get(field))
            changes.append({'table': table, 'key': dict(zip(keys[table], key)), 'operation': 'insert' if previous is None else 'delete' if following is None else 'update', 'fields': fields, 'before': previous, 'after': following})
    return changes


def _format_ops(ops):
    if not ops:
        return '无变更'
    return ', '.join(f'{op}={count}' for op, count in sorted(ops.items()))


def _format_blockers(blockers):
    lines = ['  阻塞项:']
    for item in blockers:
        lines.append(f'    - [{item.get("code", "unknown")}] ({item.get("side", "unknown")}): {item.get("message", "")}')
        if item.get('action'):
            lines.append(f'      建议: {item["action"]}')
    return lines


def _format_check_lines(summary, include_blockers=True):
    latest = summary.get('repo_latest_migration')
    latest_text = str(latest) if latest is not None else '未知'
    lines = [f'[check] 状态: {summary.get("status")} | 仓库最新迁移: {latest_text}']
    for side in SIDES:
        info = summary.get('sides', {}).get(side)
        if not info:
            continue
        parts = []
        target = info.get('target')
        if target:
            port = f':{target["port"]}' if target.get('port') else ''
            db_name = f'/{target["database"]}' if target.get('database') else ''
            parts.append(f'{target.get("host", "")}{port}{db_name}')
        migration = info.get('migration')
        if migration:
            state = 'dirty' if migration.get('dirty') else 'clean'
            parts.append(f'迁移 v{migration.get("version")} ({state})')
        creds = info.get('credentials')
        if creds:
            parts.append(f'凭据 {creds.get("decrypted", 0)}/{creds.get("encrypted", 0)} 解密成功 (失败 {creds.get("failed", 0)})')
        counts = info.get('counts')
        if counts:
            count_parts = [f'project={counts.get("project", 0)}', f'pipeline_run={counts.get("pipeline_run", 0)}']
            if 'registry_artifact' in counts:
                count_parts.append(f'registry_artifact={counts["registry_artifact"]}')
            if 'pipeline_run_output' in counts:
                count_parts.append(f'pipeline_run_output={counts["pipeline_run_output"]}')
            parts.append(', '.join(count_parts))
        suffix = f' | {" | ".join(parts)}' if parts else ''
        lines.append(f'  {side} ({info.get("dsn_env", "")}): {info.get("status", "unknown")}{suffix}')
    if include_blockers and summary.get('blockers'):
        lines.extend(_format_blockers(summary['blockers']))
    return lines


def _format_backup_lines(summary):
    lines = [f'[backup] 状态: {summary.get("status")}']
    for side in SIDES:
        item = summary.get('backups', {}).get(side)
        if item:
            lines.append(f'  {side}: {item.get("path")} ({item.get("bytes", 0)} bytes)')
    return lines


def _format_migrate_lines(summary):
    status = summary.get('status')
    if status == 'skipped':
        return [f'[migrate] 状态: skipped (原因: {summary.get("reason", "")})']
    lines = [f'[migrate] 状态: {status}']
    for side, info in summary.get('sides', {}).items():
        lines.append(f'  {side}: {info.get("before", "")} -> {info.get("after", "")}')
    return lines


def _format_plan_lines(summary):
    removed = summary.get('removed_ids_count', {})
    lines = [
        f'[plan] 状态: {summary.get("status")} | 项目数: {summary.get("projects", 0)} | '
        f'表总数: {summary.get("total_tables", 0)} | 有变更表: {summary.get("changed_table_count", 0)} | '
        f'ID 重映射: {summary.get("id_mapping_count", 0)} | '
        f'清理孤立 ID: left={removed.get("left", 0)}, right={removed.get("right", 0)}',
        f'  方案文件: {summary.get("plan_path")}',
    ]
    changed = summary.get('changed_tables', {})
    if changed:
        lines.append('  变更表详情:')
        for table, sides in changed.items():
            left = sides.get('left', {})
            right = sides.get('right', {})
            lines.append(
                f'    - {table}: '
                f'left {left.get("before", 0)}->{left.get("after", 0)} ({_format_ops(left.get("ops"))}); '
                f'right {right.get("before", 0)}->{right.get("after", 0)} ({_format_ops(right.get("ops"))})'
            )
    else:
        lines.append('  变更表详情: 无变更')
    preserved = summary.get('preserved_tables_changes', {})
    if preserved:
        preserved_text = ', '.join(
            f'{table} (left={counts.get("left", 0)}, right={counts.get("right", 0)})'
            for table, counts in preserved.items()
        )
        lines.append(f'  按库保留表变更: {preserved_text}')
    return lines


def _format_apply_lines(summary):
    sides = summary.get('sides', {})
    diffs = summary.get('verification_differences_count', {})
    side_text = ', '.join(
        f'{side}={sides.get(side, "unknown")} (差异 {diffs.get(side, 0)})'
        for side in SIDES if side in sides
    )
    return [
        f'[apply] 状态: {summary.get("status")}',
        f'  方案文件: {summary.get("plan_path")}',
        f'  执行记录: {summary.get("execution_path")}',
        f'  核验结果: {side_text}',
    ]


def _format_verify_lines(summary):
    identical_text = '是' if summary.get('business_identical') else '否'
    unexpected = summary.get('unexpected_different_tables', [])
    preserved = summary.get('preserved_different_tables', [])
    creds = summary.get('credentials_decrypted', {})
    creds_text = ', '.join(
        f'{side} {creds[side].get("decrypted", 0)}/{creds[side].get("encrypted", 0)} (失败 {creds[side].get("failed", 0)})'
        for side in SIDES if side in creds
    )
    return [
        f'[verify] 状态: {summary.get("status")} | 业务表一致: {identical_text} '
        f'({summary.get("business_tables_identical", 0)}/{summary.get("total_tables", 0)})',
        f'  核验报告: {summary.get("verify_path")}',
        f'  非预期差异表: {", ".join(unexpected) if unexpected else "无"}',
        f'  按库保留差异表: {", ".join(preserved) if preserved else "无"}',
        f'  凭据解密: {creds_text}',
    ]


def _format_run_lines(summary):
    lines = [f'[run] 模式: {summary.get("mode")} | 状态: {summary.get("status")} | 工作目录: {summary.get("work_dir")}']
    if 'check' in summary:
        lines.extend(_format_check_lines(summary['check'], include_blockers=False))
    if summary.get('blockers'):
        lines.extend(_format_blockers(summary['blockers']))
    for key, formatter in (
        ('backup', _format_backup_lines),
        ('migrate', _format_migrate_lines),
        ('plan', _format_plan_lines),
        ('apply', _format_apply_lines),
        ('verify', _format_verify_lines),
    ):
        if key in summary:
            lines.extend(formatter(summary[key]))
    return lines


_TEXT_FORMATTERS = {
    'check': _format_check_lines,
    'backup': _format_backup_lines,
    'plan': _format_plan_lines,
    'apply': _format_apply_lines,
    'verify': _format_verify_lines,
    'run': _format_run_lines,
}


def format_summary_text(summary):
    formatter = _TEXT_FORMATTERS.get(summary.get('command'))
    if formatter is None:
        return json.dumps(summary, ensure_ascii=False, indent=2)
    return '\n'.join(formatter(summary))


def format_error_output(command, message, as_json):
    if as_json:
        return json.dumps({'command': command, 'status': 'blocked', 'message': message}, ensure_ascii=False, indent=2)
    return f'[{command}] 状态: blocked\n  原因: {message}'


def main(argv=None):
    args = options_parser().parse_args(argv)
    as_json = getattr(args, 'json', False)
    try:
        result, summary = execute_command(args)
        output = json.dumps(summary, ensure_ascii=False, indent=2) if as_json else format_summary_text(summary)
        print(output)
        return result
    except MergeError as error:
        print(format_error_output(args.command, str(error), as_json), file=sys.stderr)
        return 1
    except (OSError, ValueError, KeyError, TypeError):
        print(format_error_output(args.command, 'Invalid input, report or database response; details suppressed to protect secrets', as_json), file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
