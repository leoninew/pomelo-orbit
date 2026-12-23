import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { dnsApi } from './dns';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
}));

describe('DNS API project scope', () => {
  beforeEach(() => vi.resetAllMocks());

  it('reads, updates, and clears project DNS config with optional AbortSignal', async () => {
    await dnsApi.getConfig('project-1');
    expect(request.get).toHaveBeenCalledWith('/api/dns/config', {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    await dnsApi.getConfig('project-1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/dns/config', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    await dnsApi.updateToken('project-1', 'cf-secret');
    expect(request.put).toHaveBeenCalledWith(
      '/api/dns/config',
      { api_token: 'cf-secret' },
      { params: { project_id: 'project-1' } }
    );

    await dnsApi.updateToken('project-1', 'cf-secret-2', controller.signal);
    expect(request.put).toHaveBeenLastCalledWith(
      '/api/dns/config',
      { api_token: 'cf-secret-2' },
      { params: { project_id: 'project-1' }, signal: controller.signal }
    );

    await dnsApi.clearToken('project-1');
    expect(request.delete).toHaveBeenCalledWith('/api/dns/config', {
      params: { project_id: 'project-1' },
    });

    await dnsApi.clearToken('project-1', controller.signal);
    expect(request.delete).toHaveBeenLastCalledWith('/api/dns/config', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('lists zones with optional AbortSignal and omits signal key when unset', async () => {
    await dnsApi.zones('project-1');
    expect(request.get).toHaveBeenCalledWith('/api/dns/zone', {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    await dnsApi.zones('project-1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/dns/zone', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('lists managed domains and toggles enabled state with encoded zoneId and explicit false', async () => {
    await dnsApi.domains('project-1');
    expect(request.get).toHaveBeenCalledWith('/api/dns/domain', {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    await dnsApi.domains('project-1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/dns/domain', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    await dnsApi.setDomainEnabled('project-1', 'zone/a b', false);
    expect(request.put).toHaveBeenCalledWith(
      '/api/dns/domain/zone%2Fa%20b',
      { enabled: false },
      { params: { project_id: 'project-1' } }
    );

    await dnsApi.setDomainEnabled('project-1', 'zone-1', true, controller.signal);
    expect(request.put).toHaveBeenLastCalledWith(
      '/api/dns/domain/zone-1',
      { enabled: true },
      { params: { project_id: 'project-1' }, signal: controller.signal }
    );
  });

  it('sends the current project, encoded Zone, multi-type filter, pagination, and optional signal when listing records', async () => {
    await dnsApi.records('project-1', 'zone-1', ['A', 'CNAME'], 2, 20, 'api');
    expect(request.get).toHaveBeenCalledWith('/api/dns/zone/zone-1/record', {
      params: { project_id: 'project-1', type: 'A,CNAME', page: 2, per_page: 20, search: 'api' },
    });

    const controller = new AbortController();
    await dnsApi.records('project-1', 'zone/a b', [], 1, 20, '', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/dns/zone/zone%2Fa%20b/record', {
      params: {
        project_id: 'project-1',
        type: undefined,
        page: 1,
        per_page: 20,
        search: undefined,
      },
      signal: controller.signal,
    });
  });

  it('creates an A record with encoded Zone and optional signal', async () => {
    const input = { name: '@', type: 'A', content: '192.0.2.1', ttl: 1, proxied: false };
    await dnsApi.create('project-1', 'zone-1', input);
    expect(request.post).toHaveBeenCalledWith('/api/dns/zone/zone-1/record', input, {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    await dnsApi.create('project-1', 'zone/1#a', input, controller.signal);
    expect(request.post).toHaveBeenLastCalledWith('/api/dns/zone/zone%2F1%23a/record', input, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });

  it('deletes and updates records with encoded Zone/record IDs, explicit false proxied, and optional signal', async () => {
    const controller = new AbortController();
    await dnsApi.delete('project-1', 'zone/1', 'rec/1?x=2', controller.signal);
    expect(request.delete).toHaveBeenCalledWith('/api/dns/zone/zone%2F1/record/rec%2F1%3Fx%3D2', {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });

    const input = { content: '192.0.2.2', ttl: 300, proxied: false };
    await dnsApi.update('project-1', 'zone/1', 'rec/2#b', input);
    expect(request.put).toHaveBeenCalledWith('/api/dns/zone/zone%2F1/record/rec%2F2%23b', input, {
      params: { project_id: 'project-1' },
    });

    await dnsApi.update('project-1', 'zone-1', 'record-1', input, controller.signal);
    expect(request.put).toHaveBeenLastCalledWith('/api/dns/zone/zone-1/record/record-1', input, {
      params: { project_id: 'project-1' },
      signal: controller.signal,
    });
  });
});
