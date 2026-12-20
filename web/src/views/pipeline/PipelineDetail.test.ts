// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import i18n from '@/i18n';

const {
  getPipelineMock,
  previewStageUpdateMock,
  updateStageTemplateMock,
  listStageTemplatesMock,
  routerPushMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getPipelineMock: vi.fn(),
  previewStageUpdateMock: vi.fn(),
  updateStageTemplateMock: vi.fn(),
  listStageTemplatesMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'pipe-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    get: getPipelineMock,
    update: vi.fn(),
    delete: vi.fn(),
    deleteStage: vi.fn(),
    previewStageTemplateUpdate: previewStageUpdateMock,
    updateStageTemplate: updateStageTemplateMock,
  },
}));

vi.mock('@/api/pipeline/pipeline_stage', () => ({
  pipelineStageApi: {
    list: listStageTemplatesMock,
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

vi.mock('@/components/pipeline/StageDAGView.vue', () => ({ default: () => null }));
vi.mock('@/components/pipeline/StageViewTabs.vue', () => ({ default: () => null }));
vi.mock('@/components/pipeline/VariableDeclarationsTable.vue', () => ({ default: () => null }));
vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text),
}));
vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));
vi.mock('./components/PipelineEditDialog.vue', () => ({ default: () => null }));
vi.mock('./components/PipelineStageNodeDialog.vue', () => ({ default: () => null }));
vi.mock('./components/PipelineImagePushCard.vue', () => ({ default: () => null }));
vi.mock('./components/PipelineRunDialog.vue', () => ({ default: () => null }));
vi.mock('./components/PipelineVariableDialog.vue', () => ({ default: () => null }));

import PipelineDetail from './PipelineDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'pipe-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleStage(overrides: Partial<PipelineStageNodeResp> = {}): PipelineStageNodeResp {
  return {
    id: 'stage-1',
    node_type: 'stage',
    pipeline_id: 'pipe-1',
    name: 'Build',
    image: 'golang:1.25',
    script: '',
    artifacts: [],
    depends_on: [],
    sort_order: 1,
    description: '',
    source_template_stage_id: 'tpl-stage-1',
    source_template_stage_name: 'Build',
    source_template_stage_description: '',
    source_template_stage_version: 1,
    latest_template_stage_version: 2,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function samplePipeline(overrides: Partial<PipelineResp> = {}): PipelineResp {
  return {
    id: 'pipe-1',
    kind: 'template',
    name: 'CI Template',
    description: '',
    stage_nodes: [sampleStage()],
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
    render: () => h(PipelineDetail),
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
  reactiveRoute.params.id = 'pipe-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('PipelineDetail', () => {
  it('does not fetch stage templates on mount and updates outdated stages without redundant refetch', async () => {
    const updatedPipeline = samplePipeline({
      stage_nodes: [
        sampleStage({
          source_template_stage_version: 2,
          latest_template_stage_version: undefined,
        }),
      ],
    });
    getPipelineMock.mockResolvedValue(samplePipeline());
    previewStageUpdateMock.mockResolvedValue({
      available: true,
      node: undefined,
      expected_source_template_stage_version: 1,
      target_template_stage_version: 2,
      differences: [],
    });
    updateStageTemplateMock.mockResolvedValue(updatedPipeline);

    const root = mountPage();
    await flushPromises();

    expect(getPipelineMock).toHaveBeenCalledTimes(1);
    expect(listStageTemplatesMock).not.toHaveBeenCalled();

    const updateButton = Array.from(root.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('pipeline.actions.update'))
    );
    updateButton?.click();
    await flushPromises();

    expect(updateStageTemplateMock).toHaveBeenCalledWith('proj-a', 'pipe-1', 'stage-1', {
      expected_source_template_stage_version: 1,
      target_template_stage_version: 2,
    });
    expect(getPipelineMock).toHaveBeenCalledTimes(1);
  });

  it('reloads reactively when activeProjectId changes', async () => {
    getPipelineMock.mockImplementation((projectId: string) =>
      Promise.resolve(
        samplePipeline({
          name: projectId === 'proj-a' ? 'Pipe A' : 'Pipe B',
          stage_nodes: [],
        })
      )
    );

    const root = mountPage();
    await flushPromises();
    expect(root.textContent).toContain('Pipe A');

    reactiveProjectStore.activeProjectId = 'proj-b';
    await flushPromises();

    expect(getPipelineMock).toHaveBeenCalledWith('proj-b', 'pipe-1');
    expect(root.textContent).toContain('Pipe B');
  });
});
