// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';

const {
  createComponentMock,
  updateComponentBasicMock,
  listRegistryArtifactsMock,
  toastSuccessMock,
} = vi.hoisted(() => ({
  createComponentMock: vi.fn(),
  updateComponentBasicMock: vi.fn(),
  listRegistryArtifactsMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    createVersionComponent: createComponentMock,
    updateVersionComponentBasic: updateComponentBasicMock,
  },
}));

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    listArtifacts: listRegistryArtifactsMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: { slots: Slots }) =>
    props.open
      ? h('div', { class: 'mock-dialog', 'data-title': props.title }, [
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

vi.mock('@/components/ui/AppSegmentedControl.vue', () => ({
  default: (
    props: {
      modelValue: string;
      items: Array<{ value: string; label?: string }>;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'div',
      { 'data-testid': 'image-source-toggle' },
      props.items.map((item) =>
        h(
          'button',
          {
            type: 'button',
            'data-source-mode': item.value,
            'aria-pressed': props.modelValue === item.value ? 'true' : 'false',
            onClick: () => emit('update:modelValue', item.value),
          },
          item.label
        )
      )
    ),
}));

vi.mock('@/components/artifact_registry/ArtifactRegistrySelect.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      invalid?: boolean;
      'aria-describedby'?: string;
    },
    {
      emit,
      attrs,
    }: { emit: (event: string, value: string) => void; attrs: Record<string, unknown> }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        'aria-invalid': props.invalid ? 'true' : undefined,
        'aria-describedby': props['aria-describedby'] ?? attrs['aria-describedby'],
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      [h('option', { value: '' }, '--'), h('option', { value: 'reg-1' }, 'Primary Registry')]
    ),
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      options: ComboboxOption[];
      disabled?: boolean;
      invalid?: boolean;
      'aria-describedby'?: string;
    },
    {
      emit,
      attrs,
    }: { emit: (event: string, value: string) => void; attrs: Record<string, unknown> }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        disabled: props.disabled,
        'aria-invalid': props.invalid ? 'true' : undefined,
        'aria-describedby': props['aria-describedby'] ?? attrs['aria-describedby'],
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      [
        h('option', { value: '' }, '--'),
        ...props.options.map((option) =>
          h('option', { value: String(option.value), key: String(option.value) }, option.label)
        ),
      ]
    ),
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      options: string[];
      invalid?: boolean;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        'aria-invalid': props.invalid ? 'true' : undefined,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      [
        h('option', { value: '' }, '--'),
        ...props.options.map((option) => h('option', { value: option, key: option }, option)),
      ]
    ),
}));

import ComponentBasicDialog from './ComponentBasicDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function setField(root: ParentNode, selector: string, value: string) {
  const el = root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector);
  if (!el) {
    throw new Error(`Field not found: ${selector}`);
  }
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function sampleComponent(overrides: Partial<VersionComponentResp> = {}): VersionComponentResp {
  return {
    id: 'comp-1',
    version_id: 'ver-1',
    name: 'api',
    image: 'nginx:1.27',
    entrypoint: '/docker-entrypoint.sh',
    command: 'nginx -g "daemon off;"',
    pull_policy: 'always',
    restart_policy: 'unless-stopped',
    env: [],
    endpoints: [],
    mounts: [],
    dependencies: [],
    healthcheck: undefined,
    resources: undefined,
    tmpfs: [],
    ulimits: [],
    devices: [],
    group_add: [],
    artifact_registry_name: '',
    artifact_registry_host: '',
    artifact_registry_namespace: '',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function mountDialog(component?: VersionComponentResp, onSaved = vi.fn()) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(ComponentBasicDialog, {
        open: true,
        projectId: 'proj-1',
        versionId: 'ver-1',
        component,
        onSaved,
      }),
  }).use(i18n);
  app.mount(target);
  return { root: target, onSaved };
}

function switchMode(root: ParentNode, mode: 'custom' | 'registry') {
  const button = root.querySelector<HTMLButtonElement>(`[data-source-mode="${mode}"]`);
  if (!button) {
    throw new Error(`Mode button not found: ${mode}`);
  }
  button.click();
}

