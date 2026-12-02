import { describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { credentialApi } from './credential';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn() },
}));

describe('credential API', () => {
  it('queries credentials using the type filter instead of legacy usage', async () => {
    await credentialApi.list('project-1', { page: 1, per_page: 20, type: 'registry' });
    expect(request.get).toHaveBeenCalledWith('/api/repository-credential', {
      params: { project_id: 'project-1', page: 1, per_page: 20, type: 'registry' },
    });
  });

  it('submits explicit type and subtype when creating or importing credentials', async () => {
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

    const importPayload = {
      version: '2.0',
      name: 'reg-cred',
      type: 'registry',
      subtype: '',
      data: 'user:pass',
    };
    await credentialApi.importCredential('project-1', importPayload);
    expect(request.post).toHaveBeenCalledWith('/api/repository-credential/import', importPayload, {
      params: { project_id: 'project-1' },
    });
  });
});
