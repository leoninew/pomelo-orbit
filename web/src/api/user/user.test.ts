import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { userApi } from './user';

vi.mock('@/utils/request', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('userApi', () => {
  beforeEach(() => {
    vi.mocked(request.get).mockReset();
    vi.mocked(request.post).mockReset();
    vi.mocked(request.put).mockReset();
    vi.mocked(request.delete).mockReset();
  });

  it('encodes ids and forwards optional AbortSignal across all 8 endpoints', async () => {
    const controller = new AbortController();
    const { signal } = controller;

    await userApi.list({ page: 1, per_page: 20, search: 'alice' });
    expect(request.get).toHaveBeenCalledWith('/api/user', {
      params: { page: 1, per_page: 20, search: 'alice' },
    });

    await userApi.list({ page: 2, per_page: 10 }, signal);
    expect(request.get).toHaveBeenCalledWith('/api/user', {
      params: { page: 2, per_page: 10 },
      signal,
    });

    await userApi.get('u/1?x', signal);
    expect(request.get).toHaveBeenCalledWith('/api/user/u%2F1%3Fx', { signal });

    const createReq = { username: 'alice', email: 'alice@example.com', password: ' secret ' };
    await userApi.create(createReq, signal);
    expect(request.post).toHaveBeenCalledWith('/api/user', createReq, { signal });

    const updateReq = { username: 'alice2', email: 'alice2@example.com', status: 'enabled' };
    await userApi.update('u/1', updateReq, signal);
    expect(request.put).toHaveBeenCalledWith('/api/user/u%2F1', updateReq, { signal });

    await userApi.updateRoles('u/1', { role_ids: ['r1'] }, signal);
    expect(request.put).toHaveBeenCalledWith(
      '/api/user/u%2F1/role',
      { role_ids: ['r1'] },
      { signal }
    );

    await userApi.disable('u/1', {}, signal);
    expect(request.post).toHaveBeenCalledWith('/api/user/u%2F1/disable', {}, { signal });

    await userApi.enable('u/1', {}, signal);
    expect(request.post).toHaveBeenCalledWith('/api/user/u%2F1/enable', {}, { signal });

    await userApi.delete('u/1?a', signal);
    expect(request.delete).toHaveBeenCalledWith('/api/user/u%2F1%3Fa', { signal });
  });
});
