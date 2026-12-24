import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { authApi } from './auth';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('authApi', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('forwards AbortSignal across read endpoints', async () => {
    const controller = new AbortController();
    await authApi.getCsrfToken(controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/csrf-token', { signal: controller.signal });

    await authApi.getTurnstileConfig(controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/turnstile-config', {
      signal: controller.signal,
    });

    await authApi.getCurrentUser(controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/me', { signal: controller.signal });

    await authApi.listLoginHistory({ page: 2, per_page: 20, search: 'admin' }, controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/login-history', {
      params: { page: 2, per_page: 20, search: 'admin' },
      signal: controller.signal,
    });

    await authApi.listMcpAccessTokens(controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/mcp-access-token', {
      signal: controller.signal,
    });

    await authApi.getMcpHttpConfig(controller.signal);
    expect(request.get).toHaveBeenCalledWith('/api/auth/mcp-http-config', {
      signal: controller.signal,
    });
  });

  it('sends login, logout, changePassword, and createMcpAccessToken payloads with signal', async () => {
    const controller = new AbortController();
    await authApi.login(
      { email: 'a@b.com', password: 'secret', csrf_token: 'csrf', turnstile_token: '' },
      controller.signal
    );
    expect(request.post).toHaveBeenCalledWith(
      '/api/auth/login',
      { email: 'a@b.com', password: 'secret', csrf_token: 'csrf', turnstile_token: '' },
      { signal: controller.signal }
    );

    await authApi.logout({}, controller.signal);
    expect(request.post).toHaveBeenCalledWith(
      '/api/auth/logout',
      {},
      { signal: controller.signal }
    );

    await authApi.changePassword({ old_password: 'old', new_password: 'new' }, controller.signal);
    expect(request.put).toHaveBeenCalledWith(
      '/api/auth/password',
      { old_password: 'old', new_password: 'new' },
      { signal: controller.signal }
    );

    await authApi.createMcpAccessToken({ name: 'Local', expires_in_days: 30 }, controller.signal);
    expect(request.post).toHaveBeenCalledWith(
      '/api/auth/mcp-access-token',
      { name: 'Local', expires_in_days: 30 },
      { signal: controller.signal }
    );
  });

  it('encodes token id on revokeMcpAccessToken and passes withCredentials on googleCallback', async () => {
    const controller = new AbortController();
    await authApi.revokeMcpAccessToken('tok/a b#1', controller.signal);
    expect(request.delete).toHaveBeenCalledWith('/api/auth/mcp-access-token/tok%2Fa%20b%231', {
      signal: controller.signal,
    });

    await authApi.googleCallback({ code: 'c1', state: 's1' }, controller.signal);
    expect(request.post).toHaveBeenCalledWith(
      '/api/auth/google/callback',
      { code: 'c1', state: 's1' },
      { withCredentials: true, signal: controller.signal }
    );
  });
});
