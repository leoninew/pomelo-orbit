import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { artifactRegistryApi } from './artifactRegistry';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('artifact registry API', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('sends project context, pagination, optional search, and signal on list', async () => {
    const controller = new AbortController();
    await artifactRegistryApi.list(
      'project-1',
      { page: 2, per_page: 20, search: 'images' },
      controller.signal
    );
    expect(request.get).toHaveBeenCalledWith('/api/artifact-registry', {
      params: { project_id: 'project-1', page: 2, per_page: 20, search: 'images' },
      signal: controller.signal,
    });

    await artifactRegistryApi.list('project-1', { page: 1, per_page: 10 });
    expect(request.get).toHaveBeenLastCalledWith('/api/artifact-registry', {
      params: { project_id: 'project-1', page: 1, per_page: 10 },
      signal: undefined,
    });
  });

  it('encodes registry id and forwards signal on get', async () => {
    const controller = new AbortController();
    await artifactRegistryApi.get('project-1', 'reg/a b?x=1', controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/artifact-registry/reg%2Fa%20b%3Fx%3D1', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('queries shared artifacts under a registry with encoding and optional signal', async () => {
    const controller = new AbortController();
    await artifactRegistryApi.listArtifacts(
      'project-1',
      'reg/1',
      { page: 1, per_page: 20, search: 'api' },
      controller.signal
    );
    expect(request.get).toHaveBeenCalledWith('/api/artifact-registry/reg%2F1/artifact', {
      params: { project_id: 'project-1', page: 1, per_page: 20, search: 'api' },
      signal: controller.signal,
    });
  });

  it('creates registry with dual optional credentials and signal', async () => {
    const controller = new AbortController();
    const payload = {
      name: 'Build images',
      host: 'registry.example.com:5000',
      namespace: 'team/app',
      push_credential_id: 'cred-push',
      pull_credential_id: 'cred-pull',
    };
    await artifactRegistryApi.create('project-1', payload, controller.signal);
    expect(request.post).toHaveBeenCalledWith('/api/artifact-registry', payload, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('encodes registry id, preserves empty credential clearing, and forwards signal on update', async () => {
    const controller = new AbortController();
    const input = { push_credential_id: '', pull_credential_id: 'cred-pull', namespace: '' };
    await artifactRegistryApi.update('project-1', 'reg/1', input, controller.signal);
    expect(request.put).toHaveBeenCalledWith('/api/artifact-registry/reg%2F1', input, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('encodes registry id and forwards signal on delete', async () => {
    const controller = new AbortController();
    await artifactRegistryApi.delete('project-1', 'reg/delete#1', controller.signal);
    expect(request.delete).toHaveBeenCalledWith('/api/artifact-registry/reg%2Fdelete%231', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });
});
