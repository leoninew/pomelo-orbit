import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { deploymentApi } from './deployment';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
}));

describe('deploymentApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('calls singular /api/deployment endpoints with project_id and request config', async () => {
    await deploymentApi.list('proj-1', {
      page: 2,
      per_page: 10,
      application_id: 'app-1',
      search: 'api',
    });
    expect(request.get).toHaveBeenCalledWith('/api/deployment', {
      params: {
        project_id: 'proj-1',
        page: 2,
        per_page: 10,
        application_id: 'app-1',
        search: 'api',
      },
    });

    const controller = new AbortController();
    await deploymentApi.get('proj-1', 'dep-1', {
      signal: controller.signal,
      params: { extra: '1' },
    });
    expect(request.get).toHaveBeenCalledWith('/api/deployment/dep-1', {
      signal: controller.signal,
      params: { project_id: 'proj-1', extra: '1' },
    });

    await deploymentApi.cancel('proj-1', 'dep-1', {});
    expect(request.post).toHaveBeenCalledWith(
      '/api/deployment/dep-1/cancel',
      {},
      { params: { project_id: 'proj-1' } }
    );

    await deploymentApi.delete('proj-1', 'dep-1');
    expect(request.delete).toHaveBeenCalledWith('/api/deployment/dep-1', {
      params: { project_id: 'proj-1' },
    });
  });
});
