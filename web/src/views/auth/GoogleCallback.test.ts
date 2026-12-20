// @vitest-environment happy-dom
import { createApp, h, nextTick } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import GoogleCallback from './GoogleCallback.vue';

const {
  mockGoogleCallback,
  mockSetToken,
  mockFetchUser,
  mockRouterPush,
  mockRouterReplace,
  mockToastSuccess,
} = vi.hoisted(() => ({
  mockGoogleCallback: vi.fn(),
  mockSetToken: vi.fn(),
  mockFetchUser: vi.fn(),
  mockRouterPush: vi.fn(),
  mockRouterReplace: vi.fn(),
  mockToastSuccess: vi.fn(),
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: mockRouterPush,
      replace: mockRouterReplace,
      resolve: (path: string) => ({
        fullPath: path,
        matched: [{ meta: {} }],
        name: 'Home',
        query: {},
      }),
    }),
  };
});

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    googleCallback: mockGoogleCallback,
  },
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    setToken: mockSetToken,
    fetchUser: mockFetchUser,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: vi.fn(),
  }),
}));

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  return {
    ...actual,
    ApiError: class ApiError extends Error {
      constructor(
        message: string,
        public status?: number,
        public code?: string
      ) {
        super(message);
        this.name = 'ApiError';
      }
    },
  };
});

async function flushMicrotasks() {
  await Promise.resolve();
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

describe('GoogleCallback', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    mockRouterReplace.mockResolvedValue(undefined);
    mockRouterPush.mockResolvedValue(undefined);
    window.history.replaceState({}, '', '/google/callback');
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    vi.useRealTimers();
    unmount?.();
    unmount = undefined;
    window.history.replaceState({}, '', '/');
    container.remove();
  });

  function mountCallback() {
    const app = createApp({ render: () => h(GoogleCallback) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('stops spinner, shows alert with back-to-login button, and clears redirect timer on unmount', async () => {
    vi.useFakeTimers();
    window.history.replaceState({}, '', '/google/callback?error=access_denied');

    mountCallback();
    await flushMicrotasks();

    expect(container.querySelector('.animate-spin')).toBeNull();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('login.googleCancelled')
    );
    const backBtn = container.querySelector('button');
    expect(backBtn?.textContent?.trim()).toBe(i18n.global.t('login.backToLogin'));

    unmount?.();
    unmount = undefined;
    vi.advanceTimersByTime(3000);
    await flushMicrotasks();
    expect(mockRouterPush).not.toHaveBeenCalled();
  });

  it('completes Google callback with AbortSignal and navigates to redirect destination', async () => {
    window.history.replaceState({}, '', '/google/callback?code=code-1&state=state-1');
    mockGoogleCallback.mockResolvedValueOnce({ access_token: 'tok-1', redirect: '/gateway' });
    mockFetchUser.mockResolvedValueOnce({ id: 'u1', username: 'alice', permissions: [] });

    mountCallback();
    await flushMicrotasks();

    expect(mockGoogleCallback).toHaveBeenCalledWith(
      { code: 'code-1', state: 'state-1' },
      expect.any(AbortSignal)
    );
    expect(mockSetToken).toHaveBeenCalledWith('tok-1');
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('login.loginSuccess'));
    expect(mockRouterPush).toHaveBeenCalledWith('/gateway');
  });

  it('renders localized auth_state_changed message when fetchUser returns undefined', async () => {
    vi.useFakeTimers();
    window.history.replaceState({}, '', '/google/callback?code=code-1&state=state-1');
    mockGoogleCallback.mockResolvedValueOnce({ access_token: 'tok-1', redirect: '/' });
    mockFetchUser.mockResolvedValueOnce(undefined);

    mountCallback();
    await flushMicrotasks();

    expect(container.querySelector('.animate-spin')).toBeNull();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('login.authStateChanged')
    );
  });
});
