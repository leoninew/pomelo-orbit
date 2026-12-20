// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
import i18n from '@/i18n';

const {
  envGetMock,
  deployMock,
  stopMock,
  ensureReadyMock,
  routerPushMock,
  toastSuccessMock,
  toastErrorMock,
} = vi.hoisted(() => ({
  envGetMock: vi.fn(),
  deployMock: vi.fn(),
  stopMock: vi.fn(),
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

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    stop: stopMock,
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

import GatewayOperationDialogs from './GatewayOperationDialogs.vue';

type OperationDialogsExpose = {
  openDeploy: () => Promise<void>;
  openStop: () => void;
};

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleGateway(overrides: Partial<GatewayResp> = {}): GatewayResp {
  return {
    id: 'gw-1',
    project_id: 'proj-1',
    code: 'gateway',
    name: 'Project Gateway',
    kind: 'gateway',
    rest_api_url: 'http://traefik:8080',
    rest_api_host_url: 'http://127.0.0.1:8080',
    rest_ready_timeout_seconds: 20,
    internal_domain: 'internal.example.test',
    external_domain: 'apps.example.com',
    default_entrypoint: 'web',
    tls_mode: 'none',
    acme_profile: '',
    acme_email: '',
    has_dns_api_token: false,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    config_updated_at: '2026-12-16T00:00:00Z',
    exposures: [],
    service_id: 'svc-1',
    service_code: 'gateway',
    service_status: 'running',
    active_deployment: false,
    version_bindings: [],
    deployment_directory: '/srv/orbit/deployment/gateway',
    directory_target_revision: 2,
    runtime_directory: '/srv/orbit/deployment/gateway',
    runtime_target_revision: 2,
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

async function mountDialogs(gateway: GatewayResp = sampleGateway()) {
  const dialogsRef = ref<OperationDialogsExpose>();
  const onDeployed = vi.fn();
  const onStopped = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(GatewayOperationDialogs, {
        ref: dialogsRef,
        gateway,
        projectId: 'proj-1',
        onDeployed,
        onStopped,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  if (!dialogsRef.value) {
    throw new Error('Operation dialogs ref not mounted');
  }
  return { root: target, dialogs: dialogsRef.value, onDeployed, onStopped };
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('GatewayOperationDialogs', () => {
  it('loads deployment directory, deploys gateway, and emits runtime log target', async () => {
    envGetMock.mockResolvedValue({
      platform: 'linux',
      workspace_root: '/srv/orbit',
      target_revision: 3,
    });
    ensureReadyMock.mockResolvedValue(true);
    deployMock.mockResolvedValue({
      deployment_id: 'dep-99',
      warnings: ['port warning'],
    });

    const { root, dialogs, onDeployed } = await mountDialogs();
    await dialogs.openDeploy();
    await flushPromises();

    expect(envGetMock).toHaveBeenCalledWith('proj-1');
    expect(root.querySelector('.mock-dialog')).not.toBeNull();

    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(deployMock).toHaveBeenCalledWith('proj-1', 'svc-1', {
      deployment_directory: '/srv/orbit/deployment/gateway',
      environment_target_revision: 3,
      force_recreate: false,
      pull_policy: 'missing',
    });
    expect(toastErrorMock).toHaveBeenCalledWith('port warning');
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('gateway.toast.deployQueued'));
    expect(onDeployed).toHaveBeenCalledWith({
      applicationId: 'gw-1',
      serviceId: 'svc-1',
      component: MANAGED_GATEWAY_COMPONENT_NAME,
      deploymentId: 'dep-99',
      title: i18n.global.t('gateway.actions.logs'),
    });
  });

  it('stops gateway and redirects when a deployment_id is returned or emits stopped otherwise', async () => {
    stopMock.mockResolvedValueOnce({ deployment_id: 'dep-stop-1' }).mockResolvedValueOnce({});

    const { root, dialogs, onStopped } = await mountDialogs();
    dialogs.openStop();
    await nextTick();

    const checkbox = root.querySelector<HTMLInputElement>('input[type="checkbox"]');
    if (!checkbox) {
      throw new Error('Remove volumes checkbox not found');
    }
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));
    await nextTick();

    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(stopMock).toHaveBeenCalledWith('proj-1', 'gw-1', {
      service_id: 'svc-1',
      remove_volumes: true,
    });
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-1/deployment/dep-stop-1');
    expect(onStopped).not.toHaveBeenCalled();

    dialogs.openStop();
    await nextTick();
    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(onStopped).toHaveBeenCalledTimes(1);
  });
});
