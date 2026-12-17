import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { projectApi } from './project';

vi.mock('@/utils/request', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('projectApi', () => {
  beforeEach(() => {
    vi.mocked(request.get).mockReset();
    vi.mocked(request.post).mockReset();
    vi.mocked(request.put).mockReset();
    vi.mocked(request.delete).mockReset();
  });

  it('encodes project and user ids across CRUD and member endpoints', async () => {
    await projectApi.list();
    expect(request.get).toHaveBeenCalledWith('/api/project');

    await projectApi.get('p/1?x');
    expect(request.get).toHaveBeenCalledWith('/api/project/p%2F1%3Fx');

    await projectApi.create({ name: 'Demo', code: 'demo' });
    expect(request.post).toHaveBeenCalledWith('/api/project', { name: 'Demo', code: 'demo' });

    await projectApi.update('p/1', { name: 'Renamed' });
    expect(request.put).toHaveBeenCalledWith('/api/project/p%2F1', { name: 'Renamed' });

    await projectApi.deprecate('p/1', {});
    expect(request.post).toHaveBeenCalledWith('/api/project/p%2F1/deprecate', {});

    await projectApi.restore('p/1', {});
    expect(request.post).toHaveBeenCalledWith('/api/project/p%2F1/restore', {});

    await projectApi.delete('p/1');
    expect(request.delete).toHaveBeenCalledWith('/api/project/p%2F1');

    await projectApi.listMembers('p/1');
    expect(request.get).toHaveBeenCalledWith('/api/project/p%2F1/member');

    await projectApi.addMember('p/1', { user_id: 'u/1' });
    expect(request.post).toHaveBeenCalledWith('/api/project/p%2F1/member', { user_id: 'u/1' });

    await projectApi.removeMember('p/1', 'u/1?a');
    expect(request.delete).toHaveBeenCalledWith('/api/project/p%2F1/member/u%2F1%3Fa');
  });

  it('uses 60s timeout for handover export and import and omits decryption_key when overrideEnvironment is false', async () => {
    await projectApi.exportHandover('p/1');
    expect(request.get).toHaveBeenCalledWith('/api/project/p%2F1/handover', {
      responseType: 'blob',
      timeout: 60_000,
    });

    const file = new File(['{}'], 'handover.json', { type: 'application/json' });
    await projectApi.importHandover(file, {
      mode: 'new',
      name: 'Imported',
      code: 'imported',
      decryptionKey: 'secret-key',
      overrideEnvironment: false,
    });

    expect(request.post).toHaveBeenCalledTimes(1);
    const [url, formData, config] = vi.mocked(request.post).mock.calls[0] as [
      string,
      FormData,
      { timeout: number },
    ];
    expect(url).toBe('/api/project/handover');
    expect(config).toEqual({
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 60_000,
    });
    expect(formData.get('mode')).toBe('new');
    expect(formData.get('name')).toBe('Imported');
    expect(formData.get('code')).toBe('imported');
    expect(formData.get('override_environment')).toBe('false');
    expect(formData.get('decryption_key')).toBeNull();

    vi.mocked(request.post).mockReset();
    await projectApi.importHandover(file, {
      mode: 'replace',
      targetProjectId: 'p/2',
      decryptionKey: 'secret-key',
      overrideEnvironment: true,
    });
    const [replaceUrl, replaceForm, replaceConfig] = vi.mocked(request.post).mock.calls[0] as [
      string,
      FormData,
      { headers: Record<string, string>; timeout: number },
    ];
    expect(replaceUrl).toBe('/api/project/p%2F2/handover');
    expect(replaceConfig).toEqual({
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 60_000,
    });
    expect(replaceForm.get('override_environment')).toBe('true');
    expect(replaceForm.get('decryption_key')).toBe('secret-key');
  });
});
