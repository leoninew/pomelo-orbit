import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { repositoryApi } from './repository';

vi.mock('@/utils/request', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('repositoryApi', () => {
  beforeEach(() => {
    vi.mocked(request.get).mockReset();
    vi.mocked(request.post).mockReset();
    vi.mocked(request.put).mockReset();
    vi.mocked(request.delete).mockReset();
  });

  it('maps all 5 repository endpoints with encoded ids and without delete_workspace', async () => {
    await repositoryApi.list('proj-1', { page: 2, per_page: 20, search: 'api' });
    expect(request.get).toHaveBeenCalledWith('/api/repository', {
      params: { project_id: 'proj-1', page: 2, per_page: 20, search: 'api' },
    });

    await repositoryApi.get('proj-1', 'repo/1?a');
    expect(request.get).toHaveBeenCalledWith('/api/repository/repo%2F1%3Fa', {
      params: { project_id: 'proj-1' },
    });

    const createReq = {
      name: 'Backend',
      code: 'backend',
      repository_type: 'remote_git',
      repository_url: 'https://example.test/backend.git',
      default_branch: 'master',
      variable_overrides: [],
    };
    await repositoryApi.create('proj-1', createReq);
    expect(request.post).toHaveBeenCalledWith('/api/repository', createReq, {
      params: { project_id: 'proj-1' },
    });

    const updateReq = { name: 'Backend v2', default_branch: 'main' };
    await repositoryApi.update('proj-1', 'repo/1', updateReq);
    expect(request.put).toHaveBeenCalledWith('/api/repository/repo%2F1', updateReq, {
      params: { project_id: 'proj-1' },
    });

    await repositoryApi.delete('proj-1', 'repo/1');
    expect(request.delete).toHaveBeenCalledWith('/api/repository/repo%2F1', {
      params: { project_id: 'proj-1' },
    });
  });
});
