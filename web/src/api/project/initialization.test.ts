import { beforeEach, describe, expect, it, vi } from 'vitest';
import request, { remoteRequestConfig } from '@/utils/request';
import { projectInitializationApi } from './initialization';

vi.mock('@/utils/request', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
  },
  remoteRequestConfig: vi.fn((config: Record<string, unknown>) => ({
    timeout: 60_000,
    ...config,
  })),
}));

describe('projectInitializationApi', () => {
  beforeEach(() => {
    vi.mocked(request.get).mockReset();
    vi.mocked(request.post).mockReset();
    vi.mocked(remoteRequestConfig).mockClear();
  });

  it('maps all initialization endpoints with project_id query params', async () => {
    await projectInitializationApi.getStatus('proj-1');
    expect(request.get).toHaveBeenCalledWith('/api/project-initialization', {
      params: { project_id: 'proj-1' },
    });

    const envReq = { target_type: 'local' } as never;
    await projectInitializationApi.saveEnvironment('proj-1', envReq);
    expect(request.post).toHaveBeenCalledWith('/api/project-initialization/environment', envReq, {
      params: { project_id: 'proj-1' },
    });

    await projectInitializationApi.prepareSSHEnvironment('proj-1', envReq);
    expect(request.post).toHaveBeenCalledWith(
      '/api/project-initialization/environment/ssh-command',
      envReq,
      { params: { project_id: 'proj-1' } }
    );

    await projectInitializationApi.probeEnvironment('proj-1');
    expect(remoteRequestConfig).toHaveBeenCalledWith({ params: { project_id: 'proj-1' } });
    expect(request.post).toHaveBeenCalledWith('/api/project-initialization/probe', undefined, {
      timeout: 60_000,
      params: { project_id: 'proj-1' },
    });

    const gwReq = { image: 'traefik:v3' } as never;
    await projectInitializationApi.createGateway('proj-1', gwReq);
    expect(request.post).toHaveBeenCalledWith('/api/project-initialization/gateway', gwReq, {
      params: { project_id: 'proj-1' },
    });
  });
});
