// @vitest-environment happy-dom
import { createApp, h, nextTick, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';
import i18n from '@/i18n';
import RolePage from './RolePage.vue';
import type { RoleFormValue } from './roleForm';

const {
  mockList,
  mockUpdate,
  mockDelete,
  mockFetchUser,
  mockRouterPush,
  mockToastSuccess,
  formDialogProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockList: vi.fn(),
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
    list: mockList,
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

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h('input', {
      'data-testid': 'search-input',
      value: props.modelValue,
      onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
    });
  },
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onChangePage = attrs.onChangePage as ((page: number) => void) | undefined;
    return h('div', { 'data-testid': 'pagination' }, [
      h(
        'button',
        { type: 'button', 'data-testid': 'page-2', onClick: () => onChangePage?.(2) },
        String(props.current)
      ),
    ]);
  },
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: () => h('div', { 'data-testid': 'empty' }, 'empty'),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    slots.default ? slots.default() : h('span', props.text),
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

function makeRole(id = 'role-1', code = 'admin', name = 'Admin'): RoleResp {
  return {
    id,
    code,
    name,
    description: 'desc',
    created_at: '2026-12-17T00:00:00Z',
    updated_at: '2026-12-17T00:00:00Z',
    permission_codes: ['role:read'],
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('RolePage', () => {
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

  function mountPage() {
    const app = createApp({ render: () => h(RolePage) });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('shows inline retry on error and hides pagination on error and empty states', async () => {
    mockList
      .mockRejectedValueOnce(new Error('list boom'))
      .mockResolvedValueOnce({ items: [], total: 0 });

    mountPage();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain('list boom');
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(mockList).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[data-testid="empty"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();
  });

  it('isolates appliedSearch on pagination, updates edited row in place, and steps back after deleting last item on page 2', async () => {
    const initial = makeRole('role-1', 'admin', 'Admin');
    const updated = makeRole('role-1', 'admin', 'Super Admin');
    mockList
      .mockResolvedValueOnce({ items: [initial], total: 11 })
      .mockResolvedValueOnce({ items: [makeRole('role-2', 'ops', 'Ops')], total: 11 })
      .mockResolvedValueOnce({ items: [updated], total: 10 });
    mockUpdate.mockResolvedValueOnce(updated);
    mockDelete.mockResolvedValueOnce(undefined);
    mockFetchUser.mockRejectedValue(new Error('refresh failed'));

    mountPage();
    await flush();

    const editBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.edit')
    );
    editBtn?.click();
    await nextTick();

    const onSubmit = formDialogProps.current.onSubmit as (value: RoleFormValue) => Promise<void>;
    await onSubmit({ code: 'admin', name: 'Super Admin', description: 'desc' });
    await flush();

    expect(mockList).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain('Super Admin');
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('roleManagement.updated'));

    const searchInput = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    searchInput.value = 'uncommitted';
    searchInput.dispatchEvent(new Event('input'));
    await nextTick();

    (container.querySelector('[data-testid="page-2"]') as HTMLButtonElement).click();
    await flush();

    expect(mockList).toHaveBeenLastCalledWith(
      { page: 2, per_page: 10, search: undefined },
      expect.any(AbortSignal)
    );

    const deleteBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteBtn?.click();
    await nextTick();

    const onConfirm = deleteDialogProps.current.onConfirm as () => Promise<void>;
    await onConfirm();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('role-2', expect.any(AbortSignal));
    expect(mockList).toHaveBeenLastCalledWith(
      { page: 1, per_page: 10, search: undefined },
      expect.any(AbortSignal)
    );
  });
});
