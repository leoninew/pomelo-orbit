// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RuntimeContainerLogTarget } from '@/components/service/runtimeContainerLogs';
import { MANAGED_GATEWAY_COMPONENT_NAME } from '@/constants/gateway';
import type { GatewayPaginatedResp, GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
import i18n from '@/i18n';

const {
  gatewayListMock,
  routerPushMock,
  toastErrorMock,
  openDeploySpy,
  openStopSpy,
  projectStoreRef,
} = vi.hoisted(() => ({
  gatewayListMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastErrorMock: vi.fn(),
  openDeploySpy: vi.fn(),
  openStopSpy: vi.fn(),
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/gateway/gateway', () => ({
  gatewayApi: {
    list: gatewayListMock,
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

vi.mock('@/composables/useLogStream', () => ({
  provideLogStreamCache: vi.fn(),
}));

vi.mock('@/components/gateway/GatewayConfigEditDialogs.vue', () => ({
  default: (
    props: {
      section?: string | null;
      gateway?: GatewayResp | null;
    },
    { emit }: { emit: (event: string, value: GatewayResp) => void }
  ) =>
    props.section
      ? h('div', { 'data-edit-section': props.section }, [
          h(
            'button',
            {
              type: 'button',
              'data-test': 'emit-saved',
              onClick: () =>
                emit('saved', {
                  ...(props.gateway as GatewayResp),
                  name: 'Updated Gateway Name',
                }),
            },
            'save-stub'
          ),
        ])
      : null,
}));

vi.mock('@/components/gateway/GatewayOperationDialogs.vue', () => ({
  default: {
    name: 'GatewayOperationDialogsStub',
    props: {
      gateway: { type: Object, default: null },
      projectId: { type: String, default: null },
      busy: { type: Boolean, default: false },
    },
    emits: ['update:busy', 'deployed', 'stopped'],
    setup(
      _props: Record<string, unknown>,
      {
        emit,
        expose,
      }: {
        emit: (event: string, ...args: unknown[]) => void;
        expose: (exposed: Record<string, unknown>) => void;
      }
    ) {
      expose({
        openDeploy: openDeploySpy,
        openStop: openStopSpy,
      });
      return () =>
        h('div', { 'data-test': 'operation-dialogs-stub' }, [
          h(
            'button',
            {
              type: 'button',
              'data-test': 'emit-deployed',
              onClick: () =>
                emit('deployed', {
                  applicationId: 'gw-a',
                  serviceId: 'svc-a',
                  component: MANAGED_GATEWAY_COMPONENT_NAME,
                  deploymentId: 'dep-1',
                  title: 'Logs',
                } satisfies RuntimeContainerLogTarget),
            },
            'deployed-stub'
          ),
          h(
            'button',
            {
              type: 'button',
              'data-test': 'emit-stopped',
              onClick: () => emit('stopped'),
            },
            'stopped-stub'
          ),
        ]);
    },
  },
}));

vi.mock('@/components/service/RuntimeContainerLogsDrawer.vue', () => ({
  default: (props: { open?: boolean; target: RuntimeContainerLogTarget }) =>
    props.open
      ? h('div', {
          'data-test': 'logs-drawer',
          'data-service-id': props.target.serviceId,
          'data-deployment-id': props.target.deploymentId ?? '',
        })
      : null,
}));

import GatewayDetail from './GatewayDetail.vue';

const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleGateway(overrides: Partial<GatewayResp> = {}): GatewayResp {
  return {
    id: 'gw-a',
    project_id: 'proj-a',
    code: 'gateway-a',
    name: 'Gateway Alpha',
    kind: 'gateway',
    rest_api_url: 'http://traefik:8080',
    rest_api_host_url: 'http://127.0.0.1:8080',
    rest_ready_timeout_seconds: 20,
    internal_domain: 'alpha.internal',
    external_domain: 'alpha.example.com',
    default_entrypoint: 'web',
    tls_mode: 'none',
    acme_profile: '',
    acme_email: '',
    has_dns_api_token: false,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    config_updated_at: '2026-12-16T00:00:00Z',
    exposures: [],
    service_id: 'svc-a',
    service_code: 'gateway-a',
    service_status: 'running',
    active_deployment: false,
    version_bindings: [],
    deployment_directory: '/srv/orbit/deployment/gateway-a',
    directory_target_revision: 1,
    runtime_directory: '/srv/orbit/deployment/gateway-a',
    runtime_target_revision: 1,
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(GatewayDetail),
  }).use(i18n);
  app.component('RouterLink', (props: { to?: string }, { slots }: { slots: Slots }) =>
    h('a', { href: props.to }, slots.default?.())
  );
  app.mount(target);
  return target;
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

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('GatewayDetail', () => {
  it('discards stale responses and errors after switching projects', async () => {
    const reqA = deferred<GatewayPaginatedResp>();
    const reqB = deferred<GatewayPaginatedResp>();
    const reqC = deferred<GatewayPaginatedResp>();
    gatewayListMock.mockImplementation((projectId: string) => {
      if (projectId === 'proj-a') {
        return reqA.promise;
      }
      if (projectId === 'proj-b') {
        return reqB.promise;
      }
      return reqC.promise;
    });

    const root = mountPage();
    await nextTick();
    expect(gatewayListMock).toHaveBeenCalledWith('proj-a');

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();
    expect(gatewayListMock).toHaveBeenCalledWith('proj-b');

    reactiveProjectStore.activeProjectId = 'proj-c';
    await nextTick();
    expect(gatewayListMock).toHaveBeenCalledWith('proj-c');

    reqC.resolve({
      items: [sampleGateway({ id: 'gw-c', project_id: 'proj-c', name: 'Gateway Gamma' })],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('Gateway Gamma');

    reqA.reject(new Error('stale failure'));
    reqB.resolve({
      items: [sampleGateway({ id: 'gw-b', project_id: 'proj-b', name: 'Gateway Beta' })],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('Gateway Gamma');
    expect(root.textContent).not.toContain('Gateway Beta');
    expect(toastErrorMock).not.toHaveBeenCalled();
  });

  it('opens section edit dialog, applies saved updates, and triggers deploy, stop, and logs', async () => {
    gatewayListMock.mockResolvedValue({
      items: [sampleGateway()],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    });

    const root = mountPage();
    await flushPromises();
    expect(root.textContent).toContain('Gateway Alpha');

    const editButtons = Array.from(root.querySelectorAll('button')).filter(
      (button) => button.textContent?.trim() === i18n.global.t('common.edit')
    );
    expect(editButtons).toHaveLength(4);
    editButtons[0]?.click();
    await nextTick();

    expect(root.querySelector('[data-edit-section="basicInfo"]')).not.toBeNull();
    root.querySelector<HTMLButtonElement>('[data-test="emit-saved"]')?.click();
    await nextTick();
    expect(root.textContent).toContain('Updated Gateway Name');

    findButton(root, i18n.global.t('gateway.actions.deploy')).click();
    expect(openDeploySpy).toHaveBeenCalledTimes(1);

    findButton(root, i18n.global.t('gateway.actions.stop')).click();
    expect(openStopSpy).toHaveBeenCalledTimes(1);

    findButton(root, i18n.global.t('gateway.actions.logs')).click();
    await nextTick();
    expect(root.querySelector('[data-test="logs-drawer"]')?.getAttribute('data-service-id')).toBe(
      'svc-a'
    );

    root.querySelector<HTMLButtonElement>('[data-test="emit-deployed"]')?.click();
    await nextTick();
    expect(
      root.querySelector('[data-test="logs-drawer"]')?.getAttribute('data-deployment-id')
    ).toBe('dep-1');

    root.querySelector<HTMLButtonElement>('[data-test="emit-stopped"]')?.click();
    await flushPromises();
    expect(gatewayListMock).toHaveBeenCalledTimes(2);
  });

  it('displays DNS API token presence status without revealing any secret value', async () => {
    gatewayListMock.mockResolvedValue({
      items: [
        sampleGateway({
          acme_profile: 'dns',
          acme_email: 'ops@example.com',
          has_dns_api_token: true,
        }),
      ],
      total: 1,
      page: 1,
      per_page: 20,
      pages: 1,
    });

    const root = mountPage();
    await flushPromises();

    expect(root.textContent).toContain(i18n.global.t('gateway.dnsApiTokenStatus.configured'));
    expect(
      root.querySelector(`button[aria-label="${i18n.global.t('common.showValue')}"]`)
    ).toBeNull();
  });
});
