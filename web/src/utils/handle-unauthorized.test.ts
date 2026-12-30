import { beforeEach, describe, expect, it, vi } from 'vitest';

const { authStore, projectStore, projectInitializationStore, router } = vi.hoisted(() => ({
  authStore: { clearToken: vi.fn(), syncToken: vi.fn() },
  projectStore: { clearProjects: vi.fn() },
  projectInitializationStore: { clear: vi.fn() },
  router: {
    currentRoute: { value: {} },
    replace: vi.fn(() => Promise.resolve()),
    resolve: vi.fn((path: string) => {
      const target = new URL(path, 'http://pomelo-orbit.local');
      if (target.pathname === '/login') {
        return {
          fullPath: `${target.pathname}${target.search}${target.hash}`,
          matched: [{ meta: { public: true } }],
          name: 'Login',
          query: { redirect: target.searchParams.get('redirect') ?? undefined },
        };
      }
      if (target.pathname === '/gateway') {
        return {
          fullPath: `${target.pathname}${target.search}${target.hash}`,
          matched: [{ meta: {} }],
          name: 'Gateway',
          query: {},
        };
      }
      return { fullPath: path, matched: [], name: undefined, query: {} };
    }),
  },
}));

import {
  handleUnauthorized,
  registerUnauthorizedHandlers,
  registerUnauthorizedRouter,
} from './handle-unauthorized';

describe('handleUnauthorized', () => {
  beforeEach(() => {
    registerUnauthorizedRouter(router as never);
    registerUnauthorizedHandlers({
      getToken: () => authStore.syncToken(),
      clearSession: () => {
        authStore.clearToken();
        projectStore.clearProjects();
        projectInitializationStore.clear();
      },
    });
    authStore.clearToken.mockReset();
    authStore.syncToken.mockReturnValue('current-token');
    projectStore.clearProjects.mockReset();
    projectInitializationStore.clear.mockReset();
    router.replace.mockClear();
  });

  it('replaces a protected route with login while preserving its destination', () => {
    router.currentRoute.value = {
      fullPath: '/gateway?status=healthy',
      name: 'Gateway',
      query: {},
    };

    expect(handleUnauthorized('current-token')).toBe(true);

    expect(authStore.clearToken).toHaveBeenCalledTimes(1);
    expect(projectStore.clearProjects).toHaveBeenCalledTimes(1);
    expect(projectInitializationStore.clear).toHaveBeenCalledTimes(1);
    expect(router.replace).toHaveBeenCalledWith({
      name: 'Login',
      query: { redirect: '/gateway?status=healthy' },
    });
  });

  it('normalizes a nested login redirect instead of appending another redirect layer', () => {
    router.currentRoute.value = {
      fullPath: '/login?redirect=/login?redirect=/gateway',
      name: 'Login',
      query: { redirect: '/login?redirect=/gateway' },
    };

    handleUnauthorized('current-token');

    expect(authStore.clearToken).toHaveBeenCalledTimes(1);
    expect(router.replace).toHaveBeenCalledWith({
      name: 'Login',
      query: { redirect: '/gateway' },
    });
  });

  it('does not navigate when login already has a valid redirect target', () => {
    router.currentRoute.value = {
      fullPath: '/login?redirect=/gateway',
      name: 'Login',
      query: { redirect: '/gateway' },
    };

    handleUnauthorized('current-token');

    expect(authStore.clearToken).toHaveBeenCalledTimes(1);
    expect(router.replace).not.toHaveBeenCalled();
  });

  it.each(['old-token', null])(
    'preserves the current session for a rejected %s request',
    (token) => {
      expect(handleUnauthorized(token)).toBe(false);
      expect(authStore.clearToken).not.toHaveBeenCalled();
      expect(projectStore.clearProjects).not.toHaveBeenCalled();
      expect(projectInitializationStore.clear).not.toHaveBeenCalled();
      expect(router.replace).not.toHaveBeenCalled();
    }
  );

  it('clears session safely when no router is registered', () => {
    registerUnauthorizedRouter(null);
    expect(handleUnauthorized('current-token')).toBe(true);
    expect(authStore.clearToken).toHaveBeenCalledTimes(1);
    expect(projectStore.clearProjects).toHaveBeenCalledTimes(1);
    expect(projectInitializationStore.clear).toHaveBeenCalledTimes(1);
    expect(router.replace).not.toHaveBeenCalled();
  });
});
