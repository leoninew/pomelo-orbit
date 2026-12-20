// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import i18n from '@/i18n';

const {
  listVersionsMock,
  envGetMock,
  deployMock,
  ensureReadyMock,
  routerPushMock,
  toastSuccessMock,
  toastErrorMock,
} = vi.hoisted(() => ({
  listVersionsMock: vi.fn(),
  envGetMock: vi.fn(),
  deployMock: vi.fn(),
  ensureReadyMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastErrorMock: vi.fn(),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    listVersions: listVersionsMock,
  },
}));

vi.mock('@/api/project/environment', () => ({
  projectEnvironmentApi: {
    get: envGetMock,
  },
}));

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    deploy: deployMock,
  },
}));

vi.mock('@/router/projectReadiness', () => ({
  ensureProjectExecutionReady: ensureReadyMock,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: toastErrorMock,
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

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (
    props: {
      modelValue?: string | number;
      options: Array<{ value: string | number; label: string }>;
      invalid?: boolean;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        'data-test': 'version-select',
        value: props.modelValue ?? '',
        'aria-invalid': props.invalid ? 'true' : undefined,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      [
        h('option', { value: '' }, '--'),
        ...props.options.map((option) =>
          h('option', { value: option.value, key: String(option.value) }, option.label)
        ),
      ]
    ),
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string | number;
      options: Array<{ value: string | number; label: string }>;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      props.options.map((option) =>
        h('option', { value: option.value, key: String(option.value) }, option.label)
      )
    ),
}));

import ServiceDeployDialog from './ServiceDeployDialog.vue';

type DeployDialogExpose = {
  open: (service: ServiceResp) => Promise<void>;
  close: () => void;
};

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleService(overrides: Partial<ServiceResp> = {}): ServiceResp {
  return {
    id: 'svc-1',
    application_id: 'app-1',
    application_name: 'Web App',
    application_code: 'web',
    application_kind: 'standard',
    code: 'web-default',
    version_id: 'ver-1',
    version_label: 'v1',
    status: 'stopped',
    pending_deploy: false,
    effective_plan_hash: 'hash-1',
    active_deployment: false,
    deployment_directory: '/srv/orbit/deployment/web-default',
    directory_target_revision: 2,
    runtime_directory: '/srv/orbit/deployment/web-default',
    runtime_target_revision: 2,
    env: [],
    components: [],
    effective_error: '',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

function findButton(root: ParentNode, label: string): HTMLButtonElement {
  const button = Array.from(root.querySelectorAll('button')).find(
    (item) => item.textContent?.trim() === label
  );
  if (!button) {
    throw new Error(`Button not found: ${label}`);
  }
  return button;
}

async function mountDialog() {
  const dialogRef = ref<DeployDialogExpose>();
  const onDeployed = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(ServiceDeployDialog, {
        ref: dialogRef,
        projectId: 'proj-1',
        onDeployed,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  if (!dialogRef.value) {
    throw new Error('ServiceDeployDialog ref not mounted');
  }
  return { root: target, dialog: dialogRef.value, onDeployed };
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('ServiceDeployDialog', () => {
  it('validates version, deploys service with options, surfaces warnings, and navigates on deployment_id', async () => {
    listVersionsMock.mockResolvedValue({
      items: [
        { id: 'ver-1', label: 'v1', status: 'published' },
        { id: 'ver-2', label: 'v2', status: 'published' },
      ],
    });
    envGetMock.mockResolvedValue({
      platform: 'linux',
      workspace_root: '/srv/orbit',
      target_revision: 4,
    });
    ensureReadyMock.mockResolvedValue(true);
    deployMock.mockResolvedValue({
      deployment_id: 'dep-42',
      warnings: ['port conflict warning'],
    });

    const { root, dialog, onDeployed } = await mountDialog();
    await dialog.open(sampleService());
    await flushPromises();

    expect(listVersionsMock).toHaveBeenCalledWith('proj-1', 'app-1', { per_page: 100 });
    expect(root.querySelector('.mock-dialog')).not.toBeNull();

    const versionSelect = root.querySelector<HTMLSelectElement>('[data-test="version-select"]');
    if (!versionSelect) {
      throw new Error('Version select not found');
    }
    versionSelect.value = '';
    versionSelect.dispatchEvent(new Event('change'));
    await nextTick();

    findButton(root, i18n.global.t('common.deploy')).click();
    await flushPromises();
    expect(deployMock).not.toHaveBeenCalled();
    expect(root.textContent).toContain(i18n.global.t('service.deploy.versionRequired'));

    versionSelect.value = 'ver-2';
    versionSelect.dispatchEvent(new Event('change'));
    await nextTick();

    findButton(root, i18n.global.t('common.deploy')).click();
    await flushPromises();

    expect(deployMock).toHaveBeenCalledWith('proj-1', 'svc-1', {
      version_id: 'ver-2',
      deployment_directory: '/srv/orbit/deployment/web-default',
      environment_target_revision: 4,
      force_recreate: false,
      pull_policy: 'missing',
      join_traefik_network: true,
    });
    expect(toastErrorMock).toHaveBeenCalledWith('port conflict warning');
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('service.toast.deployQueued'));
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-1/deployment/dep-42');
    expect(onDeployed).not.toHaveBeenCalled();
  });

  it('ignores gateway services and emits deployed when no deployment_id is returned', async () => {
    listVersionsMock.mockResolvedValue({
      items: [{ id: 'ver-1', label: 'v1', status: 'published' }],
    });
    envGetMock.mockResolvedValue({
      platform: 'linux',
      workspace_root: '/srv/orbit',
      target_revision: 2,
    });
    ensureReadyMock.mockResolvedValue(true);
    deployMock.mockResolvedValue({
      deployment_id: '',
      warnings: [],
    });

    const { root, dialog, onDeployed } = await mountDialog();
    await dialog.open(sampleService({ application_kind: 'gateway' }));
    await flushPromises();
    expect(listVersionsMock).not.toHaveBeenCalled();
    expect(root.querySelector('.mock-dialog')).toBeNull();

    await dialog.open(sampleService());
    await flushPromises();
    findButton(root, i18n.global.t('common.deploy')).click();
    await flushPromises();

    expect(routerPushMock).not.toHaveBeenCalled();
    expect(onDeployed).toHaveBeenCalledTimes(1);
  });
});
