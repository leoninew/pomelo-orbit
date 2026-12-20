// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { userApi } from '@/api/user/user';
import { PERMISSIONS } from '@/constants/permissions';
import type { UserListResp } from '@/gen/proto/orbit/v1/user/user';
import i18n from '@/i18n';
import { useAuthStore } from '@/stores/auth';
import UserPage from './UserPage.vue';

const { routerPush, toastSuccess, toastError } = vi.hoisted(() => ({
  routerPush: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: routerPush,
    }),
  };
});

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  class MockApiError extends Error {
    code?: string;
    constructor(message: string, _status?: number, code?: string) {
      super(message);
      this.code = code;
    }
  }
  return {
    ...actual,
    ApiError: MockApiError,
    default: { get: vi.fn(), post: vi.fn(), put: vi.fn() },
  };
});

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_: unknown, { slots }: SetupContext) =>
    h('div', { 'data-toolbar': 'true' }, slots.default?.()),
}));

vi.mock('@/api/user/user', () => ({
  userApi: {
    list: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    disable: vi.fn(),
    enable: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-dialog': props.title }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: {
    id?: string;
    modelValue?: string;
    'model-value'?: string;
    'onUpdate:modelValue'?: (value: string) => void;
  }) =>
    h('select', {
      id: props.id,
      value: props.modelValue ?? props['model-value'] ?? '',
      onChange: (event: Event) =>
        props['onUpdate:modelValue']?.((event.target as HTMLSelectElement).value),
    }),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: { current?: number; total?: number; onChangePage?: (page: number) => void }) =>
    h('div', { 'data-pagination': String(props.total ?? 0) }, [
      h(
        'button',
        {
          type: 'button',
          'data-next-page': 'true',
          onClick: () => props.onChangePage?.((props.current ?? 1) + 1),
        },
        'next'
      ),
    ]),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeUserItem(overrides: Partial<UserListResp> = {}): UserListResp {
  return {
    id: 'u1',
    username: 'alice',
    email: 'alice@example.com',
    status: 'enabled',
    auth_source: 'local',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_login_at: '',
    role_items: [],
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountPage(permissions: string[] = [PERMISSIONS.USER_READ, PERMISSIONS.USER_WRITE]) {
  const pinia = createPinia();
  setActivePinia(pinia);
  const authStore = useAuthStore();
  authStore.user = {
    id: 'u1',
    username: 'alice',
    email: 'alice@example.com',
    permissions,
  } as never;
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp(UserPage);
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    authStore,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('UserPage', () => {
  beforeEach(() => {
    routerPush.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(userApi.list).mockReset();
    vi.mocked(userApi.create).mockReset();
    vi.mocked(userApi.update).mockReset();
  });

  it('shows retryable error state without duplicate toast or pagination and isolates appliedSearch on pagination', async () => {
    vi.mocked(userApi.list)
      .mockRejectedValueOnce(new Error('Users list down'))
      .mockResolvedValueOnce({
        items: [makeUserItem()],
        total: 20,
        page: 1,
        per_page: 10,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [makeUserItem({ id: 'u2', username: 'bob' })],
        total: 20,
        page: 2,
        per_page: 10,
        pages: 2,
      });

    const view = mountPage();
    await flush();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Users list down'
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(view.container.querySelector('[data-pagination]')).toBeNull();

    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await flush();
    expect(view.container.querySelector('[data-pagination="20"]')).not.toBeNull();

    // Type search text WITHOUT submitting -> pagination must NOT send unsubmitted text
    const searchInput = view.container.querySelector('input') as HTMLInputElement;
    searchInput.value = 'unsubmitted';
    searchInput.dispatchEvent(new Event('input'));
    await nextTick();

    (view.container.querySelector('[data-next-page]') as HTMLButtonElement).click();
    await flush();
    expect(userApi.list).toHaveBeenLastCalledWith(
      { page: 2, per_page: 10, search: undefined },
      expect.any(AbortSignal)
    );
    view.unmount();
  });

  it('creates user with untrimmed password and isolates authStore.fetchUser failure on self-edit', async () => {
    const longEmail = `${'a'.repeat(40)}@example.com`;
    vi.mocked(userApi.list).mockResolvedValueOnce({
      items: [makeUserItem()],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    vi.mocked(userApi.create).mockResolvedValueOnce({
      ...makeUserItem({ id: 'u-new', username: 'charlie', email: longEmail }),
      roles: [],
      permissions: [],
    });
    vi.mocked(userApi.update).mockResolvedValueOnce({
      ...makeUserItem({ id: 'u1', username: 'alice-renamed' }),
      roles: [],
      permissions: [],
    });

    const view = mountPage();
    await flush();
    vi.spyOn(view.authStore, 'fetchUser').mockRejectedValueOnce(
      new Error('Profile refresh failed')
    );

    // Create user with email > 36 chars and password with leading/trailing spaces
    const createBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('userManagement.create'))
    );
    createBtn?.click();
    await nextTick();

    const createDialog = view.container.querySelector(
      `[data-dialog="${i18n.global.t('userManagement.create')}"]`
    );
    const inputs = createDialog?.querySelectorAll('input') ?? [];
    const usernameInput = inputs[0] as HTMLInputElement;
    const emailInput = inputs[1] as HTMLInputElement;
    const passwordInput = inputs[2] as HTMLInputElement;
    expect(emailInput.maxLength).toBe(255);
    expect(passwordInput.maxLength).toBe(36);

    usernameInput.value = 'charlie';
    usernameInput.dispatchEvent(new Event('input'));
    emailInput.value = longEmail;
    emailInput.dispatchEvent(new Event('input'));
    passwordInput.value = '  secret  ';
    passwordInput.dispatchEvent(new Event('input'));
    await nextTick();

    createDialog?.querySelector('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(userApi.create).toHaveBeenCalledWith(
      { username: 'charlie', email: longEmail, password: '  secret  ' },
      expect.any(AbortSignal)
    );
    expect(routerPush).toHaveBeenCalledWith({ name: 'UserDetail', params: { id: 'u-new' } });

    // Edit self: even if authStore.fetchUser rejects, update succeeds without setting edit error
    const editBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.edit'))
    );
    editBtn?.click();
    await nextTick();

    const editDialog = view.container.querySelector(
      `[data-dialog="${i18n.global.t('userManagement.edit')}"]`
    );
    const editUsername = editDialog?.querySelector('input') as HTMLInputElement;
    editUsername.value = 'alice-renamed';
    editUsername.dispatchEvent(new Event('input'));
    await nextTick();

    editDialog?.querySelector('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(toastSuccess).toHaveBeenCalledWith(i18n.global.t('userManagement.updated'));
    expect(view.container.textContent).toContain('alice-renamed');
    view.unmount();
  });
});
