import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { settingApi } from './settings';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('settingApi', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('omits signal when not passed and forwards signal when provided on getConfig', async () => {
    await settingApi.getConfig();
    expect(request.get).toHaveBeenCalledWith('/api/setting/config');

    const controller = new AbortController();
    await settingApi.getConfig(controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/setting/config', {
      signal: controller.signal,
    });
  });

  it('omits signal when not passed and forwards signal when provided on updateConfig and resetConfig', async () => {
    const updatePayload = {
      revision: 'rev-1',
      updates: [{ key: 'server.port', value: 8080 }],
      reset_keys: [],
    };
    await settingApi.updateConfig(updatePayload);
    expect(request.put).toHaveBeenCalledWith('/api/setting/config', updatePayload);

    const controller = new AbortController();
    await settingApi.updateConfig(updatePayload, controller.signal);
    expect(request.put).toHaveBeenLastCalledWith('/api/setting/config', updatePayload, {
      signal: controller.signal,
    });

    const resetPayload = { revision: 'rev-1', keys: ['server.port'] };
    await settingApi.resetConfig(resetPayload);
    expect(request.delete).toHaveBeenCalledWith('/api/setting/config', { data: resetPayload });

    await settingApi.resetConfig(resetPayload, controller.signal);
    expect(request.delete).toHaveBeenLastCalledWith('/api/setting/config', {
      data: resetPayload,
      signal: controller.signal,
    });
  });
});
