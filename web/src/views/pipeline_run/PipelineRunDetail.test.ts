// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import i18n from '@/i18n';

const {
  getRunMock,
  cancelRunMock,
  deleteRunMock,
  retryRunMock,
  listOutputsMock,
  getSnapshotMock,
  delayAsyncMock,
  routerPushMock,
  routerReplaceMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getRunMock: vi.fn(),
  cancelRunMock: vi.fn(),
  deleteRunMock: vi.fn(),
  retryRunMock: vi.fn(),
  listOutputsMock: vi.fn(),
  getSnapshotMock: vi.fn(),
  delayAsyncMock: vi.fn(),
  routerPushMock: vi.fn(),
  routerReplaceMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'run-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: null as string | null },
  },
}));

vi.mock('@/utils/request', () => {
  class MockApiError extends Error {
    constructor(
      message: string,
      public status?: number
    ) {
      super(message);
      this.name = 'ApiError';
    }
  }
  return {
    ApiError: MockApiError,
    default: {},
  };
});

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: routerPushMock,
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/pipeline_run/pipeline_run', () => ({
  pipelineRunApi: {
    get: getRunMock,
    cancel: cancelRunMock,
    delete: deleteRunMock,
    retry: retryRunMock,
    listOutputs: listOutputsMock,
  },
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    getSnapshot: getSnapshotMock,
  },
}));

vi.mock('@/router/projectReadiness', () => ({
  ensureProjectExecutionReady: vi.fn().mockResolvedValue(true),
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    hasPermission: () => false,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('@/composables/useLogStream', () => ({
  provideLogStreamCache: () => ({ clear: vi.fn() }),
  useLogStream: () => ({ state: {} }),
}));

vi.mock('@/utils/time', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/time')>();
  return {
    ...actual,
    delayAsync: delayAsyncMock,
  };
});

vi.mock('@/components/log/LogDrawer.vue', () => ({
  default: (props: { open?: boolean }) =>
    props.open ? h('div', { 'data-test': 'log-drawer' }) : null,
}));
vi.mock('@/components/pipeline/VariableDeclarationsTable.vue', () => ({ default: () => null }));
vi.mock('@/components/pipeline/StageDAGView.vue', () => ({ default: () => null }));
vi.mock('@/components/pipeline/StageViewTabs.vue', () => ({ default: () => null }));
vi.mock('@/components/artifact/ArtifactStorageDisplay.vue', () => ({ default: () => null }));
vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text ?? ''),
}));
vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));
vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (
    _props: { modelValue?: string },
    { emit }: { emit: (event: string, value?: string) => void }
  ) =>
    h('button', {
      type: 'button',
      'data-test': 'client-search-btn',
      onClick: () => {
        emit('update:modelValue', 'build');
        emit('search');
      },
    }),
}));
vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

import { ApiError } from '@/utils/request';
import PipelineRunDetail from './PipelineRunDetail.vue';
import { filterSnapshotStages, isTerminalPipelineRunPollError } from './pipelineRunDetail';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'run-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: null,
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleRun(overrides: Partial<PipelineRunResp> = {}): PipelineRunResp {
  return {
    id: 'run-1',
    repository_id: 'repo-1',
    repository_name: 'orders',
    snapshot_id: 'snap-1',
    pipeline_id: 'pipe-1',
    pipeline_name: 'Orders CI',
    pipeline_version: 1,
    trigger: 'manual',
    repository_ref: 'main',
    variables: [],
    status: 'ran_to_completion',
    started_at: '2026-12-17T00:00:00Z',
    finished_at: '2026-12-17T00:01:00Z',
    created_at: '2026-12-17T00:00:00Z',
    pipeline_stage_runs: [],
    archive_targets: [],
    ...overrides,
  };
}

function sampleSnapshot(): PipelineSnapshotResp {
  return {
    id: 'snap-1',
    pipeline_id: 'pipe-1',
    pipeline_name: 'Orders CI',
    pipeline_version: 1,
    source_pipeline_id: 'tpl-1',
    source_template_name: 'Template',
    source_template_version: 1,
    repository_id: 'repo-1',
    repository_name: 'orders',
    stages_snapshot: [
      {
        id: 'stage-1',
        name: 'Build',
        image: 'golang:1.25',
        script: '',
        depends_on: [],
        sort_order: 1,
        description: '',
        artifacts: [],
      },
    ],
    variables: [],
    created_at: '2026-12-17T00:00:00Z',
  };
}

