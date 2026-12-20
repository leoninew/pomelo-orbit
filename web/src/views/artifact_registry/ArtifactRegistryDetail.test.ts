// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import i18n from '@/i18n';
import ArtifactRegistryDetail from './ArtifactRegistryDetail.vue';

const {
  mockGet,
  mockDelete,
  mockArtifactList,
  mockRouterPush,
  mockToastSuccess,
  mockToastError,
  projectStoreState,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockGet: vi.fn(),
  mockDelete: vi.fn(),
  mockArtifactList: vi.fn(),
  mockRouterPush: vi.fn(),
  mockToastSuccess: vi.fn(),
  mockToastError: vi.fn(),
  projectStoreState: { activeProjectId: 'proj-1' as string | null },
  deleteDialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return { ...actual, useRouter: () => ({ push: mockRouterPush }) };
});

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    get: mockGet,
    delete: mockDelete,
  },
}));

vi.mock('@/api/artifact/artifact', () => ({
  artifactApi: {
    list: mockArtifactList,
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

vi.mock('@/components/artifact/ArtifactPipelineRunLink.vue', () => ({
  default: (props: { pipelineRunId?: string }) => h('span', props.pipelineRunId ?? '-'),
}));

vi.mock('@/components/ui/DetailPageHeader.vue', () => ({
  default: (props: { title?: string }) => h('h1', props.title),
}));

vi.mock('@/components/ui/DetailInfoCard.vue', () => ({
  default: (props: { title?: string }, { slots }: SetupContext) =>
    h('section', { 'data-card': props.title }, [slots.actions?.(), slots.default?.()]),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onSearch = attrs.onSearch as (() => void) | undefined;
    return h('div', [
      h('input', {
        'data-testid': 'artifact-search',
        value: props.modelValue,
        onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        { type: 'button', 'data-testid': 'artifact-search-submit', onClick: () => onSearch?.() },
        'search'
      ),
    ]);
  },
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onChangePage = attrs.onChangePage as ((page: number) => void) | undefined;
    return h('div', { 'data-testid': 'artifact-pagination' }, [
      h(
        'button',
        { type: 'button', 'data-testid': 'artifact-page-2', onClick: () => onChangePage?.(2) },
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
  default: (props: { time?: number }) => h('span', String(props.time ?? '')),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    slots.default ? slots.default() : h('span', props.text),
}));

vi.mock('./ArtifactRegistryEditorDialog.vue', () => ({
  default: () => h('div', { 'data-testid': 'editor-dialog' }),
}));

vi.mock('./ArtifactRegistryDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeRegistry(id = 'reg-1'): ArtifactRegistryResp {
  return {
    id,
    name: 'Build Registry',
    host: 'registry.example.com',
    namespace: 'team',
    credential_id: 'cred-1',
    credential_name: 'Cred 1',
  };
}

function makeArtifact(id = 'art-1'): ArtifactResp {
  return {
    id,
    project_id: 'proj-1',
    artifact_registry_id: 'reg-1',
    artifact_registry_name: 'Build Registry',
    registry_host: 'registry.example.com',
    registry_namespace: 'team',
    image_name: 'app',
    tag: 'v1',
    image_ref: 'registry.example.com/team/app:v1',
    local_image_sha256: 'sha256:abc',
    name: 'app',
    pipeline_run_id: 'run-1',
    pipeline_run_exists: true,
    repository_id: 'repo-1',
    repository_name: 'repo',
    pipeline_id: 'pipe-1',
    pipeline_name: 'pipe',
    pipeline_stage_id: 'stage-1',
    stage_name: 'build',
    generated_version_id: 'ver-1',
    generated_version_label: 'v1.0.0',
    created_at: '2026-12-17T00:00:00Z',
    storage_type: 'registry',
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('ArtifactRegistryDetail', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    projectStoreState.activeProjectId = 'proj-1';
    deleteDialogProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountDetail(id = 'reg-1') {
    const state = reactive({ id });
    const app = createApp({
      render: () => h(ArtifactRegistryDetail, { id: state.id }),
    });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
    return { state };
  }

  it('stays silent without error toast during cold load when no project is selected', async () => {
    projectStoreState.activeProjectId = null;

    mountDetail();
    await flush();

    expect(mockGet).not.toHaveBeenCalled();
    expect(mockArtifactList).not.toHaveBeenCalled();
    expect(mockToastError).not.toHaveBeenCalled();
    expect(container.textContent).toContain(i18n.global.t('artifactRegistry.selectProjectFirst'));
  });

  it('renders inline retry and skips artifact fetch when registry detail fails to load', async () => {
    mockGet.mockRejectedValueOnce(new Error('not found')).mockResolvedValueOnce(makeRegistry());
    mockArtifactList.mockResolvedValue({ items: [makeArtifact()], total: 1 });

    mountDetail();
    await flush();

    expect(mockArtifactList).not.toHaveBeenCalled();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('not found');

    const retryButton = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryButton?.click();
    await flush();

    expect(mockGet).toHaveBeenCalledTimes(2);
    expect(mockArtifactList).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain('art-1');
  });

  it('isolates uncommitted artifact search text when paginating artifacts', async () => {
    mockGet.mockResolvedValue(makeRegistry());
    mockArtifactList.mockResolvedValue({ items: [makeArtifact()], total: 25 });

    mountDetail();
    await flush();

    const input = container.querySelector('[data-testid="artifact-search"]') as HTMLInputElement;
    input.value = 'draft-only';
    input.dispatchEvent(new Event('input'));
    await nextTick();

    (container.querySelector('[data-testid="artifact-page-2"]') as HTMLButtonElement).click();
    await flush();

    expect(mockArtifactList).toHaveBeenLastCalledWith('proj-1', {
      page: 2,
      per_page: 10,
      artifact_registry_id: 'reg-1',
      search: undefined,
    });
  });

  it('closes delete dialog and navigates to /artifact-registry after successful delete', async () => {
    mockGet.mockResolvedValue(makeRegistry());
    mockArtifactList.mockResolvedValue({ items: [], total: 0 });
    mockDelete.mockResolvedValueOnce(undefined);
    mockRouterPush.mockResolvedValueOnce(undefined);

    mountDetail();
    await flush();

    const deleteButton = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteButton?.click();
    await nextTick();
    expect(deleteDialogProps.current.open).toBe(true);

    const onConfirm = deleteDialogProps.current.onConfirm as () => Promise<void>;
    await onConfirm();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('proj-1', 'reg-1', expect.any(AbortSignal));
    expect(deleteDialogProps.current.open).toBe(false);
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('artifactRegistry.deleted'));
    expect(mockRouterPush).toHaveBeenCalledWith('/p/proj-1/artifact-registry');
  });
});
