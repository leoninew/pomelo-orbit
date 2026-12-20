// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineStageResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import i18n from '@/i18n';

const { getMock, updateMock, toastErrorMock, routeRef, projectStoreRef } = vi.hoisted(() => ({
  getMock: vi.fn(),
  updateMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'stage-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: vi.fn(),
    replace: vi.fn(),
  }),
}));

vi.mock('@/api/pipeline/pipeline_stage', () => ({
  pipelineStageApi: {
    get: getMock,
    update: updateMock,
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

vi.mock('@/components/ui/MonacoEditor.vue', () => ({
  default: () => h('div', { 'data-test': 'monaco' }),
}));
vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text),
}));
vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));
vi.mock('./components/StageScriptDrawer.vue', () => ({ default: () => null }));
vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: { modelValue?: string }) => h('div', props.modelValue),
}));

import PipelineStageDetail from './PipelineStageDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'stage-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleStage(overrides: Partial<PipelineStageResp> = {}): PipelineStageResp {
  return {
    id: 'stage-1',
    project_id: 'proj-a',
    kind: 'template',
    name: 'Build',
    image: 'golang:1.25',
    script: 'go test ./...',
    description: '',
    version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    artifacts: [
      {
        name: 'app-image',
        collector: 'docker_image',
        reference: 'app:latest',
        command: '',
        format: '',
      },
    ],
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
    render: () => h(PipelineStageDetail),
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
  reactiveRoute.params.id = 'stage-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('PipelineStageDetail', () => {
  it('reloads reactively on activeProjectId change and blocks duplicate artifact names', async () => {
    getMock.mockImplementation((projectId: string) =>
      Promise.resolve(sampleStage({ project_id: projectId, name: `Build-${projectId}` }))
    );

    const root = mountPage();
    await flushPromises();
    expect(root.textContent).toContain('Build-proj-a');

    const addArtifactButton = Array.from(root.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('pipeline.artifact.add'))
    );
    addArtifactButton?.click();
    await nextTick();

    const nameInput = root.querySelector<HTMLInputElement>('#stage-artifact-name');
    const refInput = root.querySelector<HTMLInputElement>('#stage-artifact-reference');
    if (!nameInput || !refInput) {
      throw new Error('Artifact form inputs not found');
    }
    nameInput.value = 'app-image';
    nameInput.dispatchEvent(new Event('input'));
    refInput.value = 'app:v2';
    refInput.dispatchEvent(new Event('input'));
    await nextTick();

    root.querySelector<HTMLFormElement>('.mock-dialog form')?.dispatchEvent(new Event('submit'));
    await nextTick();

    expect(updateMock).not.toHaveBeenCalled();
    expect(root.textContent).toContain(i18n.global.t('pipeline.validation.artifactNameExists'));

    reactiveProjectStore.activeProjectId = 'proj-b';
    await flushPromises();

    expect(getMock).toHaveBeenCalledWith('proj-b', 'stage-1');
    expect(root.querySelector('.mock-dialog')).toBeNull();
    expect(root.textContent).toContain('Build-proj-b');
  });

  it('renders inline submit error when basic edit update fails', async () => {
    getMock.mockResolvedValue(sampleStage());
    updateMock.mockRejectedValue(new Error('stage name exists'));

    const root = mountPage();
    await flushPromises();

    const editButtons = Array.from(root.querySelectorAll('button')).filter(
      (button) => button.textContent?.trim() === i18n.global.t('common.edit')
    );
    editButtons[0]?.click();
    await nextTick();

    root.querySelector<HTMLFormElement>('.mock-dialog form')?.dispatchEvent(new Event('submit'));
    await flushPromises();

    expect(root.textContent).toContain('stage name exists');
  });
});
