import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const { authStore, handleUnauthorized } = vi.hoisted(() => ({
  authStore: { syncToken: vi.fn() },
  handleUnauthorized: vi.fn(),
}));

vi.mock('@/utils/handle-unauthorized', () => ({
  handleUnauthorized,
}));

import request, { registerRequestTokenProvider } from '@/utils/request';

const originalAdapter = request.defaults.adapter;
afterEach(() => {
  request.defaults.adapter = originalAdapter;
  registerRequestTokenProvider(null);
});

describe('HTTP error contract', () => {
  beforeEach(() => {
    authStore.syncToken.mockReturnValue(null);
    registerRequestTokenProvider(() => authStore.syncToken());
    handleUnauthorized.mockReset();
    handleUnauthorized.mockReturnValue(true);
  });

  it('preserves the 401 boundary while retaining structured metadata', async () => {
    authStore.syncToken.mockReturnValue('current-token');
    request.defaults.adapter = async (config) => {
      const response: AxiosResponse = {
        data: { code: 'unauthorized', error: 'Expired session.', requestId: 'request-3' },
        status: 401,
        statusText: 'Unauthorized',
        headers: {},
        config,
      };
      throw new AxiosError('request failed', 'ERR_BAD_RESPONSE', config, {}, response);
    };

    await expect(request.get('/api/project')).rejects.toMatchObject({
      message: '登录已过期，请重新登录',
      status: 401,
      code: 'unauthorized',
      requestId: 'request-3',
    });
    expect(handleUnauthorized).toHaveBeenCalledExactlyOnceWith('current-token');
  });

  it('uses the synchronized session for outgoing requests', async () => {
    authStore.syncToken.mockReturnValue('stored-token');
    request.defaults.adapter = async (config) => {
      expect(config.headers.Authorization).toBe('Bearer stored-token');
      return { data: {}, status: 200, statusText: 'OK', headers: {}, config };
    };
    await request.get('/api/project');
  });

  it('does not treat a malformed 401 response as an authenticated session rejection', async () => {
    request.defaults.adapter = async (config) => {
      throw new AxiosError(
        'request failed',
        'ERR_BAD_RESPONSE',
        config,
        {},
        {
          data: '<html>proxy error</html>',
          status: 401,
          statusText: 'Unauthorized',
          headers: {},
          config,
        }
      );
    };
    await expect(request.get('/api/project')).rejects.toMatchObject({ kind: 'contract_mismatch' });
    expect(handleUnauthorized).not.toHaveBeenCalled();
  });

  it('normalizes an Axios network failure without exposing its transport message', async () => {
    const config = { headers: {} } as InternalAxiosRequestConfig;
    request.defaults.adapter = async () => {
      throw new AxiosError('socket reset', 'ERR_NETWORK', config, {});
    };

    await expect(request.get('/api/project')).rejects.toMatchObject({
      message: '网络连接失败，请检查网络设置',
      code: 'network_error',
      kind: 'network',
    });
    expect(handleUnauthorized).not.toHaveBeenCalled();
  });

  it('passes canceled Axios errors through without rewriting them to network_error', async () => {
    const config = { headers: {} } as InternalAxiosRequestConfig;
    const canceled = new axios.CanceledError('aborted', AxiosError.ERR_CANCELED, config, {});
    request.defaults.adapter = async () => {
      throw canceled;
    };

    const caught = await request.get('/api/project').catch((error: unknown) => error);
    expect(caught).toBe(canceled);
    expect(handleUnauthorized).not.toHaveBeenCalled();
  });
});
