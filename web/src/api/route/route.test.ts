import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('@/utils/request', () => ({
  REMOTE_OPERATION_TIMEOUT: 120_000,
  remoteRequestConfig: (config: Record<string, unknown> = {}) => ({
    ...config,
    timeout: 120_000,
  }),
  default: {
    get: vi.fn().mockResolvedValue({}),
    post: vi.fn().mockResolvedValue({}),
    put: vi.fn().mockResolvedValue({}),
    delete: vi.fn().mockResolvedValue({}),
  },
}));

import { routeApi } from '@/api/route/route';
import request, { REMOTE_OPERATION_TIMEOUT } from '@/utils/request';

afterEach(() => {
  vi.clearAllMocks();
});

describe('Route API contract and timeouts', () => {
  it('uses server phase deadlines for single-route sync while preserving ordinary and remote limits', async () => {
    await routeApi.previewSync('project-1', {
      route_id: 'route-1',
      orphan_route_name: '',
    });
    await routeApi.previewSync('project-1', {
      route_id: '',
      orphan_route_name: 'stale-route',
    });
    await routeApi.confirmSync('project-1', {
      route_id: 'route-1',
      business_hash: 'business',
      publication_hash: 'publication',
      force_overwrite: true,
    });
    await routeApi.list('project-1', { page: 1, per_page: 10, status: 'enabled', search: 'api' });
    await routeApi.get('project-1', 'route-1');
    await routeApi.checkStatus('project-1');

    expect(request.post).toHaveBeenNthCalledWith(
      1,
      '/api/route/sync/preview',
      { route_id: 'route-1', orphan_route_name: '' },
      { params: { project_id: 'project-1' }, timeout: 0 }
    );
    expect(request.post).toHaveBeenNthCalledWith(
      2,
      '/api/route/sync/preview',
      { route_id: '', orphan_route_name: 'stale-route' },
      { params: { project_id: 'project-1' }, timeout: 0 }
    );
    expect(request.post).toHaveBeenNthCalledWith(
      3,
      '/api/route/sync/confirm',
      {
        route_id: 'route-1',
        business_hash: 'business',
        publication_hash: 'publication',
        force_overwrite: true,
      },
      { params: { project_id: 'project-1' }, timeout: 0 }
    );
    expect(request.get).toHaveBeenNthCalledWith(1, '/api/route', {
      params: { project_id: 'project-1', page: 1, per_page: 10, status: 'enabled', search: 'api' },
    });
    expect(request.get).toHaveBeenNthCalledWith(2, '/api/route/route-1', {
      params: { project_id: 'project-1' },
    });
    expect(request.get).toHaveBeenNthCalledWith(3, '/api/route/status-check', {
      params: { project_id: 'project-1' },
      timeout: REMOTE_OPERATION_TIMEOUT,
    });
  });

  it('calls enable, disable, create, and update endpoints with project_id', async () => {
    await routeApi.enable('project-1', 'route-1');
    await routeApi.disable('project-1', 'route-1');
    await routeApi.create('project-1', {
      name: 'api',
      protocol: 'http',
      domain: 'api.example.com',
      path_prefix: '/',
      strip_prefix: false,
      target_url: 'http://127.0.0.1:8080',
      enabled: true,
      https_mode: 'mkcert',
    });
    await routeApi.update('project-1', 'route-1', {
      https_mode: 'mkcert',
      regenerate_cert: true,
    });

    expect(request.post).toHaveBeenNthCalledWith(
      1,
      '/api/route/route-1/enable',
      {},
      { params: { project_id: 'project-1' } }
    );
    expect(request.post).toHaveBeenNthCalledWith(
      2,
      '/api/route/route-1/disable',
      {},
      { params: { project_id: 'project-1' } }
    );
    expect(request.post).toHaveBeenNthCalledWith(
      3,
      '/api/route',
      {
        name: 'api',
        protocol: 'http',
        domain: 'api.example.com',
        path_prefix: '/',
        strip_prefix: false,
        target_url: 'http://127.0.0.1:8080',
        enabled: true,
        https_mode: 'mkcert',
      },
      { params: { project_id: 'project-1' } }
    );
    expect(request.put).toHaveBeenCalledWith(
      '/api/route/route-1',
      {
        https_mode: 'mkcert',
        regenerate_cert: true,
      },
      { params: { project_id: 'project-1' } }
    );

    const controller = new AbortController();
    await routeApi.get('project-1', 'route/1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/route/route%2F1', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });
});