function clickButton(root: ParentNode, label: string) {
  const button = Array.from(root.querySelectorAll('button')).find(
    (btn) => btn.textContent?.trim() === label
  );
  if (!button) {
    throw new Error(`Button not found: ${label}`);
  }
  button.click();
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('ComponentBasicDialog', () => {
  it('defaults to custom image mode with mutually exclusive fields and creates component', async () => {
    const created = sampleComponent();
    createComponentMock.mockResolvedValue(created);
    const { root, onSaved } = mountDialog();
    await flushPromises();

    expect(root.querySelector('#component-basic-image')).not.toBeNull();
    expect(root.querySelector('#component-basic-registry')).toBeNull();
    expect(root.querySelector('#component-basic-artifact')).toBeNull();

    const pullPolicySelect = root.querySelector<HTMLSelectElement>('#component-basic-pull-policy');
    if (!pullPolicySelect) {
      throw new Error('Pull policy select not found');
    }
    pullPolicySelect.value = '';
    pullPolicySelect.dispatchEvent(new Event('change'));
    await nextTick();

    clickButton(root, i18n.global.t('common.create'));
    await flushPromises();

    expect(createComponentMock).not.toHaveBeenCalled();
    expect(pullPolicySelect.getAttribute('aria-invalid')).toBe('true');
    expect(root.querySelector('#component-basic-pull-policy-error')).not.toBeNull();

    setField(root, '#component-basic-name', 'api');
    setField(root, '#component-basic-image', 'nginx:1.27');
    setField(root, '#component-basic-entrypoint', '/docker-entrypoint.sh');
    setField(root, '#component-basic-command', 'nginx -g "daemon off;"');
    pullPolicySelect.value = 'always';
    pullPolicySelect.dispatchEvent(new Event('change'));
    await nextTick();

    expect(root.querySelector('#component-basic-pull-policy-error')).toBeNull();
    clickButton(root, i18n.global.t('common.create'));
    await flushPromises();

    expect(createComponentMock).toHaveBeenCalledWith('proj-1', 'ver-1', {
      name: 'api',
      image: 'nginx:1.27',
      entrypoint: '/docker-entrypoint.sh',
      command: 'nginx -g "daemon off;"',
      pull_policy: 'always',
      restart_policy: 'unless-stopped',
      artifact_registry_id: undefined,
      artifact_id: undefined,
      user: undefined,
      group_add: [],
    });
    expect(onSaved).toHaveBeenCalledWith(created);
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('application.toast.updateSuccess'));
  });

  it('requires registry and artifact in registry mode and binds selected artifact', async () => {
    listRegistryArtifactsMock.mockResolvedValue({
      items: [
        {
          id: 'art-1',
          project_id: 'proj-other',
          artifact_registry_id: 'reg-1',
          artifact_registry_name: 'Primary Registry',
          registry_host: 'registry.example.com',
          registry_namespace: 'team',
          image_name: 'orders-api',
          tag: '20261230',
          image_ref: 'registry.example.com/team/orders-api:20261230',
          local_image_sha256: 'sha256:abc',
          name: 'image',
          pipeline_run_id: 'run-1',
          pipeline_run_exists: true,
          repository_id: 'repo-1',
          repository_name: 'orders',
          pipeline_id: 'pipe-1',
          pipeline_name: 'build',
          pipeline_stage_id: 'stage-1',
          stage_name: 'docker',
          source_commit_sha: '1234567890abcdef',
          created_at: '2026-12-30T00:00:00Z',
          storage_type: 'registry',
        },
      ],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    });
    createComponentMock.mockResolvedValue(sampleComponent());

    const { root } = mountDialog();
    await flushPromises();

    switchMode(root, 'registry');
    await flushPromises();

    expect(root.querySelector('#component-basic-image')).toBeNull();
    expect(root.querySelector('#component-basic-registry')).not.toBeNull();
    const artifactSelect = root.querySelector<HTMLSelectElement>('#component-basic-artifact');
    expect(artifactSelect?.disabled).toBe(true);

    setField(root, '#component-basic-name', 'orders-api');
    clickButton(root, i18n.global.t('common.create'));
    await flushPromises();

    expect(createComponentMock).not.toHaveBeenCalled();
    expect(root.querySelector('#component-basic-registry-error')).not.toBeNull();
    expect(root.querySelector('#component-basic-artifact-error')).not.toBeNull();

    const registrySelect = root.querySelector<HTMLSelectElement>('#component-basic-registry');
    if (!registrySelect) {
      throw new Error('Registry select not found');
    }
    registrySelect.value = 'reg-1';
    registrySelect.dispatchEvent(new Event('change'));
    await flushPromises();

    expect(artifactSelect?.disabled).toBe(false);
    if (!artifactSelect) {
      throw new Error('Artifact select not found');
    }
    artifactSelect.value = 'art-1';
    artifactSelect.dispatchEvent(new Event('change'));
    await flushPromises();

    clickButton(root, i18n.global.t('common.create'));
    await flushPromises();

    expect(createComponentMock).toHaveBeenCalledWith(
      'proj-1',
      'ver-1',
      expect.objectContaining({
        name: 'orders-api',
        image: 'registry.example.com/team/orders-api:20261230',
        artifact_registry_id: 'reg-1',
        artifact_id: 'art-1',
      })
    );
  });

  it('hydrates registry mode on edit and clears bindings when switching back to custom image', async () => {
    listRegistryArtifactsMock.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      per_page: 20,
      pages: 1,
    });
    updateComponentBasicMock.mockResolvedValue(sampleComponent());

    const boundComponent = sampleComponent({
      artifact_registry_id: 'reg-1',
      artifact_registry_name: 'Primary Registry',
      artifact_id: 'art-1',
      artifact_image_ref: 'registry.example.com/team/orders-api:20261230',
      image: 'registry.example.com/team/orders-api:20261230',
    });
    const { root } = mountDialog(boundComponent);
    await flushPromises();

    expect(root.querySelector('#component-basic-registry')).not.toBeNull();
    expect(root.querySelector('#component-basic-image')).toBeNull();

    switchMode(root, 'custom');
    await flushPromises();

    expect(root.querySelector('#component-basic-registry')).toBeNull();
    expect(root.querySelector('#component-basic-image')).not.toBeNull();

    setField(root, '#component-basic-image', 'nginx:1.28');
    clickButton(root, i18n.global.t('common.save'));
    await flushPromises();

    expect(updateComponentBasicMock).toHaveBeenCalledWith(
      'proj-1',
      'ver-1',
      'comp-1',
      expect.objectContaining({
        image: 'nginx:1.28',
        artifact_registry_id: '',
        artifact_id: '',
      })
    );
  });
});
