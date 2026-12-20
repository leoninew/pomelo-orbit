import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const { authStore, handleUnauthorized } = vi.hoisted(() => ({
  authStore: { syncToken: vi.fn() },
  handleUnauthorized: vi.fn(),
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}));

vi.mock('@/utils/handle-unauthorized', () => ({
  handleUnauthorized,
}));

import request from '@/utils/request';
import { isAbortError, isHttpErrorResponse, toApiError } from '@/utils/api-error';

const originalAdapter = request.defaults.adapter;
afterEach(() => {
  request.defaults.adapter = originalAdapter;
});

describe('HTTP error contract', () => {
  beforeEach(() => {
    authStore.syncToken.mockReturnValue(null);
    handleUnauthorized.mockReset();
    handleUnauthorized.mockReturnValue(true);
  });

  it('retains status, code, and request ID from a valid response', () => {
    const error = toApiError(409, {
      code: 'version_already_published',
      error: 'Version is already published.',
      requestId: 'request-2',
    });

    expect(error).toMatchObject({
      message: 'Version is already published.',
      status: 409,
      code: 'version_already_published',
      requestId: 'request-2',
      kind: 'api',
    });
  });

  it('normalizes a malformed error response as a contract mismatch', () => {
    expect(isHttpErrorResponse({ message: 'unexpected response' })).toBe(false);
    expect(toApiError(500, { message: 'unexpected response' })).toMatchObject({
      message: '服务响应格式异常',
      status: 500,
      code: 'contract_mismatch',
      kind: 'contract_mismatch',
    });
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
    expect(isAbortError(caught)).toBe(true);
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isAbortError({ name: 'AbortError' })).toBe(true);
    expect(isAbortError({ name: 'CanceledError' })).toBe(true);
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError({ code: 'request_aborted' })).toBe(true);
    expect(isAbortError(new Error('other'))).toBe(false);
    expect(handleUnauthorized).not.toHaveBeenCalled();
  });
});
