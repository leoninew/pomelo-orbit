import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { roleApi } from './role';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('roleApi', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('omits signal when not passed and forwards signal when provided across list and listPermissions', async () => {
    await roleApi.list({ page: 1, per_page: 10, search: 'admin' });
    expect(request.get).toHaveBeenCalledWith('/api/role', {
      params: { page: 1, per_page: 10, search: 'admin' },
    });

    const controller = new AbortController();
    await roleApi.list({ page: 2, per_page: 20 }, controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/role', {
      params: { page: 2, per_page: 20 },
      signal: controller.signal,
    });

    await roleApi.listPermissions();
    expect(request.get).toHaveBeenLastCalledWith('/api/role/permission');

    await roleApi.listPermissions(controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/role/permission', {
      signal: controller.signal,
    });
  });

  it('encodes id on get, update, and delete and forwards optional signal', async () => {
    const controller = new AbortController();

    await roleApi.get('role/a b#1');
    expect(request.get).toHaveBeenCalledWith('/api/role/role%2Fa%20b%231');

    await roleApi.get('role/2', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/role/role%2F2', {
      signal: controller.signal,
    });

    const payload = { code: 'dev', name: 'Developer', permission_codes: ['user:read'] };
    await roleApi.create(payload);
    expect(request.post).toHaveBeenCalledWith('/api/role', payload);

    await roleApi.create(payload, controller.signal);
    expect(request.post).toHaveBeenLastCalledWith('/api/role', payload, {
      signal: controller.signal,
    });

    await roleApi.update('role/3?x=1', payload);
    expect(request.put).toHaveBeenCalledWith('/api/role/role%2F3%3Fx%3D1', payload);

    await roleApi.update('role/3', payload, controller.signal);
    expect(request.put).toHaveBeenLastCalledWith('/api/role/role%2F3', payload, {
      signal: controller.signal,
    });

    await roleApi.delete('role/4#del');
    expect(request.delete).toHaveBeenCalledWith('/api/role/role%2F4%23del');

    await roleApi.delete('role/4', controller.signal);
    expect(request.delete).toHaveBeenLastCalledWith('/api/role/role%2F4', {
      signal: controller.signal,
    });
  });
});
