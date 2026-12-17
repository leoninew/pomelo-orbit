// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  PipelineRunPaginatedResp,
  PipelineRunResp,
} from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import i18n from '@/i18n';

const {
  listRunsMock,
  deleteRunMock,
  routerReplaceMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  listRunsMock: vi.fn(),
  deleteRunMock: vi.fn(),
  routerReplaceMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { query: {} as Record<string, string | undefined> },
  },
  projectStoreRef: {
    current: { activeProjectId: null as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: vi.fn(),
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/pipeline_run/pipeline_run', () => ({
  pipelineRunApi: {
    list: listRunsMock,
    delete: deleteRunMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
}));

vi.mock('@/components/repository/RepositorySelect.vue', () => ({
  default: (props: { modelValue?: string; 'model-value'?: string }) =>
    h('div', {
      'data-test': 'repo-filter',
      'data-value': props.modelValue ?? props['model-value'] ?? '',
    }),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (
    props: { modelValue?: string },
    { emit }: { emit: (event: string, value?: string) => void }
  ) =>
    h('div', [
      h('input', {
        'data-test': 'search-input',
        value: props.modelValue ?? '',
        onInput: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        {
          type: 'button',
          'data-test': 'search-submit',
          onClick: () => emit('search'),
        },
        'search'
      ),
    ]),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

import PipelineRunPage from './PipelineRunPage.vue';

const reactiveRoute = reactive<{ query: Record<string, string | undefined> }>({ query: {} });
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

async function flushPromises() {
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(PipelineRunPage),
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
  reactiveRoute.query = {};
  reactiveProjectStore.activeProjectId = null;
  vi.clearAllMocks();
});

describe('PipelineRunPage', () => {
  it('waits silently on cold load, preserves repository_id on hydration, and clears it once on real project switch', async () => {
    reactiveRoute.query = { repository_id: 'repo-1' };
    listRunsMock.mockResolvedValue({
      items: [sampleRun()],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    } satisfies PipelineRunPaginatedResp);

    const root = mountPage();
    await flushPromises();
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(listRunsMock).not.toHaveBeenCalled();

    reactiveProjectStore.activeProjectId = 'proj-a';
    await flushPromises();

    expect(routerReplaceMock).not.toHaveBeenCalled();
    expect(listRunsMock).toHaveBeenCalledTimes(1);
    expect(listRunsMock).toHaveBeenCalledWith('proj-a', {
      repository_id: 'repo-1',
      search: undefined,
      page: 1,
      per_page: 20,
    });
    expect(root.querySelector('[data-test="repo-filter"]')?.getAttribute('data-value')).toBe(
      'repo-1'
    );

    const deleteTrigger = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteTrigger?.click();
    await nextTick();
    expect(root.querySelector('.mock-dialog')).not.toBeNull();

    reactiveProjectStore.activeProjectId = 'proj-b';
    await flushPromises();

    expect(root.querySelector('.mock-dialog')).toBeNull();
    expect(routerReplaceMock).toHaveBeenCalledTimes(1);
    expect(routerReplaceMock).toHaveBeenCalledWith({
      query: { repository_id: undefined },
    });
    expect(listRunsMock).toHaveBeenLastCalledWith('proj-b', {
      repository_id: undefined,
      search: undefined,
      page: 1,
      per_page: 20,
    });
  });

  it('sends server-side search query and hides pagination on load error', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    listRunsMock
      .mockResolvedValueOnce({
        items: [sampleRun()],
        total: 1,
        page: 1,
        per_page: 20,
        pages: 1,
      } satisfies PipelineRunPaginatedResp)
      .mockRejectedValueOnce(new Error('list failed'));

    const root = mountPage();
    await flushPromises();
    expect(root.querySelector('[data-test="pagination"]')).not.toBeNull();

    const searchInput = root.querySelector<HTMLInputElement>('[data-test="search-input"]');
    if (!searchInput) {
      throw new Error('Search input not found');
    }
    searchInput.value = 'orders';
    searchInput.dispatchEvent(new Event('input'));
    root.querySelector<HTMLButtonElement>('[data-test="search-submit"]')?.click();
    await flushPromises();

    expect(listRunsMock).toHaveBeenLastCalledWith('proj-a', {
      repository_id: undefined,
      search: 'orders',
      page: 1,
      per_page: 20,
    });
    expect(root.querySelector('[data-test="pagination"]')).toBeNull();
    expect(root.textContent).toContain('list failed');
  });
});
