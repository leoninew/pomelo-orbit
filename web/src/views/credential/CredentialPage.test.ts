// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CredentialResp } from '@/gen/proto/orbit/v1/credential/credential';
import i18n from '@/i18n';
import CredentialPage from './CredentialPage.vue';
import type { CredentialFormSubmitPayload } from './components/CredentialFormDialog.vue';

const {
  mockList,
  mockGet,
  mockUpdate,
  mockDelete,
  mockRouterPush,
  mockToastSuccess,
  mockToastError,
  projectStoreState,
  formDialogProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockList: vi.fn(),
  mockGet: vi.fn(),
  mockUpdate: vi.fn(),
  mockDelete: vi.fn(),
  mockRouterPush: vi.fn(),
  mockToastSuccess: vi.fn(),
  mockToastError: vi.fn(),
  projectStoreState: { activeProjectId: 'proj-1' as string | null },
  formDialogProps: { current: {} as Record<string, unknown> },
  deleteDialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return { ...actual, useRouter: () => ({ push: mockRouterPush }) };
});

vi.mock('@/api/credential/credential', () => ({
  credentialApi: {
    list: mockList,
    get: mockGet,
    update: mockUpdate,
    delete: mockDelete,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreState,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: mockToastError,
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

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('div', { 'data-testid': 'type-filter' }),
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
  default: (props: { message?: string }) => h('div', { 'data-testid': 'empty' }, props.message),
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

vi.mock('./components/CredentialFormDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    formDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'form-dialog' });
  },
}));

vi.mock('./components/CredentialImportDialog.vue', () => ({
  default: () => h('div', { 'data-testid': 'import-dialog' }),
}));

vi.mock('./components/CredentialDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeCredential(id = 'cred-1', name = 'Git Token'): CredentialResp {
  return {
    id,
    name,
    type: 'git',
    subtype: 'github_token',
    created_at: '2026-12-17T00:00:00Z',
    updated_at: '2026-12-17T00:00:00Z',
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('CredentialPage', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    projectStoreState.activeProjectId = 'proj-1';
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
    const reactiveStore = reactive(projectStoreState);
    Object.assign(projectStoreState, reactiveStore);
    const app = createApp({ render: () => h(CredentialPage) });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('renders silent empty state without toast when no project is selected', async () => {
    projectStoreState.activeProjectId = null;

    mountPage();
    await flush();

    expect(mockList).not.toHaveBeenCalled();
    expect(mockToastError).not.toHaveBeenCalled();
    expect(container.textContent).toContain(i18n.global.t('credential.selectProjectFirst'));
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();
  });

  it('opens edit dialog without calling get() and updates row in place when no search filter is active', async () => {
    const initial = makeCredential('cred-1', 'Old Name');
    const updated = makeCredential('cred-1', 'New Name');
    mockList.mockResolvedValueOnce({ items: [initial], total: 1 });
    mockUpdate.mockResolvedValueOnce(updated);

    mountPage();
    await flush();

    const editBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.edit')
    );
    editBtn?.click();
    await nextTick();

    expect(mockGet).not.toHaveBeenCalled();
    expect(formDialogProps.current.open).toBe(true);
    expect(formDialogProps.current.mode).toBe('edit');

    const onSubmit = formDialogProps.current.onSubmit as (
      payload: CredentialFormSubmitPayload
    ) => Promise<void>;
    await onSubmit({ mode: 'edit', id: 'cred-1', data: { name: 'New Name' } });
    await flush();

    expect(mockUpdate).toHaveBeenCalledWith(
      'proj-1',
      'cred-1',
      { name: 'New Name' },
      expect.any(AbortSignal)
    );
    expect(mockList).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain('New Name');
  });

  it('shows inline retry on error, isolates uncommitted search on pagination, and steps back when deleting last item on page 2', async () => {
    mockList
      .mockRejectedValueOnce(new Error('list boom'))
      .mockResolvedValueOnce({ items: [makeCredential('cred-1', 'Page 1 Item')], total: 11 })
      .mockResolvedValueOnce({ items: [makeCredential('cred-2', 'Page 2 Only')], total: 11 })
      .mockResolvedValueOnce({ items: [makeCredential('cred-1', 'Page 1 Item')], total: 10 });
    mockDelete.mockResolvedValueOnce(undefined);

    mountPage();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain('list boom');
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    const searchInput = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    searchInput.value = 'uncommitted';
    searchInput.dispatchEvent(new Event('input'));
    await nextTick();

    (container.querySelector('[data-testid="page-2"]') as HTMLButtonElement).click();
    await flush();

    expect(mockList).toHaveBeenLastCalledWith(
      'proj-1',
      { page: 2, per_page: 10, search: undefined, type: undefined },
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

    expect(mockDelete).toHaveBeenCalledWith('proj-1', 'cred-2', expect.any(AbortSignal));
    expect(mockList).toHaveBeenLastCalledWith(
      'proj-1',
      { page: 1, per_page: 10, search: undefined, type: undefined },
      expect.any(AbortSignal)
    );
  });

  it('rejects import JSON files with non-string fields without opening import dialog', async () => {
    mockList.mockResolvedValue({ items: [], total: 0 });
    mountPage();
    await flush();

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement;
    const badFile = {
      text: () => Promise.resolve(JSON.stringify({ version: '2.0', name: 123, data: 'x' })),
    } as unknown as File;
    Object.defineProperty(fileInput, 'files', { value: [badFile], configurable: true });
    fileInput.dispatchEvent(new Event('change'));
    await flush();

    expect(mockToastError).toHaveBeenCalledWith(i18n.global.t('credential.importInvalidFile'));
  });
});
