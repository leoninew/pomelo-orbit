// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CredentialDetailResp } from '@/gen/proto/orbit/v1/credential/credential';
import i18n from '@/i18n';
import CredentialDetail from './CredentialDetail.vue';
import type { CredentialFormSubmitPayload } from './components/CredentialFormDialog.vue';

const {
  mockGet,
  mockUpdate,
  mockDelete,
  mockExport,
  mockRouterPush,
  mockToastSuccess,
  mockToastError,
  projectStoreState,
  formDialogProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockGet: vi.fn(),
  mockUpdate: vi.fn(),
  mockDelete: vi.fn(),
  mockExport: vi.fn(),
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
    get: mockGet,
    update: mockUpdate,
    delete: mockDelete,
    exportCredential: mockExport,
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

vi.mock('@/components/ui/DetailPageHeader.vue', () => ({
  default: (props: { title?: string }) => h('h1', props.title),
}));

vi.mock('@/components/ui/DetailInfoCard.vue', () => ({
  default: (props: { title?: string; editable?: boolean }, { attrs, slots }: SetupContext) => {
    const onEdit = attrs.onEdit as (() => void) | undefined;
    return h('section', [
      props.editable
        ? h(
            'button',
            { type: 'button', 'data-testid': 'card-edit', onClick: () => onEdit?.() },
            'edit'
          )
        : null,
      slots.default?.(),
    ]);
  },
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: (props: { message?: string }) => h('div', { 'data-testid': 'empty' }, props.message),
}));

vi.mock('@/components/ui/SensitiveValue.vue', () => ({
  default: (props: { value?: string }) => h('code', { 'data-testid': 'sensitive' }, props.value),
}));

vi.mock('./components/CredentialFormDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    formDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'form-dialog' });
  },
}));

vi.mock('./components/CredentialDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeDetail(overrides: Partial<CredentialDetailResp> = {}): CredentialDetailResp {
  return {
    id: 'cred-1',
    name: 'Prod Key',
    type: 'registry',
    subtype: '',
    data: 'user:secret',
    created_at: '2026-12-17T00:00:00Z',
    updated_at: '2026-12-17T00:00:00Z',
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('CredentialDetail', () => {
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
    vi.restoreAllMocks();
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountDetail(id = 'cred-1') {
    const state = reactive({ id });
    const app = createApp({ render: () => h(CredentialDetail, { id: state.id }) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state };
  }

  it('stays silent without toast when activeProjectId is null', async () => {
    projectStoreState.activeProjectId = null;

    mountDetail();
    await flush();

    expect(mockGet).not.toHaveBeenCalled();
    expect(mockToastError).not.toHaveBeenCalled();
    expect(container.textContent).toContain(i18n.global.t('credential.selectProjectFirst'));
  });

  it('shows inline retry on load error and merges edit response in place without refetching', async () => {
    mockGet.mockRejectedValueOnce(new Error('not found')).mockResolvedValueOnce(makeDetail());
    mockUpdate.mockResolvedValueOnce({
      id: 'cred-1',
      name: 'Renamed Key',
      type: 'registry',
      subtype: '',
      created_at: '2026-12-17T00:00:00Z',
      updated_at: '2026-12-17T01:00:00Z',
    });

    mountDetail();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain('not found');
    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(container.textContent).toContain('cred-1');
    (container.querySelector('[data-testid="card-edit"]') as HTMLButtonElement).click();
    await nextTick();
    expect(formDialogProps.current.open).toBe(true);

    const onSubmit = formDialogProps.current.onSubmit as (
      payload: CredentialFormSubmitPayload
    ) => Promise<void>;
    await onSubmit({ mode: 'edit', id: 'cred-1', data: { name: 'Renamed Key' } });
    await flush();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(container.textContent).toContain('Renamed Key');
    expect(container.querySelector('[data-testid="sensitive"]')?.textContent).toBe('user:secret');
  });

  it('exports with snapshot filename and deletes cleanly navigating back to list', async () => {
    mockGet.mockResolvedValueOnce(makeDetail({ name: 'My Export' }));
    mockExport.mockResolvedValueOnce({
      version: '2.0',
      name: 'My Export',
      type: 'registry',
      subtype: '',
      data: 'user:secret',
    });
    mockDelete.mockResolvedValueOnce(undefined);
    mockRouterPush.mockResolvedValueOnce(undefined);

    const createObjectUrl = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:mock');
    const revokeObjectUrl = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});

    mountDetail();
    await flush();

    const exportBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('credential.export'))
    );
    exportBtn?.click();
    await flush();

    expect(mockExport).toHaveBeenCalledWith('proj-1', 'cred-1', expect.any(AbortSignal));
    expect(createObjectUrl).toHaveBeenCalledTimes(1);
    expect(revokeObjectUrl).toHaveBeenCalledWith('blob:mock');

    const deleteBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteBtn?.click();
    await nextTick();

    const onConfirm = deleteDialogProps.current.onConfirm as () => Promise<void>;
    await onConfirm();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('proj-1', 'cred-1', expect.any(AbortSignal));
    expect(deleteDialogProps.current.open).toBe(false);
    expect(mockRouterPush).toHaveBeenCalledWith('/p/proj-1/repository-credential');
  });
});
