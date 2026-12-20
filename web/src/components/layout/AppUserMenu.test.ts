// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import AppUserMenu from './AppUserMenu.vue';

const {
  mockChangePassword,
  mockLogout,
  mockClearProjects,
  mockClearInit,
  mockRouterReplace,
  mockToastSuccess,
  mockToastError,
  mockAuthState,
} = vi.hoisted(() => ({
  mockChangePassword: vi.fn(),
  mockLogout: vi.fn(),
  mockClearProjects: vi.fn(),
  mockClearInit: vi.fn(),
  mockRouterReplace: vi.fn(),
  mockToastSuccess: vi.fn(),
  mockToastError: vi.fn(),
  mockAuthState: {
    user: { id: 'u-1', username: 'alice', email: 'alice@example.com', permissions: [] },
  },
}));

vi.mock('/logo-128.png', () => ({ default: '/logo-128.png' }));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      replace: mockRouterReplace,
    }),
  };
});

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    get user() {
      return mockAuthState.user;
    },
    changePassword: mockChangePassword,
    logout: mockLogout,
  }),
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => ({
    clearProjects: mockClearProjects,
  }),
}));

vi.mock('@/stores/projectInitialization', () => ({
  useProjectInitializationStore: () => ({
    clear: mockClearInit,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: mockToastError,
  }),
}));

vi.mock('reka-ui', () => ({
  DropdownMenuRoot: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', { 'data-testid': 'user-menu' }, slots.default?.()),
  DropdownMenuTrigger: (props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...props, ...attrs }, slots.default?.()),
  DropdownMenuPortal: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
  DropdownMenuContent: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', { 'data-testid': 'user-menu-content' }, slots.default?.()),
  DropdownMenuSeparator: () => h('hr'),
  DropdownMenuItem: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const onSelect = attrs.onSelect as (() => void) | undefined;
    return h(
      'button',
      {
        type: 'button',
        disabled: Boolean(props.disabled ?? attrs.disabled),
        onClick: () => {
          if (!props.disabled && !attrs.disabled) {
            onSelect?.();
          }
        },
      },
      slots.default?.()
    );
  },
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const open = Boolean(props.open ?? attrs.open);
    const onUpdateOpen = attrs['onUpdate:open'] as ((val: boolean) => void) | undefined;
    if (!open) {
      return null;
    }
    return h('div', { 'data-testid': `dialog-${String(props.title ?? attrs.title ?? '')}` }, [
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'dialog-close-trigger',
          onClick: () => onUpdateOpen?.(false),
        },
        'close'
      ),
      slots.default?.(),
      slots.footer?.(),
    ]);
  },
}));

vi.mock('@/components/ui/AppDialogActions.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const busy = Boolean(props.busy ?? attrs.busy);
    const onCancel = attrs.onCancel as (() => void) | undefined;
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    return h('div', [
      h('button', { type: 'button', disabled: busy, onClick: () => onCancel?.() }, 'cancel'),
      h('button', { type: 'button', disabled: busy, onClick: () => onConfirm?.() }, 'confirm'),
    ]);
  },
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, emit }: SetupContext) =>
    h('input', {
      id: attrs.id,
      type: attrs.type,
      value: props.modelValue ?? attrs['model-value'] ?? '',
      disabled: Boolean(props.disabled ?? attrs.disabled),
      autocomplete: attrs.autocomplete,
      'aria-invalid': attrs['aria-invalid'],
      'aria-describedby': attrs['aria-describedby'],
      onInput: (event: Event) =>
        emit('update:modelValue', (event.target as HTMLInputElement).value),
    }),
}));

