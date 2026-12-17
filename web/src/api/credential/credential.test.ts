import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { credentialApi } from './credential';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('credential API', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('omits signal key when not passed and forwards signal when provided on list', async () => {
    await credentialApi.list('project-1', { page: 1, per_page: 20, type: 'registry' });
    expect(request.get).toHaveBeenCalledWith('/api/repository-credential', {
      params: { project_id: 'project-1', page: 1, per_page: 20, type: 'registry' },
    });

    const controller = new AbortController();
    await credentialApi.list(
      'project-1',
      { page: 2, per_page: 10, search: 'git' },
      controller.signal
    );
    expect(request.get).toHaveBeenLastCalledWith('/api/repository-credential', {
      params: { project_id: 'project-1', page: 2, per_page: 10, search: 'git' },
      signal: controller.signal,
    });
  });

  it('submits explicit type and subtype on create and importCredential with optional signal', async () => {
    const createPayload = {
      name: 'git-cred',
      type: 'git',
      subtype: 'gitea_token',
      data: 'user:token',
    };
    await credentialApi.create('project-1', createPayload);
    expect(request.post).toHaveBeenCalledWith('/api/repository-credential', createPayload, {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    const importPayload = {
      version: '2.0',
      name: 'reg-cred',
      type: 'registry',
      subtype: '',
      data: 'user:pass',
    };
    await credentialApi.importCredential('project-1', importPayload, controller.signal);
    expect(request.post).toHaveBeenCalledWith('/api/repository-credential/import', importPayload, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('encodes credential id and forwards optional signal on get, update, delete, and exportCredential', async () => {
    const controller = new AbortController();
    await credentialApi.get('project-1', 'cred/a b#1', controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/repository-credential/cred%2Fa%20b%231', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    await credentialApi.update('project-1', 'cred/1', { name: 'renamed' });
    expect(request.put).toHaveBeenCalledWith(
      '/api/repository-credential/cred%2F1',
      { name: 'renamed' },
      { params: { project_id: 'project-1' } }
    );

    await credentialApi.delete('project-1', 'cred/2?x=1', controller.signal);
    expect(request.delete).toHaveBeenCalledWith('/api/repository-credential/cred%2F2%3Fx%3D1', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    await credentialApi.exportCredential('project-1', 'cred/3', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/repository-credential/cred%2F3/export', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });
});
