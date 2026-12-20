// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import Login from './Login.vue';

const {
  mockGetCsrfToken,
  mockGetTurnstileConfig,
  mockStoreLogin,
  mockRouterPush,
  mockToastSuccess,
  mockToastError,
} = vi.hoisted(() => ({
  mockGetCsrfToken: vi.fn(),
  mockGetTurnstileConfig: vi.fn(),
  mockStoreLogin: vi.fn(),
  mockRouterPush: vi.fn(),
  mockToastSuccess: vi.fn(),
  mockToastError: vi.fn(),
}));

vi.mock('/logo-128.png', () => ({ default: '/logo-128.png' }));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: mockRouterPush,
      resolve: (path: string) => ({
        fullPath: path,
        matched: [{ meta: {} }],
        name: 'Home',
        query: {},
      }),
    }),
    useRoute: () => ({ query: {} }),
  };
});

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    getCsrfToken: mockGetCsrfToken,
    getTurnstileConfig: mockGetTurnstileConfig,
  },
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    login: mockStoreLogin,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: mockToastError,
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

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onInput = attrs.onInput as ((event: Event) => void) | undefined;
    return h('div', [
      h('input', {
        id: attrs.id,
        name: attrs.name,
        type: attrs.type,
        value: props.modelValue,
        disabled: Boolean(props.disabled),
        onInput: (event: Event) => {
          onUpdate?.((event.target as HTMLInputElement).value);
          onInput?.(event);
        },
      }),
      slots.trailing?.(),
    ]);
  },
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('Login', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    document.getElementById('cloudflare-turnstile-script')?.remove();
    delete window.turnstile;
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    document.getElementById('cloudflare-turnstile-script')?.remove();
    delete window.turnstile;
    container.remove();
  });

  function mountLogin() {
    const app = createApp({ render: () => h(Login) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('removes failed Turnstile script element so revisiting login can retry cleanly', async () => {
    mockGetCsrfToken.mockResolvedValue({ token: 'csrf-1' });
    mockGetTurnstileConfig.mockResolvedValue({ enabled: true, site_key: 'site-1' });

    const originalAppendChild = document.head.appendChild.bind(document.head);
    let capturedSrc = '';
    const appendSpy = vi
      .spyOn(document.head, 'appendChild')
      .mockImplementation(<T extends Node>(node: T): T => {
        if (node instanceof HTMLScriptElement && node.id === 'cloudflare-turnstile-script') {
          capturedSrc = node.src;
          node.removeAttribute('src');
        }
        return originalAppendChild(node);
      });

    mountLogin();
    await flush();
    appendSpy.mockRestore();

    const script = document.getElementById('cloudflare-turnstile-script');
    expect(script).not.toBeNull();
    expect(capturedSrc).toContain('challenges.cloudflare.com/turnstile');
    script?.dispatchEvent(new Event('error'));
    await flush();

    expect(document.getElementById('cloudflare-turnstile-script')).toBeNull();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('login.initFailed')
    );
  });

  it('aborts init requests on unmount without showing stale initFailed toast', async () => {
    const csrfDeferred = deferred<{ token: string }>();
    let capturedSignal: AbortSignal | undefined;
    mockGetCsrfToken.mockImplementation((signal?: AbortSignal) => {
      capturedSignal = signal;
      return csrfDeferred.promise;
    });
    mockGetTurnstileConfig.mockResolvedValue({ enabled: false, site_key: '' });

    mountLogin();
    await nextTick();

    unmount?.();
    unmount = undefined;
    expect(capturedSignal?.aborted).toBe(true);

    csrfDeferred.reject(new Error('network error'));
    await flush();
    expect(mockToastError).not.toHaveBeenCalled();
  });

  it('prevents double submit, disables inputs while loading, and localizes auth_state_changed', async () => {
    mockGetCsrfToken.mockResolvedValue({ token: 'csrf-1' });
    mockGetTurnstileConfig.mockResolvedValue({ enabled: false, site_key: '' });
    const loginDeferred = deferred<void>();
    mockStoreLogin.mockReturnValueOnce(loginDeferred.promise);

    mountLogin();
    await flush();

    const emailInput = container.querySelector('#email') as HTMLInputElement;
    const passwordInput = container.querySelector('#password') as HTMLInputElement;
    emailInput.value = 'user@example.com';
    emailInput.dispatchEvent(new Event('input'));
    passwordInput.value = 'secret123';
    passwordInput.dispatchEvent(new Event('input'));
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(mockStoreLogin).toHaveBeenCalledTimes(1);
    expect(emailInput.disabled).toBe(true);
    expect(passwordInput.disabled).toBe(true);
    const googleBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('login.googleLogin'))
    );
    expect(googleBtn?.disabled).toBe(true);

    loginDeferred.reject(
      Object.assign(new Error('auth_state_changed'), { code: 'auth_state_changed' })
    );
    await flush();

    expect(mockToastError).toHaveBeenCalledWith(i18n.global.t('login.authStateChanged'));
    expect(emailInput.disabled).toBe(false);
  });
});
