from contextlib import redirect_stderr, redirect_stdout
import copy
import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

from cryptography.fernet import Fernet

sys.path.insert(0, str(Path(__file__).resolve().parent))
import merge_orbit_databases as merge


OLDER = '2026-01-01T00:00:00+00:00'
NEWER = '2026-02-01T00:00:00+00:00'
NEWEST = '2026-03-01T00:00:00+00:00'

ALL_TABLES = [
    'project',
    'project_member',
    'environment',
    'environment_access',
    'environment_node_access',
    'environment_credential',
    'repository_credential',
    'artifact_registry',
    'repository',
    'application',
    'version',
    'version_component',
    'version_component_env',
    'version_component_mount',
    'gateway_config',
    'gateway_acme_profile_version',
    'service',
    'service_env',
    'service_component',
    'service_component_env',
    'service_component_mount',
    'service_component_endpoint',
    'deployment',
    'route',
    'deployment_dialogue_conversation',
    'deployment_dialogue_message',
    'pipeline',
    'pipeline_stage',
    'pipeline_stage_reference',
    'pipeline_stage_registry',
    'pipeline_snapshot',
    'pipeline_run',
    'pipeline_stage_run',
    'pipeline_run_archive',
    'pipeline_run_version_binding',
    'registry_artifact',
    'pipeline_run_output',
    'background_task',
]


def fixture():
    tables = {name: [] for name in ALL_TABLES}
    tables['project'] = [{'id': 'proj-1', 'name': 'Demo', 'code': 'demo', 'is_active': True, 'created_at': OLDER, 'updated_at': OLDER}]
    keys = {name: ['id'] for name in ALL_TABLES}
    keys['project_member'] = ['project_id', 'user_id']
    keys['environment_node_access'] = ['environment_id', 'node_id']
    keys['version_component_env'] = ['component_id', 'env_key']
    keys['version_component_mount'] = ['component_id', 'position']
    keys['gateway_config'] = ['application_id']
    keys['gateway_acme_profile_version'] = ['application_id', 'profile']
    keys['service_env'] = ['service_id', 'env_key']
    keys['service_component_env'] = ['service_component_id', 'env_key']
    keys['pipeline_stage_registry'] = ['stage_id', 'registry_id']
    keys['pipeline_run_archive'] = ['pipeline_run_id']
    keys['pipeline_run_version_binding'] = ['pipeline_run_id']
    return {'left': copy.deepcopy(tables), 'right': copy.deepcopy(tables)}, keys


def full_metadata():
    columns = []
    project_scoped = {'project_member', 'environment', 'application', 'service', 'deployment', 'route', 'deployment_dialogue_conversation', 'pipeline_snapshot', 'pipeline_run', 'registry_artifact', 'pipeline_run_output'}
    for table in ALL_TABLES:
        if table == 'environment_node_access':
            columns.extend([
                {'table_name': table, 'column_name': 'environment_id', 'is_generated': 'NEVER', 'is_identity': 'NO'},
                {'table_name': table, 'column_name': 'node_id', 'is_generated': 'NEVER', 'is_identity': 'NO'},
                {'table_name': table, 'column_name': 'access_id', 'is_generated': 'NEVER', 'is_identity': 'NO'},
            ])
        else:
            columns.append({'table_name': table, 'column_name': 'id', 'is_generated': 'NEVER', 'is_identity': 'NO'})
        if table in project_scoped or table in ('repository', 'repository_credential', 'pipeline', 'pipeline_stage'):
            columns.append({'table_name': table, 'column_name': 'project_id', 'is_generated': 'NEVER', 'is_identity': 'NO'})
        if table == 'environment_access':
            columns.append({'table_name': table, 'column_name': 'environment_id', 'is_generated': 'NEVER', 'is_identity': 'NO'})
        if table == 'environment_credential':
            columns.append({'table_name': table, 'column_name': 'access_id', 'is_generated': 'NEVER', 'is_identity': 'NO'})
    constraints = [
        {
            'table_name': table,
            'kind': 'p',
            'columns': ['environment_id', 'node_id'] if table == 'environment_node_access' else ['id'],
            'target': None,
            'definition': '',
        }
        for table in ALL_TABLES
    ]
    constraints.extend([
        {'table_name': 'environment_access', 'kind': 'f', 'columns': ['environment_id'], 'target': 'environment', 'definition': ''},
        {'table_name': 'environment_node_access', 'kind': 'f', 'columns': ['environment_id'], 'target': 'environment', 'definition': ''},
        {'table_name': 'environment_node_access', 'kind': 'f', 'columns': ['access_id'], 'target': 'environment_access', 'definition': ''},
        {'table_name': 'environment_credential', 'kind': 'f', 'columns': ['access_id'], 'target': 'environment_access', 'definition': ''},
        {'table_name': 'artifact_registry', 'kind': 'f', 'columns': ['credential_id'], 'target': 'repository_credential', 'definition': ''},
        {'table_name': 'repository', 'kind': 'f', 'columns': ['git_credential_id'], 'target': 'repository_credential', 'definition': ''},
        {'table_name': 'pipeline_stage', 'kind': 'f', 'columns': ['pipeline_id'], 'target': 'pipeline', 'definition': ''},
        {'table_name': 'pipeline_stage_reference', 'kind': 'f', 'columns': ['pipeline_id'], 'target': 'pipeline', 'definition': ''},
        {'table_name': 'pipeline_stage_registry', 'kind': 'f', 'columns': ['stage_id'], 'target': 'pipeline_stage', 'definition': ''},
        {'table_name': 'pipeline_stage_registry', 'kind': 'f', 'columns': ['registry_id'], 'target': 'artifact_registry', 'definition': ''},
        {'table_name': 'pipeline_run_archive', 'kind': 'f', 'columns': ['pipeline_run_id'], 'target': 'pipeline_run', 'definition': ''},
        {'table_name': 'registry_artifact', 'kind': 'f', 'columns': ['artifact_registry_id'], 'target': 'artifact_registry', 'definition': ''},
        {'table_name': 'pipeline_run_output', 'kind': 'f', 'columns': ['source_output_id'], 'target': 'pipeline_run_output', 'definition': ''},
    ])
    return {'columns': columns, 'constraints': constraints}