async function flush() {
  await Promise.resolve();
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

describe('AppUserMenu', () => {
  const containers: HTMLElement[] = [];

  function mountMenu(collapsed = false) {
    const container = document.createElement('div');
    document.body.appendChild(container);
    containers.push(container);
    const state = reactive({ collapsed });
    const app = createApp(() => h(AppUserMenu, { collapsed: state.collapsed }));
    app.use(i18n);
    app.mount(container);
    return {
      container,
      unmount: () => app.unmount(),
    };
  }

  beforeEach(() => {
    vi.clearAllMocks();
    mockChangePassword.mockResolvedValue(undefined);
    mockLogout.mockResolvedValue(undefined);
    mockRouterReplace.mockResolvedValue(undefined);
  });

  afterEach(() => {
    for (const container of containers.splice(0)) {
      container.remove();
    }
  });

  it('validates password via form submit, clears field errors on input, and submits untrimmed values with AbortSignal', async () => {
    const { container, unmount } = mountMenu();

    const changeBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('user.changePassword'))
    );
    changeBtn?.click();
    await flush();

    const form = container.querySelector('form') as HTMLFormElement;
    expect(form).not.toBeNull();
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    const alerts = container.querySelectorAll('[role="alert"]');
    expect(alerts.length).toBe(3);
    expect(mockChangePassword).not.toHaveBeenCalled();

    const inputs = container.querySelectorAll('input');
    expect(inputs.length).toBe(3);
    const [oldInput, newInput, confirmInput] = Array.from(inputs) as [
      HTMLInputElement,
      HTMLInputElement,
      HTMLInputElement,
    ];
    expect(oldInput.getAttribute('aria-invalid')).toBe('true');

    oldInput.value = ' old-pass ';
    oldInput.dispatchEvent(new Event('input'));
    await flush();
    expect(oldInput.getAttribute('aria-invalid')).toBeNull();

    newInput.value = ' new-pass ';
    newInput.dispatchEvent(new Event('input'));
    confirmInput.value = ' new-pass ';
    confirmInput.dispatchEvent(new Event('input'));
    await flush();

    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(mockChangePassword).toHaveBeenCalledTimes(1);
    const [oldArg, newArg, signalArg] = mockChangePassword.mock.calls[0] as [
      string,
      string,
      AbortSignal,
    ];
    expect(oldArg).toBe(' old-pass ');
    expect(newArg).toBe(' new-pass ');
    expect(signalArg).toBeInstanceOf(AbortSignal);
    expect(mockToastSuccess).toHaveBeenCalledTimes(1);
    expect(container.querySelector('form')).toBeNull();

    unmount();
  });

  it('blocks closing password dialog while busy, aborts on unmount, and guards logout order & re-entry', async () => {
    let resolveChange!: () => void;
    mockChangePassword.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveChange = resolve;
      })
    );

    const { container, unmount } = mountMenu();
    const changeBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('user.changePassword'))
    );
    changeBtn?.click();
    await flush();

    const [oldInput, newInput, confirmInput] = Array.from(container.querySelectorAll('input')) as [
      HTMLInputElement,
      HTMLInputElement,
      HTMLInputElement,
    ];
    oldInput.value = 'oldpass';
    oldInput.dispatchEvent(new Event('input'));
    newInput.value = 'newpass';
    newInput.dispatchEvent(new Event('input'));
    confirmInput.value = 'newpass';
    confirmInput.dispatchEvent(new Event('input'));
    await flush();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    const signal = mockChangePassword.mock.calls[0]?.[2] as AbortSignal;
    expect(signal.aborted).toBe(false);

    // Busy lock blocks closing
    (container.querySelector('[data-testid="dialog-close-trigger"]') as HTMLButtonElement).click();
    await flush();
    expect(container.querySelector('form')).not.toBeNull();

    // Unmount aborts in-flight password request
    unmount();
    expect(signal.aborted).toBe(true);
    resolveChange();

    // Verify logout order and re-entry guard
    const order: string[] = [];
    let resolveLogout!: () => void;
    mockClearProjects.mockImplementation(() => order.push('projects'));
    mockClearInit.mockImplementation(() => order.push('init'));
    mockLogout.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          order.push('logout');
          resolveLogout = resolve;
        })
    );
    mockRouterReplace.mockImplementation(async () => {
      order.push('replace');
    });

    const second = mountMenu();
    const logoutBtn = Array.from(second.container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('user.logout'))
    );
    logoutBtn?.click();
    logoutBtn?.click();
    await flush();
    expect(mockLogout).toHaveBeenCalledTimes(1);

    resolveLogout();
    await flush();
    expect(order).toEqual(['projects', 'init', 'logout', 'replace']);
    expect(mockRouterReplace).toHaveBeenCalledWith('/login');

    second.unmount();
  });
});
