// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { authApi } from '@/api/auth/auth';
import type { UserInfoResp } from '@/gen/proto/orbit/v1/auth/auth';
import { AUTH_STATE_CHANGED_CODE, useAuthStore } from './auth';

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    getCurrentUser: vi.fn(),
    login: vi.fn(),
    logout: vi.fn(),
    changePassword: vi.fn(),
  },
}));

const profile: UserInfoResp = {
  id: 'user-1',
  username: 'user',
  email: 'user@example.com',
  auth_source: 'local',
  created_at: '',
  roles: [],
  permissions: ['user:read'],
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

let store: ReturnType<typeof useAuthStore>;

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  vi.resetAllMocks();
  store = useAuthStore();
});
afterEach(() => store.$dispose());

describe('auth session', () => {
  it('loads the profile for the signed-in session', async () => {
    store.setToken('session-token');
    vi.mocked(authApi.getCurrentUser).mockResolvedValue(profile);
    expect(await store.fetchUser()).toEqual(profile);
    expect(store.hasPermission('user:read')).toBe(true);
  });

  it('reads a new stored session and invalidates the previous user permissions', () => {
    store.setToken('previous-token');
    store.user = profile;
    localStorage.setItem('pomelo_orbit_token', 'new-token');
    expect(store.syncToken()).toBe('new-token');
    expect(store.user).toBeUndefined();
    expect(store.hasPermission('user:read')).toBe(false);
  });

  it('observes login and logout notifications from other tabs', () => {
    localStorage.setItem('pomelo_orbit_token', 'other-tab-token');
    window.dispatchEvent(
      new StorageEvent('storage', {
        key: 'pomelo_orbit_token',
        storageArea: localStorage,
      })
    );
    expect(store.token).toBe('other-tab-token');
    localStorage.clear();
    window.dispatchEvent(new StorageEvent('storage', { key: null, storageArea: localStorage }));
    expect(store.isAuthenticated).toBe(false);
  });

  it('preserves the token and cached profile when loading the user fails', async () => {
    store.setToken('valid-token');
    store.user = profile;
    const error = new Error('Network unavailable');
    vi.mocked(authApi.getCurrentUser).mockRejectedValue(error);
    await expect(store.fetchUser()).rejects.toBe(error);
    expect(store.token).toBe('valid-token');
    expect(localStorage.getItem('pomelo_orbit_token')).toBe('valid-token');
    expect(store.user).toEqual(profile);
  });

  it('reports profile loading failure instead of reporting login success', async () => {
    vi.mocked(authApi.login).mockResolvedValue({ access_token: 'new-token', token_type: 'bearer' });
    vi.mocked(authApi.getCurrentUser).mockRejectedValue(new Error('Service unavailable'));
    await expect(store.login('user@example.com', 'password', 'csrf')).rejects.toThrow(
      'Service unavailable'
    );
    expect(store.token).toBe('new-token');
  });

  it('ignores stale concurrent fetchUser responses under the same token', async () => {
    store.setToken('same-token');
    const first = deferred<UserInfoResp>();
    const second = deferred<UserInfoResp>();
    vi.mocked(authApi.getCurrentUser)
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);

    const p1 = store.fetchUser();
    const p2 = store.fetchUser();

    const newerProfile: UserInfoResp = { ...profile, username: 'newer' };
    second.resolve(newerProfile);
    expect(await p2).toEqual(newerProfile);

    first.resolve({ ...profile, username: 'stale' });
    expect(await p1).toBeUndefined();
    expect(store.user).toEqual(newerProfile);
  });

  it('throws auth_state_changed ApiError when login token changes before fetchUser resolves', async () => {
    vi.mocked(authApi.login).mockResolvedValue({ access_token: 'token-a', token_type: 'bearer' });
    const pendingUser = deferred<UserInfoResp>();
    vi.mocked(authApi.getCurrentUser).mockReturnValueOnce(pendingUser.promise);

    const loginPromise = store.login('user@example.com', 'password', 'csrf');
    await Promise.resolve();
    localStorage.setItem('pomelo_orbit_token', 'token-b');
    pendingUser.resolve(profile);

    await expect(loginPromise).rejects.toMatchObject({ code: AUTH_STATE_CHANGED_CODE });
  });

  it('skips logout API when no token exists and deduplicates concurrent logout calls', async () => {
    await store.logout();
    expect(authApi.logout).not.toHaveBeenCalled();

    store.setToken('active-token');
    store.user = profile;
    const pendingLogout = deferred<void>();
    vi.mocked(authApi.logout).mockReturnValueOnce(pendingLogout.promise);

    const first = store.logout();
    const second = store.logout();
    expect(authApi.logout).toHaveBeenCalledTimes(1);

    pendingLogout.resolve();
    await Promise.all([first, second]);
    expect(store.token).toBeNull();
    expect(store.user).toBeUndefined();
  });

  it('clears token and delegates changePassword with optional signal', async () => {
    store.setToken('token-x');
    store.user = profile;
    store.clearToken();
    expect(store.token).toBeNull();
    expect(store.user).toBeUndefined();
    expect(localStorage.getItem('pomelo_orbit_token')).toBeNull();

    const controller = new AbortController();
    vi.mocked(authApi.changePassword).mockResolvedValueOnce(undefined);
    await store.changePassword('oldpass', 'newpass', controller.signal);
    expect(authApi.changePassword).toHaveBeenCalledWith(
      { old_password: 'oldpass', new_password: 'newpass' },
      controller.signal
    );
  });

  it('degrades safely when localStorage throws SecurityError', () => {
    const getSpy = vi.spyOn(localStorage, 'getItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });
    const setSpy = vi.spyOn(localStorage, 'setItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });
    const removeSpy = vi.spyOn(localStorage, 'removeItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });

    try {
      expect(() => store.setToken('token-y')).not.toThrow();
      expect(store.syncToken()).toBeNull();
      expect(() => store.clearToken()).not.toThrow();
      expect(store.token).toBeNull();
    } finally {
      getSpy.mockRestore();
      setSpy.mockRestore();
      removeSpy.mockRestore();
    }
  });
});