class MergeOrbitDatabasesTests(unittest.TestCase):
    def test_select_projects_supports_all_and_single_sided(self):
        projects = {
            'left': [{'id': 'p1', 'code': 'alpha', 'name': 'Alpha'}, {'id': 'p2', 'code': 'beta', 'name': 'Beta'}],
            'right': [{'id': 'p1', 'code': 'alpha', 'name': 'Alpha'}, {'id': 'p3', 'code': 'gamma', 'name': 'Gamma'}],
        }
        self.assertEqual(merge.select_projects(projects, 'all', None), {'p1', 'p2', 'p3'})
        self.assertEqual(merge.select_projects(projects, 'code', 'beta'), {'p2'})
        self.assertEqual(merge.select_projects(projects, 'name', 'Gamma'), {'p3'})
        with self.assertRaises(merge.MergeError):
            merge.select_projects(projects, 'code', 'missing')

    def test_scopes_classifies_all_ci_and_cd_tables_including_zero_projects(self):
        metadata = full_metadata()
        conditions = merge.scopes(metadata, {'proj-1'})
        self.assertEqual(conditions['artifact_registry'], 'true')
        self.assertIn('project_id IS NULL', conditions['repository'])
        self.assertIn('project_id IS NULL', conditions['repository_credential'])
        self.assertIn("kind='template' AND project_id IS NULL", conditions['pipeline'])
        self.assertIn("kind='template' AND project_id IS NULL AND pipeline_id IS NULL", conditions['pipeline_stage'])
        self.assertIn('pipeline_id IN', conditions['pipeline_stage_reference'])
        self.assertIn('pipeline_stage_registry', conditions)
        self.assertIn('stage_id IN', conditions['pipeline_stage_registry'])
        self.assertIn('pipeline_run_id IN', conditions['pipeline_run_archive'])
        self.assertIn('project_id IN', conditions['registry_artifact'])
        self.assertIn('pipeline_run_id IN', conditions['pipeline_run_output'])
        self.assertIn('environment_id IN (SELECT id FROM public.environment WHERE', conditions['environment_access'])
        self.assertIn('environment_id IN (SELECT id FROM public.environment WHERE', conditions['environment_node_access'])
        self.assertIn('access_id IN (SELECT id FROM public.environment_access WHERE environment_id IN', conditions['environment_credential'])

        global_only = merge.scopes(metadata, set())
        self.assertEqual(global_only['project'], 'false')
        self.assertEqual(global_only['environment_access'], 'false')
        self.assertEqual(global_only['environment_node_access'], 'false')
        self.assertEqual(global_only['environment_credential'], 'false')
        self.assertEqual(global_only['artifact_registry'], 'true')
        self.assertEqual(global_only['repository'], 'project_id IS NULL')
        self.assertEqual(global_only['pipeline'], "kind='template' AND project_id IS NULL")

    def test_artifact_registry_and_ci_references_merge_by_updated_at(self):
        data, keys = fixture()
        key_left, key_right = Fernet.generate_key().decode(), Fernet.generate_key().decode()
        codecs = {'left': Fernet(key_left.encode()), 'right': Fernet(key_right.encode())}
        for side, cred_id, reg_id, repo_id, host, updated in (
            ('left', 'cred-L', 'reg-L', 'repo-L', 'old.registry.local', OLDER),
            ('right', 'cred-R', 'reg-R', 'repo-R', 'new.registry.local', NEWER),
        ):
            data[side]['repository_credential'] = [{
                'id': cred_id, 'project_id': None, 'name': 'reg-auth', 'type': 'registry', 'subtype': '',
                'encrypted_data': codecs[side].encrypt(f'user:{side}-token'.encode()).decode(),
                'revision': 1, 'created_at': OLDER, 'updated_at': updated,
            }]
            data[side]['artifact_registry'] = [{
                'id': reg_id, 'name': 'main-registry', 'host': host, 'namespace': 'orbit',
                'credential_id': cred_id, 'created_at': OLDER, 'updated_at': updated,
            }]
            data[side]['repository'] = [{
                'id': repo_id, 'project_id': None, 'name': 'API', 'code': 'api',
                'repository_type': 'remote_git', 'repository_url': 'https://example.com/api.git',
                'git_credential_id': None, 'variable_overrides': '[]', 'default_branch': 'main',
                'created_at': OLDER, 'updated_at': updated,
            }]
            data[side]['pipeline'] = [{
                'id': 'pipe-' + side, 'project_id': 'proj-1', 'kind': 'application',
                'source_pipeline_id': None, 'application_id': None, 'repository_id': repo_id,
                'fixed_version_id': None, 'name': 'build-api', 'version': 1,
                'created_at': OLDER, 'updated_at': updated,
            }]
            data[side]['pipeline_stage'] = [{
                'id': 'stage-' + side, 'project_id': 'proj-1', 'kind': 'application',
                'pipeline_id': 'pipe-' + side, 'name': 'build',
                'artifacts': json.dumps([{'name': 'img', 'collector': 'docker_image', 'registry_id': reg_id}]),
                'created_at': OLDER, 'updated_at': updated,
            }]
            data[side]['pipeline_stage_registry'] = [{'stage_id': 'stage-' + side, 'registry_id': reg_id}]
        data['left']['pipeline_run'] = [{
            'id': 'run-L', 'project_id': 'proj-1', 'repository_id': 'repo-L', 'snapshot_id': 'snap-L',
            'pipeline_id': 'pipe-left', 'pipeline_version': 1, 'status': 'ran_to_completion',
            'environment_id': 'env-L', 'ssh_credential_id': None, 'created_at': OLDER, 'finished_at': OLDER,
        }]
        data['left']['pipeline_snapshot'] = [{
            'id': 'snap-L', 'project_id': 'proj-1', 'pipeline_id': 'pipe-left', 'pipeline_version': 1,
            'repository_id': 'repo-L', 'stages_snapshot': json.dumps([{'id': 'stage-left', 'artifacts': [{'registry_id': 'reg-L'}]}]),
            'created_at': OLDER,
        }]
        data['left']['pipeline_run_archive'] = [{
            'pipeline_run_id': 'run-L',
            'targets': json.dumps([{'stage_id': 'stage-left', 'registry_id': 'reg-L', 'credential_id': 'cred-L'}]),
        }]
        data['left']['registry_artifact'] = [{
            'id': 'art-L', 'project_id': 'proj-1', 'pipeline_run_id': 'run-L', 'repository_id': 'repo-L',
            'pipeline_id': 'pipe-left', 'pipeline_stage_id': 'stage-left',
            'name': 'img', 'artifact_registry_id': 'reg-L', 'created_at': OLDER,
        }]
        data['left']['pipeline_run_output'] = [{
            'id': 'out-L', 'project_id': 'proj-1', 'pipeline_run_id': 'run-L', 'repository_id': 'repo-L',
            'pipeline_id': 'pipe-left', 'pipeline_stage_id': 'stage-left', 'collector': 'command',
            'name': 'commit', 'source_output_id': None, 'created_at': OLDER,
        }]

        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys, codecs)
        by_side = merge.merged_rows_by_side(data, merged, cred_winners, mapping, codecs)

        self.assertEqual(mapping['reg-L'], 'reg-R')
        self.assertEqual(mapping['cred-L'], 'cred-R')
        self.assertEqual(mapping['repo-L'], 'repo-R')
        self.assertEqual(merged['artifact_registry'][0]['host'], 'new.registry.local')
        self.assertEqual(merged['registry_artifact'][0]['artifact_registry_id'], 'reg-R')
        self.assertEqual(merged['pipeline_run_output'][0]['repository_id'], 'repo-R')
        archive_targets = json.loads(merged['pipeline_run_archive'][0]['targets'])
        self.assertEqual(archive_targets[0]['registry_id'], 'reg-R')
        self.assertEqual(archive_targets[0]['credential_id'], 'cred-R')
        # Re-encrypted per side with each DB's own Fernet key.
        self.assertEqual(codecs['right'].decrypt(by_side['right']['repository_credential'][0]['encrypted_data'].encode()).decode(), 'user:right-token')
        self.assertEqual(codecs['left'].decrypt(by_side['left']['repository_credential'][0]['encrypted_data'].encode()).decode(), 'user:right-token')
        self.assertNotEqual(by_side['left']['repository_credential'][0]['encrypted_data'], by_side['right']['repository_credential'][0]['encrypted_data'])

    def test_equal_time_credentials_with_same_plaintext_under_different_keys_do_not_conflict(self):
        data, keys = fixture()
        key_left, key_right = Fernet.generate_key().decode(), Fernet.generate_key().decode()
        codecs = {'left': Fernet(key_left.encode()), 'right': Fernet(key_right.encode())}
        for side in merge.SIDES:
            data[side]['repository_credential'] = [{
                'id': 'cred-1', 'project_id': None, 'name': 'shared-token', 'type': 'git', 'subtype': 'github_token',
                'encrypted_data': codecs[side].encrypt(b'same-secret-value').decode(),
                'revision': 1, 'created_at': OLDER, 'updated_at': OLDER,
            }]
        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys, codecs)
        by_side = merge.merged_rows_by_side(data, merged, cred_winners, mapping, codecs)
        # Each side preserves its own existing ciphertext without churn.
        self.assertEqual(by_side['left']['repository_credential'][0]['encrypted_data'], data['left']['repository_credential'][0]['encrypted_data'])
        self.assertEqual(by_side['right']['repository_credential'][0]['encrypted_data'], data['right']['repository_credential'][0]['encrypted_data'])
        self.assertEqual(decisions, [])

    def test_equal_time_credentials_with_different_plaintext_fail_without_leaking_secret(self):
        data, keys = fixture()
        key_left, key_right = Fernet.generate_key().decode(), Fernet.generate_key().decode()
        codecs = {'left': Fernet(key_left.encode()), 'right': Fernet(key_right.encode())}
        for side in merge.SIDES:
            data[side]['repository_credential'] = [{
                'id': 'cred-1', 'project_id': None, 'name': 'shared-token', 'type': 'git', 'subtype': 'github_token',
                'encrypted_data': codecs[side].encrypt(f'{side}-top-secret'.encode()).decode(),
                'revision': 1, 'created_at': OLDER, 'updated_at': OLDER,
            }]
        with self.assertRaisesRegex(merge.MergeError, 'Equal-time conflict') as failure:
            merge.merge_project(data, keys, codecs)
        self.assertNotIn('top-secret', str(failure.exception))

    def test_pipeline_parent_owns_stages_and_deleted_stage_is_not_resurrected(self):
        data, keys = fixture()
        data['left']['pipeline'] = [{'id': 'pipe-1', 'project_id': 'proj-1', 'kind': 'application', 'name': 'ci', 'updated_at': OLDER}]
        data['left']['pipeline_stage'] = [
            {'id': 'stage-build', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'build', 'updated_at': OLDER},
            {'id': 'stage-deleted', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'lint', 'updated_at': OLDER},
        ]
        data['left']['pipeline_run'] = [{'id': 'run-1', 'project_id': 'proj-1', 'repository_id': 'repo-1', 'snapshot_id': 'snap-1', 'pipeline_id': 'pipe-1', 'pipeline_version': 1, 'status': 'ran_to_completion', 'created_at': OLDER}]
        data['left']['pipeline_stage_run'] = [{'id': 'sr-1', 'pipeline_run_id': 'run-1', 'stage_id': 'stage-deleted', 'stage_name': 'lint', 'status': 'ran_to_completion'}]
        data['left']['pipeline_snapshot'] = [{'id': 'snap-1', 'project_id': 'proj-1', 'pipeline_id': 'pipe-1', 'pipeline_version': 1, 'repository_id': 'repo-1', 'stages_snapshot': json.dumps([{'id': 'stage-deleted'}]), 'created_at': OLDER}]

        data['right']['pipeline'] = [{'id': 'pipe-1', 'project_id': 'proj-1', 'kind': 'application', 'name': 'ci', 'updated_at': NEWER}]
        data['right']['pipeline_stage'] = [
            {'id': 'stage-build', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'build', 'updated_at': NEWER},
        ]
        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys)
        self.assertEqual([row['id'] for row in merged['pipeline_stage']], ['stage-build'])
        # Historical stage run referencing deleted stage is kept intact.
        self.assertEqual([row['stage_id'] for row in merged['pipeline_stage_run']], ['stage-deleted'])

    def test_template_pipeline_stage_and_references_merge_and_remap(self):
        data, keys = fixture()
        for side, tpl_stage_id, tpl_pipe_id, ref_id, updated in (
            ('left', 'ts-L', 'tp-L', 'ref-L', OLDER),
            ('right', 'ts-R', 'tp-R', 'ref-R', NEWER),
        ):
            data[side]['pipeline_stage'] = [
                {'id': tpl_stage_id, 'project_id': None, 'kind': 'template', 'pipeline_id': None, 'name': 'docker-build', 'updated_at': updated},
            ]
            data[side]['pipeline'] = [
                {'id': tpl_pipe_id, 'project_id': None, 'kind': 'template', 'name': 'standard-go', 'updated_at': updated},
                {'id': 'app-pipe-' + side, 'project_id': 'proj-1', 'kind': 'application', 'source_pipeline_id': tpl_pipe_id, 'name': 'service-ci', 'updated_at': updated},
            ]
            data[side]['pipeline_stage_reference'] = [
                {'id': ref_id, 'pipeline_id': tpl_pipe_id, 'source_template_stage_id': tpl_stage_id, 'name': 'build', 'updated_at': updated},
            ]
        # Left also had an extra reference that right deleted.
        data['left']['pipeline_stage_reference'].append(
            {'id': 'ref-removed', 'pipeline_id': 'tp-L', 'source_template_stage_id': 'ts-L', 'name': 'obsolete', 'updated_at': OLDER},
        )
        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys)
        self.assertEqual(mapping['ts-L'], 'ts-R')
        self.assertEqual(mapping['tp-L'], 'tp-R')
        self.assertEqual([row['id'] for row in merged['pipeline_stage_reference']], ['ref-R'])
        app_pipeline = next(row for row in merged['pipeline'] if row['kind'] == 'application')
        self.assertEqual(app_pipeline['source_pipeline_id'], 'tp-R')

    def test_audit_allows_superseded_stage_in_history_and_blocks_outside_references(self):
        data, keys = fixture()
        data['left']['pipeline'] = [{'id': 'pipe-1', 'project_id': 'proj-1', 'kind': 'application', 'name': 'ci', 'updated_at': OLDER}]
        data['left']['pipeline_stage'] = [
            {'id': 'stage-keep', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'build', 'updated_at': OLDER},
            {'id': 'stage-old', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'lint', 'updated_at': OLDER},
        ]
        data['left']['pipeline_run'] = [{'id': 'run-1', 'project_id': 'proj-1', 'repository_id': 'repo-1', 'snapshot_id': 'snap-1', 'pipeline_id': 'pipe-1', 'pipeline_version': 1, 'status': 'ran_to_completion', 'created_at': OLDER}]
        data['left']['pipeline_stage_run'] = [{'id': 'sr-1', 'pipeline_run_id': 'run-1', 'stage_id': 'stage-old', 'stage_name': 'lint', 'status': 'ran_to_completion'}]
        data['left']['pipeline_snapshot'] = [{'id': 'snap-1', 'project_id': 'proj-1', 'pipeline_id': 'pipe-1', 'pipeline_version': 1, 'repository_id': 'repo-1', 'stages_snapshot': json.dumps([{'id': 'stage-old'}]), 'created_at': OLDER}]
        data['left']['repository'] = [{'id': 'repo-1', 'project_id': None, 'code': 'api', 'updated_at': OLDER}]
        data['right']['pipeline'] = [{'id': 'pipe-1', 'project_id': 'proj-1', 'kind': 'application', 'name': 'ci', 'updated_at': NEWER}]
        data['right']['pipeline_stage'] = [
            {'id': 'stage-keep', 'project_id': 'proj-1', 'kind': 'application', 'pipeline_id': 'pipe-1', 'name': 'build', 'updated_at': NEWER},
        ]
        data['right']['repository'] = [{'id': 'repo-1', 'project_id': None, 'code': 'api', 'updated_at': NEWER}]

        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys)
        by_side = merge.merged_rows_by_side(data, merged, cred_winners, mapping, {})
        conditions = {'pipeline': 'true', 'pipeline_stage': 'true', 'pipeline_run': 'true', 'pipeline_stage_run': 'true', 'pipeline_snapshot': 'true', 'repository': 'true'}

        class AuditDB:
            def __init__(self, side, outside_hits=None):
                self.side = side
                self.outside_hits = outside_hits or []
            def query(self, sql):
                if 'HAVING count(*)>0' in sql:
                    return self.outside_hits
                return [{'table_name': table, 'id': row['id']} for table, rows in data[self.side].items() for row in rows if 'id' in row]

        missing, removed_all, removed_by_side = merge.audit({'left': AuditDB('left'), 'right': AuditDB('right')}, data, by_side, mapping, conditions)
        self.assertEqual(missing, [])
        self.assertIn('stage-old', removed_by_side['left'])

        with self.assertRaisesRegex(merge.MergeError, '--all-projects'):
            merge.audit(
                {'left': AuditDB('left', outside_hits=[{'table_name': 'pipeline', 'count': 1}]), 'right': AuditDB('right')},
                data, by_side, mapping, conditions,
            )

    def test_pipeline_snapshot_deduplicates_same_version_by_created_at(self):
        data, keys = fixture()
        for side, snap_id, run_id, created in (('left', 'snap-L', 'run-L', OLDER), ('right', 'snap-R', 'run-R', NEWER)):
            data[side]['pipeline'] = [{'id': 'pipe-1', 'project_id': 'proj-1', 'kind': 'application', 'name': 'ci', 'updated_at': created}]
            data[side]['pipeline_snapshot'] = [{'id': snap_id, 'project_id': 'proj-1', 'pipeline_id': 'pipe-1', 'pipeline_version': 2, 'repository_id': 'repo-1', 'stages_snapshot': '[]', 'created_at': created}]
            data[side]['pipeline_run'] = [{'id': run_id, 'project_id': 'proj-1', 'repository_id': 'repo-1', 'snapshot_id': snap_id, 'pipeline_id': 'pipe-1', 'pipeline_version': 2, 'status': 'ran_to_completion', 'created_at': created}]
        merged, mapping, decisions, cred_winners = merge.merge_project(data, keys)
        self.assertEqual(mapping['snap-L'], 'snap-R')
        self.assertEqual([row['id'] for row in merged['pipeline_snapshot']], ['snap-R'])
        self.assertTrue(all(row['snapshot_id'] == 'snap-R' for row in merged['pipeline_run']))

    def test_self_referenced_pipeline_run_output_rows_are_ordered_parent_before_child(self):
        metadata = full_metadata()
        rows = [
            {'id': 'out-image', 'source_output_id': 'out-commit'},
            {'id': 'out-commit', 'source_output_id': None},
        ]
        ordered = merge.order_self_referenced_rows('pipeline_run_output', rows, metadata)
        self.assertEqual([row['id'] for row in ordered], ['out-commit', 'out-image'])

    def test_registry_artifact_surviving_deleted_pipeline_run_passes_audit(self):
        data, keys = fixture()
        data['left']['registry_artifact'] = [{
            'id': 'art-orphan-run', 'project_id': 'proj-1', 'artifact_registry_id': None,
            'pipeline_run_id': 'run-deleted', 'repository_id': 'repo-deleted',
            'pipeline_id': 'pipe-deleted', 'pipeline_stage_id': 'stage-deleted',
            'name': 'api', 'created_at': OLDER,
        }]
        merged, mapping, _, cred_winners = merge.merge_project(data, keys)
        by_side = merge.merged_rows_by_side(data, merged, cred_winners, mapping, {})
        conditions = {'project': 'true', 'registry_artifact': 'true'}

        class AuditDB:
            def __init__(self, side):
                self.side = side

            def query(self, sql):
                if 'HAVING count(*)>0' in sql:
                    return []
                return [{'table_name': table, 'id': row['id']} for table, rows in data[self.side].items() for row in rows if 'id' in row]

        missing, _, _ = merge.audit({'left': AuditDB('left'), 'right': AuditDB('right')}, data, by_side, mapping, conditions)
        self.assertEqual(missing, [])
        self.assertEqual([row['id'] for row in by_side['right']['registry_artifact']], ['art-orphan-run'])

    def test_transaction_sql_safely_renames_upserts_and_deletes_global_rows(self):
        metadata = full_metadata()
        keys = {'repository_credential': ['id'], 'artifact_registry': ['id']}
        before = {
            'repository_credential': [{'id': 'cred-old', 'project_id': None, 'name': 'reg-cred', 'type': 'registry'}],
            'artifact_registry': [{'id': 'reg-keep', 'name': 'main', 'credential_id': 'cred-old'}],
        }
        merged = {
            'repository_credential': [{'id': 'cred-new', 'project_id': None, 'name': 'reg-cred', 'type': 'registry'}],
            'artifact_registry': [{'id': 'reg-keep', 'name': 'main', 'credential_id': 'cred-new'}],
        }
        conditions = {'repository_credential': 'project_id IS NULL', 'artifact_registry': 'true'}
        order = ['repository_credential', 'artifact_registry']
        hashes = {'repository_credential': 'h1', 'artifact_registry': 'h2'}
        sql = merge.transaction_sql(before, merged, conditions, keys, order, hashes, {'cred-old'}, metadata, False)
        rename_pos = sql.index("UPDATE \"repository_credential\" SET \"name\"='__orbit_merge_tmp_'||id WHERE id IN ('cred-old');")
        upsert_cred_pos = sql.index('INSERT INTO "repository_credential"')
        upsert_reg_pos = sql.index('INSERT INTO "artifact_registry"')
        delete_cred_pos = sql.index('DELETE FROM "repository_credential"')
        self.assertLess(rename_pos, upsert_cred_pos)
        self.assertLess(upsert_cred_pos, upsert_reg_pos)
        self.assertLess(upsert_reg_pos, delete_cred_pos)
        self.assertNotIn('DELETE FROM "artifact_registry"', sql)

    def test_semantic_audit_catches_ci_credential_and_lineage_mismatches(self):
        tables = {
            'repository_credential': [{'id': 'cred-git', 'type': 'git'}],
            'artifact_registry': [{'id': 'reg-1', 'credential_id': 'cred-git'}],
        }
        with self.assertRaisesRegex(merge.MergeError, 'Artifact registry credential type mismatch'):
            merge.semantic_audit(tables)

    def test_migration_state_check_rejects_mismatched_or_dirty_migrations(self):
        key_left, key_right = Fernet.generate_key().decode(), Fernet.generate_key().decode()

        class MismatchedDB:
            def __init__(self, side, dsn_env, cwd):
                self.side, self.dsn_env = side, dsn_env
            def identity(self):
                return {'database_name': self.side, 'server_address': '127.0.0.1', 'server_port': 5432, 'server_started_at': OLDER, 'system_identifier': f'sys-{self.side}'}
            def query(self, sql):
                return [self.identity()]
            def migration_state(self):
                return [{'version': 64 if self.side == 'left' else 63, 'dirty': False}]

        with tempfile.TemporaryDirectory() as directory:
            args = merge.options_parser().parse_args([
                'plan', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                '--all-projects', '--output', str(Path(directory) / 'plan.json'),
            ])
            with patch.object(merge, 'Database', MismatchedDB):
                with self.assertRaisesRegex(merge.MergeError, 'Database migration versions differ'):
                    merge.run_command(args)

    def test_plan_apply_and_verify_with_different_keys_and_all_projects(self):
        data, keys = fixture()
        key_left, key_right = Fernet.generate_key().decode(), Fernet.generate_key().decode()
        codecs = {'left': Fernet(key_left.encode()), 'right': Fernet(key_right.encode())}
        data['left']['project'].append({'id': 'proj-2', 'name': 'OnlyLeft', 'code': 'only-left', 'is_active': True, 'created_at': OLDER, 'updated_at': OLDER})
        data['left']['environment'] = [
            {'id': 'env-1-L', 'project_id': 'proj-1', 'code': 'demo', 'platform': 'linux', 'gateway_application_id': None, 'workspace_root': '/left/demo', 'target_revision': 1, 'updated_at': OLDER},
            {'id': 'env-2-L', 'project_id': 'proj-2', 'code': 'only-left', 'platform': 'linux', 'gateway_application_id': None, 'workspace_root': '/left/two', 'target_revision': 1, 'updated_at': OLDER},
        ]
        data['left']['environment_access'] = [
            {'id': 'acc-1-L', 'environment_id': 'env-1-L', 'name': 'local', 'target_type': 'local', 'local_slot': 1, 'local_node_id': 'node-left', 'revision': 1, 'updated_at': OLDER},
            {'id': 'acc-2-L', 'environment_id': 'env-2-L', 'name': 'local', 'target_type': 'local', 'local_slot': 1, 'local_node_id': 'node-left', 'revision': 1, 'updated_at': OLDER},
        ]
        data['left']['environment_node_access'] = [
            {'environment_id': 'env-1-L', 'node_id': 'node-left', 'access_id': 'acc-1-L', 'updated_at': OLDER},
            {'environment_id': 'env-2-L', 'node_id': 'node-left', 'access_id': 'acc-2-L', 'updated_at': OLDER},
        ]
        data['right']['environment'] = [
            {'id': 'env-1-R', 'project_id': 'proj-1', 'code': 'demo', 'platform': 'linux', 'gateway_application_id': None, 'workspace_root': '/right/demo', 'target_revision': 2, 'updated_at': NEWER},
        ]
        data['right']['environment_access'] = [
            {'id': 'acc-1-R', 'environment_id': 'env-1-R', 'name': 'prod-ssh', 'target_type': 'ssh', 'local_slot': None, 'local_node_id': None, 'host': '10.0.0.10', 'port': 22, 'username': 'orbit', 'revision': 1, 'updated_at': NEWER},
        ]
        data['right']['environment_node_access'] = [
            {'environment_id': 'env-1-R', 'node_id': 'node-right', 'access_id': 'acc-1-R', 'updated_at': NEWER},
        ]
        data['right']['environment_credential'] = [
            {'id': 'ecred-1-R', 'access_id': 'acc-1-R', 'public_key': 'ssh-ed25519 AAAA', 'encrypted_private_key': 'enc-right', 'revision': 1, 'created_at': NEWER},
        ]
        data['right']['pipeline_run'] = [{
            'id': 'run-1-R', 'project_id': 'proj-1', 'repository_id': None, 'snapshot_id': None,
            'pipeline_id': None, 'pipeline_version': 1, 'status': 'ran_to_completion',
            'environment_id': 'env-1-R', 'environment_access_id': 'acc-1-R', 'environment_access_revision': 1,
            'environment_target_type': 'ssh', 'environment_target_revision': 2,
            'ssh_credential_id': 'ecred-1-R', 'ssh_credential_revision': 1,
            'created_at': NEWER, 'finished_at': NEWER,
        }]
        data['left']['repository_credential'] = [{
            'id': 'cred-L', 'project_id': None, 'name': 'ghcr', 'type': 'registry', 'subtype': '',
            'encrypted_data': codecs['left'].encrypt(b'user:secret-token').decode(),
            'revision': 1, 'created_at': OLDER, 'updated_at': NEWER,
        }]
        data['left']['artifact_registry'] = [{
            'id': 'reg-L', 'name': 'ghcr-main', 'host': 'ghcr.io', 'namespace': 'demo',
            'credential_id': 'cred-L', 'created_at': OLDER, 'updated_at': NEWER,
        }]
        metadata = full_metadata()
        conditions = merge.scopes(metadata, {'proj-1', 'proj-2'})
        states = copy.deepcopy(data)
        committed = []

        class FakeDatabase:
            def __init__(self, side, dsn_env, cwd):
                self.side, self.dsn_env = side, dsn_env
            def identity(self):
                return {'database_name': self.side, 'server_address': '127.0.0.1', 'server_port': 5432, 'server_started_at': OLDER, 'system_identifier': f'sys-{self.side}'}
            def migration_state(self):
                return [{'version': 64, 'dirty': False}]
            def metadata(self):
                return metadata
            def query(self, sql):
                if 'current_database()' in sql:
                    return [self.identity()]
                if 'SELECT id,name,code FROM public.project' in sql:
                    return [{'id': row['id'], 'name': row['name'], 'code': row['code']} for row in states[self.side]['project']]
                if 'HAVING count(*)>0' in sql:
                    return []
                if 'AS table_name,id FROM public.' in sql:
                    return [{'table_name': table, 'id': row['id']} for table, rows in states[self.side].items() for row in rows if 'id' in row]
                return []
            def snapshot(self, selected):
                return copy.deepcopy(states[self.side]), merge.table_hashes(states[self.side])
            def execute(self, sql):
                if "RAISE EXCEPTION 'ORBIT_MERGE_ROLLBACK'" in sql:
                    return
                committed.append(self.side)
                start = sql.index("DECLARE payload jsonb := '") + len("DECLARE payload jsonb := '")
                end = sql.index("'::jsonb; BEGIN")
                payload = json.loads(sql[start:end].replace("''", "'"))
                states[self.side] = payload

        with tempfile.TemporaryDirectory() as directory:
            plan_path = Path(directory) / 'plan.json'
            verify_path = Path(directory) / 'verify.json'
            env = {'LEFT_KEY': key_left, 'RIGHT_KEY': key_right}
            with patch.dict(os.environ, env), patch.object(merge, 'Database', FakeDatabase), patch.object(merge, 'primary_keys', return_value=keys):
                plan_args = merge.options_parser().parse_args([
                    'plan', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--left-key-env', 'LEFT_KEY', '--right-key-env', 'RIGHT_KEY',
                    '--all-projects', '--output', str(plan_path),
                ])
                self.assertEqual(merge.run_command(plan_args), 0)
                saved = json.loads(plan_path.read_text(encoding='utf-8'))
                self.assertEqual(saved['format'], 3)
                self.assertEqual(saved['status'], 'ready')
                self.assertNotIn('secret-token', plan_path.read_text(encoding='utf-8'))

                apply_args = merge.options_parser().parse_args([
                    'apply', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--left-key-env', 'LEFT_KEY', '--right-key-env', 'RIGHT_KEY',
                    '--plan', str(plan_path),
                ])
                self.assertEqual(merge.run_command(apply_args), 0)
                self.assertEqual(committed, ['left', 'right'])
                # Both DBs keep their own environment body, accesses, node bindings, and SSH credentials,
                # while remapping canonicalized environment_id locally and sharing projects/credentials.
                self.assertEqual(len(states['right']['project']), 2)
                self.assertEqual(len(states['right']['environment']), 1)
                self.assertEqual(states['right']['environment'][0]['workspace_root'], '/right/demo')
                self.assertEqual(states['left']['environment'][0]['workspace_root'], '/left/demo')
                self.assertEqual(states['left']['environment'][0]['id'], 'env-1-R')
                self.assertEqual(states['left']['environment_access'][0]['id'], 'acc-1-L')
                self.assertEqual(states['left']['environment_access'][0]['environment_id'], 'env-1-R')
                self.assertEqual(states['left']['environment_node_access'][0]['environment_id'], 'env-1-R')
                self.assertEqual(states['left']['environment_node_access'][0]['access_id'], 'acc-1-L')
                self.assertEqual(states['left']['environment_credential'], [])
                self.assertEqual([row['id'] for row in states['right']['environment_access']], ['acc-1-R'])
                self.assertEqual(states['right']['environment_credential'][0]['access_id'], 'acc-1-R')
                self.assertEqual(
                    codecs['right'].decrypt(states['right']['repository_credential'][0]['encrypted_data'].encode()).decode(),
                    'user:secret-token',
                )
                # Verify returns 0 when only preserved per-DB environment tables differ, and 2 when business tables differ.
                verify_args = merge.options_parser().parse_args([
                    'verify', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--left-key-env', 'LEFT_KEY', '--right-key-env', 'RIGHT_KEY',
                    '--all-projects', '--output', str(verify_path),
                ])
                self.assertEqual(merge.run_command(verify_args), 0)
                verify_report = json.loads(verify_path.read_text(encoding='utf-8'))
                self.assertTrue(verify_report['business_identical'])
                self.assertFalse(verify_report['identical'])
                self.assertEqual(verify_report['unexpected_different_tables'], [])
                self.assertEqual(
                    verify_report['preserved_different_tables'],
                    ['environment', 'environment_access', 'environment_credential', 'environment_node_access'],
                )
                self.assertEqual(
                    verify_report['different_tables'],
                    ['environment', 'environment_access', 'environment_credential', 'environment_node_access'],
                )

                states['right']['project'][0]['name'] = 'Drifted'
                self.assertEqual(merge.run_command(verify_args), 2)
                verify_drift = json.loads(verify_path.read_text(encoding='utf-8'))
                self.assertFalse(verify_drift['business_identical'])
                self.assertEqual(verify_drift['unexpected_different_tables'], ['project'])

    def test_query_union_chunks_long_queries_and_route_and_cross_project_artifact_pass(self):
        class RecordingDB:
            def __init__(self):
                self.queries = []

            def query(self, sql):
                self.queries.append(sql)
                return [{'sql': sql}]

        db = RecordingDB()
        rows = merge.query_union(db, ['SELECT 1 AS a', 'SELECT 2 AS a', 'SELECT 3 AS a'], max_chars=25)
        self.assertEqual(len(db.queries), 3)
        self.assertEqual(len(rows), 3)

        # Two routes in the same project sharing display name 'zot' on different domains must not collide.
        route_rows = [
            {'id': 'r1', 'project_id': 'p1', 'name': 'zot', 'protocol': 'http', 'domain': 'zot.a.test', 'path_prefix': '/', 'listen_port': None, 'updated_at': '2026-12-01T00:00:00'},
            {'id': 'r2', 'project_id': 'p1', 'name': 'zot', 'protocol': 'http', 'domain': 'zot.b.test', 'path_prefix': '/', 'listen_port': None, 'updated_at': '2026-12-01T00:00:00'},
        ]
        merged, mapping, _, _ = merge.merge_project(
            {'left': {'route': route_rows}, 'right': {'route': route_rows}},
            {'route': ['id']},
            codecs={},
        )
        self.assertEqual(mapping, {})
        self.assertEqual(len(merged['route']), 2)

        # Cross-project version_component -> registry_artifact reference is valid in Orbit.
        merge.semantic_audit({
            'application': [{'id': 'a1', 'project_id': 'p1'}],
            'version': [{'id': 'v1', 'application_id': 'a1'}],
            'version_component': [{'id': 'vc1', 'version_id': 'v1', 'artifact_id': 'art1'}],
            'pipeline_run': [{'id': 'run1', 'project_id': 'p2', 'pipeline_id': 'pl1', 'snapshot_id': 'snap1'}],
            'registry_artifact': [{'id': 'art1', 'project_id': 'p2', 'pipeline_run_id': 'run1'}],
            'pipeline_run_output': [
                {'id': 'out1', 'project_id': 'p2', 'pipeline_run_id': 'run1', 'source_output_id': None},
                {'id': 'out2', 'project_id': 'p2', 'pipeline_run_id': 'run1', 'source_output_id': 'out1'},
            ],
        })

    def test_preflight_check_key_env_file_and_run_pipeline(self):
        data, keys = fixture()
        shared_key = Fernet.generate_key().decode()
        fernet = Fernet(shared_key.encode())
        data['left']['project'].append({'id': 'proj-2', 'name': 'OnlyLeft', 'code': 'only-left', 'is_active': True, 'created_at': OLDER, 'updated_at': OLDER})
        data['left']['repository_credential'] = [{
            'id': 'cred-1', 'project_id': None, 'name': 'gitea', 'type': 'git', 'subtype': 'token',
            'encrypted_data': fernet.encrypt(b'secret-token').decode(),
            'revision': 1, 'created_at': OLDER, 'updated_at': NEWER,
        }]
        metadata = full_metadata()
        states = copy.deepcopy(data)
        versions = {'left': 65, 'right': 67}
        events = []

        class PipelineDB:
            same_id = False

            def __init__(self, side, dsn_env, cwd):
                self.side, self.dsn_env = side, dsn_env

            def identity(self):
                sys_id = 'same-sys' if self.same_id else f'sys-{self.side}'
                return {'database_name': 'pomelo_orbit', 'server_address': '127.0.0.1', 'server_port': 5432, 'server_started_at': OLDER, 'system_identifier': sys_id}

            def migration_state(self):
                return [{'version': versions[self.side], 'dirty': False}]

            def metadata(self):
                return metadata

            def query(self, sql):
                if 'AS tbl, COUNT(*)' in sql:
                    if versions[self.side] < 67:
                        for new_table in ('registry_artifact', 'pipeline_run_output', 'environment_access', 'environment_node_access'):
                            if f'public."{new_table}"' in sql:
                                raise merge.MergeError(f'relation "{new_table}" does not exist')
                        return [{'tbl': table, 'cnt': len(states[self.side].get(table, []))} for table in merge.PREFLIGHT_CORE_COUNT_TABLES]
                    return [{'tbl': table, 'cnt': len(states[self.side].get(table, []))} for table in merge.PREFLIGHT_COUNT_TABLES]
                if 'SELECT id, name, encrypted_data FROM public.repository_credential' in sql:
                    return copy.deepcopy(states[self.side].get('repository_credential', []))
                if 'SELECT id,name,code FROM public.project' in sql:
                    return [{'id': row['id'], 'name': row['name'], 'code': row['code']} for row in states[self.side]['project']]
                if 'HAVING count(*)>0' in sql:
                    return []
                if 'AS table_name,id FROM public.' in sql:
                    return [{'table_name': table, 'id': row['id']} for table, rows in states[self.side].items() for row in rows if 'id' in row]
                return []

            def snapshot(self, selected):
                return copy.deepcopy(states[self.side]), merge.table_hashes(states[self.side])

            def backup(self, output_path, database_name):
                Path(output_path).parent.mkdir(parents=True, exist_ok=True)
                Path(output_path).write_bytes(b'PGDMP')
                events.append(('backup', self.side))
                return {'path': str(output_path), 'bytes': 5}

            def execute(self, sql):
                if "RAISE EXCEPTION 'ORBIT_MERGE_ROLLBACK'" in sql:
                    events.append(('rehearsal', self.side))
                    return
                events.append(('commit', self.side))
                start = sql.index("DECLARE payload jsonb := '") + len("DECLARE payload jsonb := '")
                end = sql.index("'::jsonb; BEGIN")
                states[self.side] = json.loads(sql[start:end].replace("''", "'"))

        def fake_migrate(side, dsn_env, cwd, key_source):
            events.append(('migrate', side))
            versions[side] = 67
            return {'before': 'version=65 state=clean', 'after': 'version=67 state=clean'}

        with tempfile.TemporaryDirectory() as directory:
            cwd = Path(directory)
            (cwd / '.env').write_text(
                "DBTALK_DSN_L='postgresql+psycopg://u:p@10.0.0.1:5432/pomelo_orbit'\n"
                "DBTALK_DSN_R='postgresql+psycopg://u:p@127.0.0.1:5432/pomelo_orbit'\n",
                encoding='utf-8',
            )
            key_file = cwd / '.env.development'
            key_file.write_text(f'POMELO_ORBIT_JWT__SECRET_KEY={shared_key}\n', encoding='utf-8')
            mig_dir = cwd / 'sql' / 'migration' / 'postgres'
            mig_dir.mkdir(parents=True)
            (mig_dir / '000067_environment_multi_access.up.sql').write_text('-- stub\n', encoding='utf-8')
            work_dir = cwd / 'work'

            with (
                patch.object(merge, 'Database', PipelineDB),
                patch.object(merge, 'probe_tcp', return_value='ok'),
                patch.object(merge, 'primary_keys', return_value=keys),
                patch.object(merge, 'migrate_database', side_effect=fake_migrate),
            ):
                # 1. check flags same_instance clearly
                PipelineDB.same_id = True
                check_args = merge.options_parser().parse_args([
                    'check', '--cwd', str(cwd),
                    '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--key-env-file', str(key_file),
                ])
                code, summary = merge.execute_command(check_args)
                self.assertEqual(code, 1)
                self.assertIn('same_instance', [b['code'] for b in summary['blockers']])
                self.assertIn('migration_mismatch', [b['code'] for b in summary['blockers']])
                PipelineDB.same_id = False

                # 2. run --no-dry-run migrates lagging DBs and skips backup by default
                run_no_backup_args = merge.options_parser().parse_args([
                    'run', '--cwd', str(cwd),
                    '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--key-env-file', str(key_file),
                    '--work-dir', str(work_dir),
                    '--no-dry-run',
                ])
                code, result = merge.execute_command(run_no_backup_args)
                self.assertEqual(code, 0)
                self.assertEqual(result['status'], 'ok')
                self.assertNotIn('backup', result)
                self.assertNotIn(('backup', 'left'), events)
                self.assertLess(events.index(('migrate', 'left')), events.index(('commit', 'right')))
                self.assertNotIn(('commit', 'left'), events)
                self.assertEqual(len(states['right']['project']), 2)

                # 3. run --no-dry-run --backup backs up before writes when explicitly requested
                events.clear()
                states['right']['project'] = [row for row in states['right']['project'] if row['id'] != 'proj-2']
                versions['left'] = 65
                run_with_backup_args = merge.options_parser().parse_args([
                    'run', '--cwd', str(cwd),
                    '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--key-env-file', str(key_file),
                    '--work-dir', str(work_dir),
                    '--backup', '--no-dry-run',
                ])
                code, backup_result = merge.execute_command(run_with_backup_args)
                self.assertEqual(code, 0)
                self.assertEqual(backup_result['backup']['status'], 'ok')
                self.assertLess(events.index(('backup', 'left')), events.index(('migrate', 'left')))
                self.assertLess(events.index(('migrate', 'left')), events.index(('commit', 'right')))

                # 4. run without --no-dry-run defaults to dry-run (check + plan with zero backups and zero commits), and rejects --backup
                events.clear()
                dry_args = merge.options_parser().parse_args([
                    'run', '--cwd', str(cwd),
                    '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--key-env-file', str(key_file),
                    '--work-dir', str(work_dir),
                ])
                code, dry_result = merge.execute_command(dry_args)
                self.assertEqual(code, 0)
                self.assertEqual(dry_result['mode'], 'dry_run')
                self.assertEqual(dry_result['status'], 'ready')
                self.assertEqual(dry_result['plan']['changed_table_count'], 0)
                self.assertEqual(events, [])

                dry_backup_args = merge.options_parser().parse_args([
                    'run', '--cwd', str(cwd),
                    '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R',
                    '--key-env-file', str(key_file),
                    '--backup',
                ])
                with self.assertRaisesRegex(merge.MergeError, '--backup requires --no-dry-run'):
                    merge.execute_command(dry_backup_args)

                for removed_flag in ('--dry-run', '--auto-migrate'):
                    with self.assertRaises(SystemExit):
                        merge.options_parser().parse_args([
                            'run', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R', removed_flag,
                        ])

    def test_main_outputs_readable_text_by_default_and_json_with_flag(self):
        sample_check = {
            'command': 'check',
            'status': 'ready',
            'repo_latest_migration': 67,
            'needs_migration': [],
            'sides': {
                'left': {
                    'dsn_env': 'DBTALK_DSN_L',
                    'status': 'ok',
                    'target': {'host': '127.0.0.1', 'port': 15432, 'database': 'pomelo_orbit'},
                    'migration': {'version': 67, 'dirty': False, 'count': 1},
                    'counts': {'project': 10, 'pipeline_run': 154, 'registry_artifact': 42, 'pipeline_run_output': 240},
                    'credentials': {'total': 4, 'encrypted': 4, 'decrypted': 4, 'failed': 0},
                },
                'right': {
                    'dsn_env': 'DBTALK_DSN_R',
                    'status': 'ok',
                    'target': {'host': '10.126.126.2', 'port': 5432, 'database': 'pomelo_orbit'},
                    'migration': {'version': 67, 'dirty': False, 'count': 1},
                    'counts': {'project': 10, 'pipeline_run': 154, 'registry_artifact': 42, 'pipeline_run_output': 240},
                    'credentials': {'total': 4, 'encrypted': 4, 'decrypted': 4, 'failed': 0},
                },
            },
            'blockers': [],
        }
        base_argv = ['check', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R']

        with patch.object(merge, 'execute_command', return_value=(0, sample_check)):
            out = io.StringIO()
            with redirect_stdout(out):
                code = merge.main(base_argv)
            self.assertEqual(code, 0)
            text = out.getvalue()
            self.assertIn('[check] 状态: ready', text)
            self.assertIn('127.0.0.1:15432/pomelo_orbit', text)
            with self.assertRaises(json.JSONDecodeError):
                json.loads(text)

            out_json = io.StringIO()
            with redirect_stdout(out_json):
                code = merge.main(base_argv + ['--json'])
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(out_json.getvalue()), sample_check)

        with patch.object(merge, 'execute_command', side_effect=merge.MergeError('--backup requires --no-dry-run')):
            err = io.StringIO()
            with redirect_stderr(err):
                code = merge.main(['run', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R', '--backup'])
            self.assertEqual(code, 1)
            self.assertIn('[run] 状态: blocked', err.getvalue())
            self.assertIn('--backup requires --no-dry-run', err.getvalue())

            err_json = io.StringIO()
            with redirect_stderr(err_json):
                code = merge.main(['run', '--left-dsn-env', 'DBTALK_DSN_L', '--right-dsn-env', 'DBTALK_DSN_R', '--backup', '--json'])
            self.assertEqual(code, 1)
            self.assertEqual(json.loads(err_json.getvalue()), {
                'command': 'run',
                'status': 'blocked',
                'message': '--backup requires --no-dry-run',
            })

        sample_run = {
            'command': 'run',
            'mode': 'apply',
            'work_dir': 'data/orbit-db-merge',
            'status': 'ok',
            'check': sample_check,
            'backup': {'command': 'backup', 'status': 'ok', 'backups': {'left': {'path': 'l.dump', 'bytes': 12}, 'right': {'path': 'r.dump', 'bytes': 14}}},
            'migrate': {'status': 'skipped', 'reason': 'already_aligned'},
            'plan': {
                'command': 'plan', 'status': 'ready', 'plan_path': 'all.plan.json', 'projects': 10, 'total_tables': 43,
                'changed_table_count': 1,
                'changed_tables': {'service': {'left': {'before': 75, 'after': 75, 'ops': {'update': 1}}, 'right': {'before': 75, 'after': 75, 'ops': {}}}},
                'preserved_tables_changes': {
                    'environment': {'left': 0, 'right': 0},
                    'environment_access': {'left': 0, 'right': 0},
                    'environment_credential': {'left': 0, 'right': 0},
                    'environment_node_access': {'left': 0, 'right': 0},
                },
                'id_mapping_count': 0,
                'removed_ids_count': {'left': 0, 'right': 0},
            },
            'apply': {
                'command': 'apply', 'status': 'ok', 'plan_path': 'all.plan.json', 'execution_path': 'all.plan.execution.json',
                'sides': {'left': 'verified', 'right': 'verified'},
                'verification_differences_count': {'left': 0, 'right': 0},
            },
            'verify': {
                'command': 'verify', 'status': 'ok', 'verify_path': 'all.verify.json', 'total_tables': 43,
                'business_tables_identical': 41, 'business_identical': True, 'all_identical': False,
                'unexpected_different_tables': [],
                'preserved_different_tables': ['environment', 'environment_access', 'environment_credential', 'environment_node_access'],
                'different_tables': ['environment', 'environment_access', 'environment_credential', 'environment_node_access'],
                'credentials_decrypted': {'left': {'total': 4, 'encrypted': 4, 'decrypted': 4, 'failed': 0}, 'right': {'total': 4, 'encrypted': 4, 'decrypted': 4, 'failed': 0}},
            },
        }
        rendered = merge.format_summary_text(sample_run)
        for token in ('[run] 模式: apply', '[backup] 状态: ok', '[migrate] 状态: skipped', '[plan] 状态: ready', '[apply] 状态: ok', '[verify] 状态: ok'):
            self.assertIn(token, rendered)


if __name__ == '__main__':
    unittest.main()
