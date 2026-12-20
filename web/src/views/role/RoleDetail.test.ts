// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';
import i18n from '@/i18n';
import RoleDetail from './RoleDetail.vue';
import type { RoleFormValue } from './roleForm';

const {
  mockGet,
  mockListPermissions,
  mockUpdate,
  mockDelete,
  mockFetchUser,
  mockRouterPush,
  mockToastSuccess,
  formDialogProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockGet: vi.fn(),
  mockListPermissions: vi.fn(),
  mockUpdate: vi.fn(),
  mockDelete: vi.fn(),
  mockFetchUser: vi.fn(),
  mockRouterPush: vi.fn(),
  mockToastSuccess: vi.fn(),
  formDialogProps: { current: {} as Record<string, unknown> },
  deleteDialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return { ...actual, useRouter: () => ({ push: mockRouterPush }) };
});

vi.mock('@/api/role/role', () => ({
  roleApi: {
    get: mockGet,
    listPermissions: mockListPermissions,
    update: mockUpdate,
    delete: mockDelete,
  },
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    hasPermission: () => true,
    fetchUser: mockFetchUser,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/DetailPageHeader.vue', () => ({
  default: (props: { title?: string }) => h('h1', props.title),
}));

vi.mock('@/components/ui/DetailInfoCard.vue', () => ({
  default: (props: { title?: string; editable?: boolean }, { attrs, slots }: SetupContext) => {
    const onEdit = attrs.onEdit as (() => void) | undefined;
    return h('section', { 'data-card': props.title }, [
      props.editable
        ? h(
            'button',
            {
              type: 'button',
              'data-testid': `edit-${props.title}`,
              onClick: () => onEdit?.(),
            },
            'edit'
          )
        : null,
      slots.default?.(),
    ]);
  },
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-testid': 'perm-dialog' }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/AppDialogActions.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    return h(
      'button',
      {
        type: 'button',
        'data-testid': 'perm-confirm',
        disabled: Boolean(props.busy) || Boolean(props['confirm-disabled']),
        onClick: () => onConfirm?.(),
      },
      'save'
    );
  },
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: (props: { message?: string }) => h('div', { 'data-testid': 'empty' }, props.message),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppBadge.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', { 'data-testid': 'badge' }, slots.default?.()),
}));

vi.mock('./components/RoleFormDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    formDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'form-dialog' });
  },
}));

vi.mock('./components/RoleDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeRole(id = 'role-1', name = 'Admin', codes = ['role:read']): RoleResp {
  return {
    id,
    code: id,
    name,
    description: 'desc',
    created_at: '2026-12-17T00:00:00Z',
    updated_at: '2026-12-17T00:00:00Z',
    permission_codes: codes,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('RoleDetail', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    formDialogProps.current = {};
    deleteDialogProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountDetail(id = 'role-1') {
    const state = reactive({ id });
    const app = createApp({ render: () => h(RoleDetail, { id: state.id }) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state };
  }

  it('reloads and closes open dialogs when props.id changes and consumes update response without refetching', async () => {
    mockGet
      .mockResolvedValueOnce(makeRole('role-1', 'Role One'))
      .mockResolvedValueOnce(makeRole('role-2', 'Role Two'));
    mockUpdate.mockResolvedValueOnce(makeRole('role-2', 'Role Two Updated'));
    mockFetchUser.mockResolvedValue(undefined);

    const { state } = mountDetail('role-1');
    await flush();

    expect(mockListPermissions).not.toHaveBeenCalled();
    const basicEditBtn = container.querySelector(
      `[data-testid="edit-${i18n.global.t('roleManagement.basicInfo')}"]`
    ) as HTMLButtonElement;
    basicEditBtn.click();
    await nextTick();
    expect(formDialogProps.current.open).toBe(true);

    state.id = 'role-2';
    await flush();

    expect(formDialogProps.current.open).toBe(false);
    expect(mockGet).toHaveBeenLastCalledWith('role-2', expect.any(AbortSignal));
    expect(container.textContent).toContain('Role Two');

    const basicEditBtn2 = container.querySelector(
      `[data-testid="edit-${i18n.global.t('roleManagement.basicInfo')}"]`
    ) as HTMLButtonElement;
    basicEditBtn2.click();
    await nextTick();
    const onSubmit = formDialogProps.current.onSubmit as (value: RoleFormValue) => Promise<void>;
    await onSubmit({ code: 'role-2', name: 'Role Two Updated', description: 'desc' });
    await flush();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(container.textContent).toContain('Role Two Updated');
  });

  it('lazy-loads permissions with retry, disables confirm on error/empty, and isolates fetchUser failure on delete', async () => {
    mockGet.mockResolvedValueOnce(makeRole('role-1', 'Admin', ['role:read']));
    mockListPermissions
      .mockRejectedValueOnce(new Error('perm boom'))
      .mockResolvedValueOnce({ items: [] });
    mockDelete.mockResolvedValueOnce(undefined);
    mockFetchUser.mockRejectedValueOnce(new Error('me failed'));
    mockRouterPush.mockResolvedValueOnce(undefined);

    mountDetail('role-1');
    await flush();

    const permEditBtn = container.querySelector(
      `[data-testid="edit-${i18n.global.t('roleManagement.permissions')}"]`
    ) as HTMLButtonElement;
    permEditBtn.click();
    await flush();

    expect(mockListPermissions).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('perm boom');
    expect(
      (container.querySelector('[data-testid="perm-confirm"]') as HTMLButtonElement).disabled
    ).toBe(true);

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(mockListPermissions).toHaveBeenCalledTimes(2);
    expect(
      (container.querySelector('[data-testid="perm-confirm"]') as HTMLButtonElement).disabled
    ).toBe(true);

    const deleteBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteBtn?.click();
    await nextTick();

    const onConfirm = deleteDialogProps.current.onConfirm as () => Promise<void>;
    await onConfirm();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('role-1', expect.any(AbortSignal));
    expect(deleteDialogProps.current.open).toBe(false);
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('roleManagement.deleted'));
    expect(mockRouterPush).toHaveBeenCalledWith('/roles');
  });
});
