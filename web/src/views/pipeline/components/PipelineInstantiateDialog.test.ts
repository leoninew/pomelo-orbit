// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import i18n from '@/i18n';

const { listAppsMock, listVersionsMock, getVersionMock, instantiateMock } = vi.hoisted(() => ({
  listAppsMock: vi.fn(),
  listVersionsMock: vi.fn(),
  getVersionMock: vi.fn(),
  instantiateMock: vi.fn(),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    list: listAppsMock,
    listVersions: listVersionsMock,
    getVersion: getVersionMock,
  },
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    instantiate: instantiateMock,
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

vi.mock('@/components/repository/RepositorySelect.vue', () => ({
  default: (
    props: { modelValue?: string },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'button',
      {
        type: 'button',
        'data-test': 'repo-select',
        onClick: () => emit('update:modelValue', 'repo-1'),
      },
      props.modelValue || 'select-repo'
    ),
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (
    props: { placeholder?: string; modelValue?: string },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'button',
      {
        type: 'button',
        'data-placeholder': props.placeholder,
        onClick: () => emit('update:modelValue', 'app-1'),
      },
      props.modelValue || props.placeholder
    ),
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      modelValue?: string;
      options?: Array<{ value: string; label: string }>;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        'data-test': 'strategy-select',
        value: props.modelValue,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      (props.options || []).map((option) => h('option', { value: option.value }, option.label))
    ),
}));

import PipelineInstantiateDialog from './PipelineInstantiateDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleTemplate(withDockerArtifact: boolean): PipelineResp {
  return {
    id: 'tpl-1',
    kind: 'template',
    name: 'Build Template',
    description: '',
    stage_nodes: withDockerArtifact
      ? [
          {
            id: 'stage-1',
            node_type: 'stage',
            pipeline_id: 'tpl-1',
            name: 'Build',
            image: 'docker:27',
            script: '',
            artifacts: [
              {
                name: 'api-image',
                collector: 'docker_image',
                reference: 'api:latest',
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
        ]
      : [],
    variables: [],
    version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
  };
}

async function flushPromises() {
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountDialog(
  template: PipelineResp,
  options?: { projectIdRef?: { value: string }; onCreated?: (pipeline: PipelineResp) => void }
) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(PipelineInstantiateDialog, {
        open: true,
        projectId: options?.projectIdRef ? options.projectIdRef.value : 'proj-1',
        template,
        onCreated: options?.onCreated,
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

describe('PipelineInstantiateDialog', () => {
  it('skips loading versions when template has no docker_image artifacts', async () => {
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });

    const root = mountDialog(sampleTemplate(false));
    await flushPromises();

    root
      .querySelector<HTMLButtonElement>(
        `button[data-placeholder="${i18n.global.t('pipeline.fields.optional')}"]`
      )
      ?.click();
    await flushPromises();

    expect(listVersionsMock).not.toHaveBeenCalled();
  });

  it('renders localized fork strategy labels and avoids false no-version error when switching to fixed', async () => {
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });
    listVersionsMock.mockResolvedValue({
      items: [
        {
          id: 'ver-1',
          application_id: 'app-1',
          label: 'v1',
          status: 'published',
          created_at: '2026-12-16T00:00:00Z',
          updated_at: '2026-12-16T00:00:00Z',
          components: [],
          component_summary: '',
        },
      ],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });
    getVersionMock.mockResolvedValue({
      id: 'ver-1',
      application_id: 'app-1',
      label: 'v1',
      status: 'published',
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
      components: [],
      component_summary: '',
    });

    const root = mountDialog(sampleTemplate(true));
    await flushPromises();

    root
      .querySelector<HTMLButtonElement>(
        `button[data-placeholder="${i18n.global.t('pipeline.fields.optional')}"]`
      )
      ?.click();
    await flushPromises();

    const select = root.querySelector<HTMLSelectElement>('[data-test="strategy-select"]');
    if (!select) {
      throw new Error('Strategy select not found');
    }
    expect(Array.from(select.options).map((o) => o.textContent)).toEqual([
      i18n.global.t('pipeline.versionStrategy.latest'),
      i18n.global.t('pipeline.versionStrategy.fixed'),
    ]);

    select.value = 'fixed';
    select.dispatchEvent(new Event('change'));
    await flushPromises();

    expect(root.textContent).not.toContain(i18n.global.t('pipeline.validation.noAvailableVersion'));
  });

  it('ignores stale instantiate completion after projectId changes', async () => {
    let resolveInstantiate!: (value: PipelineResp) => void;
    instantiateMock.mockReturnValueOnce(
      new Promise<PipelineResp>((resolve) => {
        resolveInstantiate = resolve;
      })
    );
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });

    const projectId = ref('proj-1');
    const onCreated = vi.fn();
    const root = mountDialog(sampleTemplate(false), { projectIdRef: projectId, onCreated });
    await flushPromises();

    root.querySelector<HTMLButtonElement>('[data-test="repo-select"]')?.click();
    await nextTick();

    root.querySelector<HTMLFormElement>('form')?.dispatchEvent(new Event('submit'));
    await nextTick();
    expect(instantiateMock).toHaveBeenCalledTimes(1);

    projectId.value = 'proj-2';
    await flushPromises();

    resolveInstantiate({ ...sampleTemplate(false), id: 'created-1' });
    await flushPromises();

    expect(onCreated).not.toHaveBeenCalled();
  });
});
