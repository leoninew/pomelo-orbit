// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelinePaginatedResp, PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import i18n from '@/i18n';

const { listMock, getMock, routerReplaceMock, toastErrorMock, routeRef, projectStoreRef } =
  vi.hoisted(() => ({
    listMock: vi.fn(),
    getMock: vi.fn(),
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

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    list: listMock,
    get: getMock,
    create: vi.fn(),
    delete: vi.fn(),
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

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('div', { 'data-test': 'kind-select' }),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: () => h('div', { 'data-test': 'search' }),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: { slots: Slots }) =>
    slots.default ? h('span', slots.default()) : h('span', props.text),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('./components/PipelineEditDialog.vue', () => ({ default: () => null }));
vi.mock('./components/PipelineInstantiateDialog.vue', () => ({
  default: (props: { open?: boolean; template?: PipelineResp }) =>
    props.open ? h('div', { 'data-test': 'instantiate-dialog' }, props.template?.name) : null,
}));

import PipelinePage from './PipelinePage.vue';

const reactiveRoute = reactive<{ query: Record<string, string | undefined> }>({ query: {} });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: null,
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function samplePipeline(overrides: Partial<PipelineResp> = {}): PipelineResp {
  return {
    id: 'pipe-1',
    kind: 'template',
    name: 'Build Template',
    description: '',
    stage_nodes: [],
    variables: [],
    version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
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
    render: () => h(PipelinePage),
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

describe('PipelinePage', () => {
  it('loads pipelines when activeProjectId transitions from null to a project id', async () => {
    listMock.mockResolvedValue({
      items: [samplePipeline()],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    } satisfies PipelinePaginatedResp);

    const root = mountPage();
    await flushPromises();
    expect(listMock).not.toHaveBeenCalled();

    reactiveProjectStore.activeProjectId = 'proj-a';
    await flushPromises();

    expect(listMock).toHaveBeenCalledWith('proj-a', {
      kind: undefined,
      search: undefined,
      page: 1,
      per_page: 20,
    });
    expect(root.textContent).toContain('Build Template');
  });

  it('fetches template only once when opening instantiation from query parameter', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    reactiveRoute.query = { instantiate: 'tpl-1' };
    listMock.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      per_page: 20,
      pages: 0,
    } satisfies PipelinePaginatedResp);
    getMock.mockResolvedValue(samplePipeline({ id: 'tpl-1', name: 'Query Template' }));

    const root = mountPage();
    await flushPromises();

    expect(getMock).toHaveBeenCalledTimes(1);
    expect(getMock).toHaveBeenCalledWith('proj-a', 'tpl-1');
    expect(root.querySelector('[data-test="instantiate-dialog"]')?.textContent).toBe(
      'Query Template'
    );
    expect(routerReplaceMock).toHaveBeenCalledWith({ query: {} });
  });
});
