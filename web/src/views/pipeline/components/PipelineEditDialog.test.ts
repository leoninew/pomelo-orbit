// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import i18n from '@/i18n';

const { listAppsMock, updatePipelineMock, toastSuccessMock } = vi.hoisted(() => ({
  listAppsMock: vi.fn(),
  updatePipelineMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    list: listAppsMock,
  },
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    update: updatePipelineMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: { disabled?: boolean }) =>
    h('div', { 'data-test': 'app-select', 'data-disabled': String(Boolean(props.disabled)) }),
}));

import PipelineEditDialog from './PipelineEditDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

function samplePipeline(overrides: Partial<PipelineResp> = {}): PipelineResp {
  return {
    id: 'pipe-1',
    kind: 'application',
    name: 'App CI',
    description: 'desc',
    stage_nodes: [],
    variables: [],
    version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

async function flushPromises() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountDialog(pipeline: PipelineResp) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(PipelineEditDialog, {
        open: true,
        projectId: 'proj-1',
        pipeline,
      }),
  }).use(i18n);
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('PipelineEditDialog', () => {
  it('skips loading applications when pipeline has docker_image artifacts', async () => {
    const pipeline = samplePipeline({
      stage_nodes: [
        {
          id: 'stage-1',
          node_type: 'stage',
          pipeline_id: 'pipe-1',
          name: 'Build',
          image: 'docker:27',
          script: '',
          artifacts: [
            {
              name: 'img',
              collector: 'docker_image',
              reference: 'demo:latest',
              command: '',
              format: '',
            },
          ],
          depends_on: [],
          sort_order: 1,
          description: '',
          source_template_stage_id: 'tpl-stage-1',
          source_template_stage_name: 'Build',
          source_template_stage_description: '',
          source_template_stage_version: 1,
          created_at: '2026-12-16T00:00:00Z',
          updated_at: '2026-12-16T00:00:00Z',
        },
      ],
    });

    const root = mountDialog(pipeline);
    await flushPromises();

    expect(listAppsMock).not.toHaveBeenCalled();
    expect(root.querySelector('[data-test="app-select"]')).toBeNull();
  });

  it('separates field name validation error from API submit error', async () => {
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });
    updatePipelineMock.mockRejectedValue(new Error('name conflict'));

    const root = mountDialog(samplePipeline());
    await flushPromises();

    const input = root.querySelector<HTMLInputElement>('#pipeline-edit-name');
    if (!input) {
      throw new Error('Name input not found');
    }
    input.value = '   ';
    input.dispatchEvent(new Event('input'));
    await nextTick();

    root.querySelector<HTMLFormElement>('form')?.dispatchEvent(new Event('submit'));
    await nextTick();
    expect(root.textContent).toContain(i18n.global.t('pipeline.validation.pipelineNameRequired'));
    expect(input.getAttribute('aria-invalid')).toBe('true');

    input.value = 'New Name';
    input.dispatchEvent(new Event('input'));
    await nextTick();
    expect(input.getAttribute('aria-invalid')).toBeNull();

    root.querySelector<HTMLFormElement>('form')?.dispatchEvent(new Event('submit'));
    await flushPromises();
    expect(root.textContent).toContain('name conflict');
    expect(input.getAttribute('aria-invalid')).toBeNull();
  });
});
