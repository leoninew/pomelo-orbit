// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import i18n from '@/i18n';
import ArtifactRegistryPage from './ArtifactRegistryPage.vue';

const {
  mockList,
  mockDelete,
  mockRouterPush,
  mockToastSuccess,
  projectStoreState,
  editorProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockList: vi.fn(),
  mockDelete: vi.fn(),
  mockRouterPush: vi.fn(),
  mockToastSuccess: vi.fn(),
  projectStoreState: { activeProjectId: 'proj-1' as string | null },
  editorProps: { current: {} as Record<string, unknown> },
  deleteDialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return { ...actual, useRouter: () => ({ push: mockRouterPush }) };
});

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    list: mockList,
    delete: mockDelete,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreState,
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
    const onSearch = attrs.onSearch as (() => void) | undefined;
    return h('div', { 'data-testid': 'search-control' }, [
      h('input', {
        'data-testid': 'search-input',
        value: props.modelValue,
        disabled: Boolean(props.disabled),
        onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        { type: 'button', 'data-testid': 'search-submit', onClick: () => onSearch?.() },
        'search'
      ),
    ]);
  },
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onChangePage = attrs.onChangePage as ((page: number) => void) | undefined;
    return h('div', { 'data-testid': 'pagination' }, [
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'page-2',
          onClick: () => onChangePage?.(2),
        },
        `page:${String(props.current)}`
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

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    slots.default ? slots.default() : h('span', props.text),
}));

vi.mock('./ArtifactRegistryEditorDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    editorProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'editor-dialog' });
  },
}));

vi.mock('./ArtifactRegistryDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeRegistry(id: string, name: string): ArtifactRegistryResp {
  return {
    id,
    name,
    host: 'registry.example.com',
    namespace: 'team',
    credential_id: 'cred-1',
    credential_name: 'Cred 1',
  };
}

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

describe('ArtifactRegistryPage', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    projectStoreState.activeProjectId = 'proj-1';
    editorProps.current = {};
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
    const app = createApp({
      render: () => h(ArtifactRegistryPage),
    });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('shows inline error with retry and hides pagination when loading fails', async () => {
    mockList
      .mockRejectedValueOnce(new Error('load failed'))
      .mockResolvedValueOnce({ items: [makeRegistry('reg-1', 'Primary')], total: 1 });

    mountPage();
    await flush();

    const alert = container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('load failed');
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();

    const retryButton = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryButton?.click();
    await flush();

    expect(mockList).toHaveBeenCalledTimes(2);
    expect(container.textContent).toContain('Primary');
    expect(container.querySelector('[data-testid="pagination"]')).not.toBeNull();
  });

  it('isolates uncommitted search input when changing pages', async () => {
    mockList.mockResolvedValue({
      items: [makeRegistry('reg-1', 'Primary')],
      total: 25,
    });

    mountPage();
    await flush();

    const input = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'unsubmitted';
    input.dispatchEvent(new Event('input'));
    await nextTick();

    (container.querySelector('[data-testid="page-2"]') as HTMLButtonElement).click();
    await flush();

    expect(mockList).toHaveBeenLastCalledWith(
      'proj-1',
      { page: 2, per_page: 10, search: undefined },
      expect.any(AbortSignal)
    );
  });

  it('updates edited row in place without refetching when no search filter is active', async () => {
    const initial = makeRegistry('reg-1', 'Old Name');
    mockList.mockResolvedValueOnce({ items: [initial], total: 1 });

    mountPage();
    await flush();
    expect(mockList).toHaveBeenCalledTimes(1);

    const onSaved = editorProps.current.onSaved as (
      saved: ArtifactRegistryResp,
      isEdit: boolean
    ) => Promise<void>;
    await onSaved({ ...initial, name: 'Updated Name' }, true);
    await flush();

    expect(mockList).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain('Updated Name');
  });

  it('disables action buttons while deleting and calls delete API with AbortSignal', async () => {
    const del = deferred<void>();
    mockList.mockResolvedValue({ items: [makeRegistry('reg-1', 'Primary')], total: 1 });
    mockDelete.mockReturnValueOnce(del.promise);

    mountPage();
    await flush();

    const deleteButton = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteButton?.click();
    await nextTick();

    expect(deleteDialogProps.current.open).toBe(true);
    const onConfirm = deleteDialogProps.current.onConfirm as () => void;
    onConfirm();
    await nextTick();

    expect(deleteDialogProps.current.busy).toBe(true);
    const createButton = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('common.create'))
    );
    expect(createButton?.disabled).toBe(true);

    del.resolve();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('proj-1', 'reg-1', expect.any(AbortSignal));
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('artifactRegistry.deleted'));
    expect(deleteDialogProps.current.open).toBe(false);
  });
});