async function flushPromises() {
  for (let i = 0; i < 8; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(PipelineRunDetail),
  }).use(i18n);
  app.component('RouterLink', (props: { to?: string }, { slots }: { slots: Slots }) =>
    h('a', { href: props.to }, slots.default?.())
  );
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveRoute.params.id = 'run-1';
  reactiveProjectStore.activeProjectId = null;
  vi.clearAllMocks();
});

describe('pipelineRunDetail helpers', () => {
  it('identifies terminal poll errors and filters snapshot stages locally', () => {
    expect(isTerminalPipelineRunPollError(new ApiError('Not Found', 404))).toBe(true);
    expect(isTerminalPipelineRunPollError(new ApiError('Forbidden', 403))).toBe(true);
    expect(isTerminalPipelineRunPollError(new ApiError('Bad Gateway', 502))).toBe(false);
    expect(filterSnapshotStages(sampleSnapshot().stages_snapshot, 'golang')).toHaveLength(1);
    expect(filterSnapshotStages(sampleSnapshot().stages_snapshot, 'missing')).toHaveLength(0);
  });
});

describe('PipelineRunDetail', () => {
  it('waits silently on cold load, surfaces snapshot/outputs errors, and keeps client search local', async () => {
    getRunMock.mockResolvedValue(sampleRun());
    getSnapshotMock.mockRejectedValue(new Error('snapshot unavailable'));
    listOutputsMock.mockRejectedValue(new Error('outputs unavailable'));

    const root = mountPage();
    await flushPromises();
    expect(routerPushMock).not.toHaveBeenCalled();
    expect(toastErrorMock).not.toHaveBeenCalled();

    reactiveProjectStore.activeProjectId = 'proj-a';
    await flushPromises();

    expect(getRunMock).toHaveBeenCalledTimes(1);
    expect(root.textContent).toContain(i18n.global.t('pipelineRun.detailTitle'));
    expect(root.textContent).toContain('snapshot unavailable');
    expect(root.textContent).toContain('outputs unavailable');

    root.querySelectorAll<HTMLButtonElement>('[data-test="client-search-btn"]').forEach((btn) => {
      btn.click();
    });
    await flushPromises();

    expect(getRunMock).toHaveBeenCalledTimes(1);
    expect(getSnapshotMock).toHaveBeenCalledTimes(1);
    expect(listOutputsMock).toHaveBeenCalledTimes(1);
  });

  it('consumes cancel response directly without refetching run and stops polling on 404', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    delayAsyncMock.mockResolvedValue(undefined);
    getRunMock
      .mockResolvedValueOnce(sampleRun({ status: 'running', finished_at: undefined }))
      .mockRejectedValueOnce(new ApiError('Not Found', 404));
    getSnapshotMock.mockResolvedValue(sampleSnapshot());
    listOutputsMock.mockResolvedValue({ artifacts: [], outputs: [] });
    cancelRunMock.mockResolvedValue(sampleRun({ status: 'canceled' }));

    const root = mountPage();
    await flushPromises();

    expect(getRunMock).toHaveBeenCalledTimes(2);

    const cancelTrigger = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.cancel')
    );
    cancelTrigger?.click();
    await nextTick();

    const confirmCancel = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((button) => button.textContent?.trim() === i18n.global.t('common.confirm'));
    confirmCancel?.click();
    await flushPromises();

    expect(cancelRunMock).toHaveBeenCalledWith('proj-a', 'run-1', {});
    expect(getRunMock).toHaveBeenCalledTimes(2);
    expect(root.textContent).toContain('canceled');
  });

  it('keeps drawer and route intact if delete fails', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    getRunMock.mockResolvedValue(sampleRun({ status: 'faulted' }));
    getSnapshotMock.mockResolvedValue(sampleSnapshot());
    listOutputsMock.mockResolvedValue({ artifacts: [], outputs: [] });
    deleteRunMock.mockRejectedValue(new Error('workspace busy'));

    const root = mountPage();
    await flushPromises();

    const deleteTrigger = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteTrigger?.click();
    await nextTick();

    const confirmDelete = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((button) => button.textContent?.trim() === i18n.global.t('common.delete'));
    confirmDelete?.click();
    await flushPromises();

    expect(routerReplaceMock).not.toHaveBeenCalled();
    expect(root.textContent).toContain('workspace busy');
  });
});
