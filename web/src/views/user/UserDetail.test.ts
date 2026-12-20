// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, ref, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { roleApi } from '@/api/role/role';
import { userApi } from '@/api/user/user';
import { PERMISSIONS } from '@/constants/permissions';
import type { UserResp } from '@/gen/proto/orbit/v1/user/user';
import i18n from '@/i18n';
import { useAuthStore } from '@/stores/auth';
import UserDetail from './UserDetail.vue';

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
    default: { get: vi.fn(), put: vi.fn(), delete: vi.fn() },
  };
});

vi.mock('@/api/user/user', () => ({
  userApi: {
    get: vi.fn(),
    update: vi.fn(),
    updateRoles: vi.fn(),
    disable: vi.fn(),
    enable: vi.fn(),
    delete: vi.fn(),
  },
}));

vi.mock('@/api/role/role', () => ({
  roleApi: {
    list: vi.fn(),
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
  default: (props: { id?: string; modelValue?: string; 'model-value'?: string }) =>
    h('select', { id: props.id, value: props.modelValue ?? props['model-value'] ?? '' }),
}));

vi.mock('./components/UserRolesCard.vue', () => ({
  default: (props: { editable?: boolean; onEdit?: () => void }) =>
    h('div', { 'data-roles-card': 'true', 'data-editable': String(Boolean(props.editable)) }, [
      props.editable
        ? h('button', { type: 'button', 'data-edit-roles': 'true', onClick: props.onEdit }, 'roles')
        : null,
    ]),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeUser(id: string, username: string): UserResp {
  return {
    id,
    username,
    email: `${username}@example.com`,
    status: 'enabled',
    auth_source: 'local',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_login_at: '',
    roles: ['admin'],
    role_items: [{ id: 'r1', code: 'admin', name: 'Admin', permission_codes: ['user:read'] }],
    permissions: ['user:read'],
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountDetail(initialId: string, permissions: string[]) {
  const pinia = createPinia();
  setActivePinia(pinia);
  const authStore = useAuthStore();
  authStore.user = {
    id: 'actor',
    username: 'actor',
    email: 'actor@example.com',
    permissions,
  } as never;
  const userId = ref(initialId);
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () => h(UserDetail, { id: userId.value }),
  });
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    userId,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('UserDetail', () => {
  beforeEach(() => {
    routerPush.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(userApi.get).mockReset();
    vi.mocked(userApi.update).mockReset();
    vi.mocked(userApi.updateRoles).mockReset();
    vi.mocked(userApi.delete).mockReset();
    vi.mocked(roleApi.list).mockReset();
  });

  it('requires USER_WRITE for canAssignRoles and lazy-loads role options only when opening roles dialog', async () => {
    vi.mocked(userApi.get).mockResolvedValueOnce(makeUser('u1', 'alice'));
    const noUserWrite = mountDetail('u1', [PERMISSIONS.ROLE_READ, PERMISSIONS.ROLE_WRITE]);
    await flush();

    expect(
      noUserWrite.container.querySelector('[data-roles-card]')?.getAttribute('data-editable')
    ).toBe('false');
    expect(roleApi.list).not.toHaveBeenCalled();
    noUserWrite.unmount();

    vi.mocked(userApi.get).mockResolvedValueOnce(makeUser('u1', 'alice'));
    vi.mocked(roleApi.list).mockResolvedValueOnce({
      items: [
        {
          id: 'r1',
          code: 'admin',
          name: 'Admin',
          description: '',
          permission_codes: [],
          created_at: '',
          updated_at: '',
        },
      ],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });
    const fullAdmin = mountDetail('u1', [
      PERMISSIONS.USER_WRITE,
      PERMISSIONS.ROLE_READ,
      PERMISSIONS.ROLE_WRITE,
    ]);
    await flush();

    expect(
      fullAdmin.container.querySelector('[data-roles-card]')?.getAttribute('data-editable')
    ).toBe('true');
    expect(roleApi.list).not.toHaveBeenCalled();

    (fullAdmin.container.querySelector('[data-edit-roles]') as HTMLButtonElement).click();
    await flush();
    expect(roleApi.list).toHaveBeenCalledTimes(1);
    fullAdmin.unmount();
  });

  it('reloads and closes dialogs on props.id change, consumes update response without refetch, and supports error retry', async () => {
    vi.mocked(userApi.get)
      .mockRejectedValueOnce(new Error('Detail error'))
      .mockResolvedValueOnce(makeUser('u1', 'alice'))
      .mockResolvedValueOnce(makeUser('u2', 'bob'));
    vi.mocked(userApi.update).mockResolvedValueOnce(makeUser('u1', 'alice-updated'));

    const view = mountDetail('u1', [PERMISSIONS.USER_WRITE]);
    await flush();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('Detail error');
    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await flush();
    expect(view.container.textContent).toContain('alice');

    // Open edit dialog and submit -> directly consumes userApi.update response without extra userApi.get
    const editBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.edit'))
    );
    editBtn?.click();
    await nextTick();

    const editDialog = view.container.querySelector(
      `[data-dialog="${i18n.global.t('userManagement.edit')}"]`
    );
    editDialog?.querySelector('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(userApi.get).toHaveBeenCalledTimes(2);
    expect(view.container.textContent).toContain('alice-updated');

    // Open delete dialog then switch props.id -> dialog closes and u2 loads
    const deleteBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.delete'))
    );
    deleteBtn?.click();
    await nextTick();
    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('common.delete')}"]`)
    ).not.toBeNull();

    view.userId.value = 'u2';
    await flush();

    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('common.delete')}"]`)
    ).toBeNull();
    expect(view.container.textContent).toContain('bob');
    view.unmount();
  });
});
