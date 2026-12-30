// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import type { PipelineImageOutput } from './PipelineImagePushCard.vue';

const { listRegistriesMock, updateStageMock, toastSuccessMock, toastErrorMock } = vi.hoisted(
  () => ({
    listRegistriesMock: vi.fn(),
    updateStageMock: vi.fn(),
    toastSuccessMock: vi.fn(),
    toastErrorMock: vi.fn(),
  })
);

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    list: listRegistriesMock,
  },
}));

vi.mock('@/api/pipeline/pipeline', () => ({
  pipelineApi: {
    updateStage: updateStageMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: toastErrorMock,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      options?: Array<{ value: string; label: string; disabled?: boolean }>;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        'data-test': 'registry-select',
        id: props.id,
        value: props.modelValue ?? '',
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      (props.options ?? []).map((option) =>
        h('option', { value: option.value, disabled: option.disabled }, option.label)
      )
    ),
}));

import PipelineImagePushCard from './PipelineImagePushCard.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleOutput(): PipelineImageOutput {
  return {
    stage: {
      id: 'stage-1',
      node_type: 'stage',
      pipeline_id: 'pipe-1',
      name: 'docker build',
      image: 'docker:27',
      script: '',
      artifacts: [
        {
          name: 'image',
          collector: 'docker_image',
          reference: 'conflua:latest',
          command: '',
          format: '',
          registry_id: 'reg-1',
          registry_name: 'think/gitea',
          registry_host: 'gitea.think.preflite.cn',
          registry_namespace: '',
          image_name: 'devops/conflua',
        },
      ],
      depends_on: [],
      sort_order: 1,
      description: '',
      source_template_stage_id: 'tpl-1',
      source_template_stage_name: 'docker build',
      source_template_stage_description: '',
      source_template_stage_version: 1,
      created_at: '2026-12-30T00:00:00Z',
      updated_at: '2026-12-30T00:00:00Z',
    },
    artifact: {
      name: 'image',
      collector: 'docker_image',
      reference: 'conflua:latest',
      command: '',
      format: '',
      registry_id: 'reg-1',
      registry_name: 'think/gitea',
      registry_host: 'gitea.think.preflite.cn',
      registry_namespace: '',
      image_name: 'devops/conflua',
    },
  };
}

async function flushPromises() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountCard(imageOutputs: PipelineImageOutput[]) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(PipelineImagePushCard, {
        projectId: 'proj-1',
        pipelineId: 'pipe-1',
        imageOutputs,
      }),
  })
    .use(i18n)
    .component('RouterLink', (_props: { to?: string }, { slots }: { slots: Slots }) =>
      h('a', slots.default?.())
    );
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

describe('PipelineImagePushCard', () => {
  it('omits the stage/artifact subtitle and renders push address preview as a readonly input', async () => {
    listRegistriesMock.mockResolvedValue({
      items: [
        {
          id: 'reg-1',
          name: 'think/gitea',
          host: 'gitea.think.preflite.cn',
          namespace: '',
          push_credential_id: 'cred-1',
          push_credential_name: 'registry/think/gitea',
          pull_credential_id: 'cred-1',
          pull_credential_name: 'registry/think/gitea',
        },
        {
          id: 'reg-readonly',
          name: 'readonly-hub',
          host: 'docker.io',
          namespace: 'library',
          push_credential_name: '',
          pull_credential_name: '',
        },
      ],
      total: 2,
      page: 1,
      per_page: 100,
      pages: 1,
    });

    const root = mountCard([sampleOutput()]);
    await flushPromises();

    const configureButton = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('pipeline.actions.configure')
    );
    expect(configureButton).toBeDefined();
    configureButton?.click();
    await flushPromises();

    const dialog = root.querySelector('.mock-dialog');
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).not.toContain('docker build / image');

    const options = Array.from(
      dialog?.querySelectorAll<HTMLOptionElement>('#archive-registry option') ?? []
    );
    expect(options).toHaveLength(2);
    expect(options[0]?.disabled).toBe(false);
    expect(options[1]?.disabled).toBe(true);
    expect(options[1]?.textContent).toContain(i18n.global.t('pipeline.archive.noPushCredential'));
    expect(dialog?.textContent).toContain(i18n.global.t('pipeline.archive.readOnlyRegistriesHint'));

    const previewInput = dialog?.querySelector<HTMLInputElement>('#archive-preview');
    expect(previewInput).not.toBeNull();
    expect(previewInput?.readOnly).toBe(true);
    expect(previewInput?.value).toBe('gitea.think.preflite.cn/devops/conflua:<runtime_datetime>');
    expect(previewInput?.closest('[data-readonly]')).not.toBeNull();

    const imageInput = dialog?.querySelector<HTMLInputElement>('#archive-image');
    expect(imageInput).not.toBeNull();
    if (imageInput) {
      imageInput.value = '';
      imageInput.dispatchEvent(new Event('input'));
    }
    await nextTick();
    expect(previewInput?.value).toBe('');
    expect(previewInput?.placeholder).toBe('-');
  });

  it('blocks saving when the bound registry has no push credential', async () => {
    listRegistriesMock.mockResolvedValue({
      items: [
        {
          id: 'reg-1',
          name: 'readonly-registry',
          host: 'gitea.think.preflite.cn',
          namespace: '',
          push_credential_name: '',
          pull_credential_id: 'cred-pull',
          pull_credential_name: 'pull-only',
        },
      ],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });

    const root = mountCard([sampleOutput()]);
    await flushPromises();

    const configureButton = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('pipeline.actions.configure')
    );
    configureButton?.click();
    await flushPromises();

    const saveButton = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.save')
    );
    saveButton?.click();
    await flushPromises();

    expect(updateStageMock).not.toHaveBeenCalled();
    expect(root.querySelector('#archive-registry-error')?.textContent).toContain(
      i18n.global.t('pipeline.archive.pushCredentialRequired')
    );
  });
});
