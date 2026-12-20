// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineStageResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import i18n from '@/i18n';

const { listStageTemplatesMock, importStageMock, updateStageMock } = vi.hoisted(() => ({
  listStageTemplatesMock: vi.fn(),
  importStageMock: vi.fn(),
  updateStageMock: vi.fn(),
}));

vi.mock('@/api/pipeline/pipeline_stage', () => ({
  pipelineStageApi: {
    list: listStageTemplatesMock,
  },
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    importStage: importStageMock,
    updateStage: updateStageMock,
    previewStageTemplateUpdate: vi.fn(),
    updateStageTemplate: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (
    props: { invalid?: boolean },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'button',
      {
        type: 'button',
        'data-test': 'template-select',
        'data-invalid': String(Boolean(props.invalid)),
        onClick: () => emit('update:modelValue', 'tpl-stage-1'),
      },
      'select-template'
    ),
}));

import PipelineStageNodeDialog from './PipelineStageNodeDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

const sampleTemplate: PipelineStageResp = {
  id: 'tpl-stage-1',
  project_id: 'proj-1',
  kind: 'template',
  name: 'Build',
  image: 'golang:1.25',
  script: 'go test ./...',
  description: 'Run tests',
  version: 1,
  created_at: '2026-12-16T00:00:00Z',
  updated_at: '2026-12-16T00:00:00Z',
  artifacts: [],
};

async function flushPromises() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('PipelineStageNodeDialog', () => {
  it('lazy-loads stage templates on create open and validates sort_order and name', async () => {
    listStageTemplatesMock.mockResolvedValue({
      items: [sampleTemplate],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });

    target = document.createElement('div');
    document.body.append(target);
    app = createApp({
      render: () =>
        h(PipelineStageNodeDialog, {
          open: true,
          projectId: 'proj-1',
          pipelineId: 'pipe-1',
          orderedStages: [],
        }),
    }).use(i18n);
    app.mount(target);
    await flushPromises();

    expect(listStageTemplatesMock).toHaveBeenCalledWith('proj-1', { per_page: 100 });

    const sortInput = target.querySelector<HTMLInputElement>('#pipeline-stage-sort-order');
    const nameInput = target.querySelector<HTMLInputElement>('#pipeline-stage-name');
    if (!sortInput || !nameInput) {
      throw new Error('Expected stage form inputs');
    }

    sortInput.value = '-2';
    sortInput.dispatchEvent(new Event('input'));
    nameInput.value = '  ';
    nameInput.dispatchEvent(new Event('input'));
    await nextTick();

    target.querySelector<HTMLFormElement>('form')?.dispatchEvent(new Event('submit'));
    await nextTick();

    expect(importStageMock).not.toHaveBeenCalled();
    expect(target.textContent).toContain(i18n.global.t('pipeline.validation.sortOrderInvalid'));
    expect(target.textContent).toContain(i18n.global.t('pipeline.validation.stageNameRequired'));
    expect(nameInput.getAttribute('aria-invalid')).toBe('true');

    nameInput.value = 'Build';
    nameInput.dispatchEvent(new Event('input'));
    await nextTick();
    expect(nameInput.getAttribute('aria-invalid')).toBeNull();
  });
});
