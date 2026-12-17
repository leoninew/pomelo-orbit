import { afterEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { projectEnvironmentApi } from './environment';

vi.mock('@/utils/request', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn(),
    post: vi.fn(),
    delete: vi.fn(),
  },
  remoteRequestConfig: (config: Record<string, unknown> = {}) => ({
    timeout: 60000,
    ...config,
  }),
}));

afterEach(() => vi.clearAllMocks());

describe('projectEnvironmentApi', () => {
  it('calls singular environment routes for read and base update', async () => {
    await projectEnvironmentApi.get('project-1');
    expect(request.get).toHaveBeenCalledWith('/api/environment', {
      params: { project_id: 'project-1' },
    });

    const payload = { platform: 'linux', workspace_root: '/srv/orbit' };
    await projectEnvironmentApi.update('project-1', payload);
    expect(request.put).toHaveBeenCalledWith('/api/environment', payload, {
      params: { project_id: 'project-1' },
    });
  });

  it('calls singular access lifecycle, activation, ssh-command, probe, and terminal routes', async () => {
    const createPayload = {
      name: 'LAN SSH',
      target_type: 'ssh',
      activate: true,
      ssh: {
        host: '192.0.2.10',
        port: 22,
        username: 'deploy',
        host_identity_policy: 'negotiated',
      },
    };
    await projectEnvironmentApi.createAccess('project-1', createPayload);
    expect(request.post).toHaveBeenCalledWith('/api/environment/access', createPayload, {
      params: { project_id: 'project-1' },
    });

    const updatePayload = {
      name: 'LAN SSH Updated',
      bind_to_node: false,
      ssh: {
        host: '192.0.2.20',
        port: 2222,
        username: 'deploy',
        host_identity_policy: 'stable',
      },
    };
    await projectEnvironmentApi.updateAccess('project-1', '01ACCESS01', updatePayload);
    expect(request.put).toHaveBeenCalledWith('/api/environment/access/01ACCESS01', updatePayload, {
      params: { project_id: 'project-1' },
    });

    await projectEnvironmentApi.deleteAccess('project-1', '01ACCESS01');
    expect(request.delete).toHaveBeenCalledWith('/api/environment/access/01ACCESS01', {
      params: { project_id: 'project-1' },
    });

    await projectEnvironmentApi.activateAccess('project-1', '01ACCESS01');
    expect(request.post).toHaveBeenCalledWith(
      '/api/environment/access/01ACCESS01/activate',
      undefined,
      { params: { project_id: 'project-1' } }
    );

    await projectEnvironmentApi.prepareSSHCommand('project-1', '01ACCESS01');
    expect(request.post).toHaveBeenCalledWith(
      '/api/environment/access/01ACCESS01/ssh-command',
      undefined,
      { params: { project_id: 'project-1' } }
    );

    await projectEnvironmentApi.probeAccess('project-1', '01ACCESS01');
    expect(request.post).toHaveBeenCalledWith(
      '/api/environment/access/01ACCESS01/probe',
      undefined,
      { timeout: 60000, params: { project_id: 'project-1' } }
    );

    await projectEnvironmentApi.terminalTicket('project-1');
    expect(request.post).toHaveBeenCalledWith('/api/environment/terminal/ticket', undefined, {
      params: { project_id: 'project-1' },
    });
  });

  it('forwards optional AbortSignal for get and terminalTicket when provided', async () => {
    const controller = new AbortController();

    await projectEnvironmentApi.get('project-1', controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/environment', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    await projectEnvironmentApi.terminalTicket('project-1', controller.signal);
    expect(request.post).toHaveBeenCalledWith('/api/environment/terminal/ticket', undefined, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });
});
