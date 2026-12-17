import { effectScope } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import { projectEnvironmentApi } from '@/api/project/environment';
import {
  initialDeploymentDirectory,
  useDeploymentDirectory,
  validDeploymentDirectory,
} from './useDeploymentDirectory';
import type { EnvironmentResp } from '@/gen/proto/orbit/v1/environment/environment';

vi.mock('@/api/project/environment', () => ({ projectEnvironmentApi: { get: vi.fn() } }));

const snapshot = {
  deployment_directory: '',
  directory_target_revision: 0,
  runtime_directory: '/old/api',
  runtime_target_revision: 1,
};
const environment: EnvironmentResp = {
  id: '01JENV00000000000000000001',
  project_id: 'project-1',
  code: 'demo',
  platform: 'windows',
  workspace_root: 'D:/Orbit Workspace',
  target_revision: 2,
  current_node_id: 'node-a',
  local_display: undefined,
  accesses: [],
  created_at: '2026-12-15T00:00:00Z',
  updated_at: '2026-12-15T00:00:00Z',
};

describe('deployment directory', () => {
  it('builds a target default and preserves a confirmed directory across revisions', () => {
    expect(initialDeploymentDirectory(environment, snapshot, 'api')).toBe(
      'D:/Orbit Workspace/deployment/api'
    );
    expect(
      initialDeploymentDirectory(
        {
          ...environment,
          platform: 'linux',
          workspace_root: '/srv/orbit',
        },
        snapshot,
        'api'
      )
    ).toBe('/srv/orbit/deployment/api');
    const configured = {
      ...snapshot,
      deployment_directory: 'D:/custom/api',
      directory_target_revision: 2,
    };
    expect(initialDeploymentDirectory(environment, configured, 'api')).toBe('D:/custom/api');
    expect(
      initialDeploymentDirectory({ ...environment, target_revision: 3 }, configured, 'api')
    ).toBe('D:/custom/api');
  });
  it('accepts target paths outside the workspace and rejects ambiguous relative paths', () => {
    expect(validDeploymentDirectory('/custom/api', 'linux')).toBe(true);
    expect(validDeploymentDirectory('D:\\Custom Space\\api', 'windows')).toBe(true);
    expect(validDeploymentDirectory('~/api', 'linux')).toBe(true);
    expect(validDeploymentDirectory('D:/api', 'linux')).toBe(false);
    expect(validDeploymentDirectory('api', 'windows')).toBe(false);
  });
  it('submits an edited directory without blocking for an existing deployment', async () => {
    vi.mocked(projectEnvironmentApi.get).mockResolvedValue(environment);
    const scope = effectScope();
    const form = scope.run(() => useDeploymentDirectory(() => 'project-1'));
    if (!form) {
      throw new Error('Deployment directory scope is inactive');
    }
    try {
      expect(
        await form.load(
          'project-1',
          { ...snapshot, deployment_directory: 'D:/custom/api', directory_target_revision: 1 },
          'api'
        )
      ).toBe(true);
      expect(form.state.directory).toBe('D:/custom/api');
      form.state.directory = 'D:/new/api';
      expect(form.validate('invalid')).toBe(true);
      expect(form.payload()).toEqual({
        deployment_directory: 'D:/new/api',
        environment_target_revision: 2,
      });
    } finally {
      scope.stop();
    }
  });

  it('clears platform on reset when switching across projects', async () => {
    vi.mocked(projectEnvironmentApi.get).mockResolvedValue(environment);
    const scope = effectScope();
    const form = scope.run(() => useDeploymentDirectory(() => 'project-1'));
    if (!form) {
      throw new Error('Deployment directory scope is inactive');
    }
    try {
      expect(await form.load('project-1', snapshot, 'api')).toBe(true);
      expect(form.state.platform).toBe('windows');

      form.reset();
      expect(form.state.platform).toBe('');
      expect(form.state.ready).toBe(false);
    } finally {
      scope.stop();
    }
  });
});
