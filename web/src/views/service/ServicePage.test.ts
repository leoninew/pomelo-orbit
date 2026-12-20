// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ServicePaginatedResp, ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import i18n from '@/i18n';

const {
  listMock,
  toastErrorMock,
  openCreateSpy,
  closeCreateSpy,
  openDeploySpy,
  closeDeploySpy,
  openStopSpy,
  closeStopSpy,
  storageGetMock,
  storageSetMock,
  projectStoreRef,
} = vi.hoisted(() => ({
  listMock: vi.fn(),
  toastErrorMock: vi.fn(),
  openCreateSpy: vi.fn(),
  closeCreateSpy: vi.fn(),
  openDeploySpy: vi.fn(),
  closeDeploySpy: vi.fn(),
  openStopSpy: vi.fn(),
  closeStopSpy: vi.fn(),
  storageGetMock: vi.fn(),
  storageSetMock: vi.fn(),
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    list: listMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/stores/storage', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/stores/storage')>();
  return {
    ...actual,
    useStorageStore: () => ({
      getItem: storageGetMock,
      setItem: storageSetMock,
    }),
  };
});

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', { role: 'toolbar' }, slots.default?.()),
  ToggleGroupRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
  ToggleGroupItem: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('button', { type: 'button' }, slots.default?.()),
}));

vi.mock('@/components/ui/AppTooltip.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('span', slots.default?.()),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: { slots: Slots }) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('div', { 'data-test': 'status-filter' }),
}));

vi.mock('./components/ServiceStatusCheckDialog.vue', () => ({
  default: () => null,
}));

vi.mock('./components/ServiceCreateDialog.vue', () => ({
  default: {
    name: 'ServiceCreateDialogStub',
    props: ['projectId', 'busy'],
    emits: ['update:busy'],
    setup(
      _props: Record<string, unknown>,
      { expose }: { expose: (exposed: Record<string, unknown>) => void }
    ) {
      expose({ open: openCreateSpy, close: closeCreateSpy });
      return () => null;
    },
  },
}));

vi.mock('@/components/service/ServiceDeployDialog.vue', () => ({
  default: {
    name: 'ServiceDeployDialogStub',
    props: ['projectId', 'busy'],
    emits: ['update:busy', 'deployed'],
    setup(
      _props: Record<string, unknown>,
      { expose }: { expose: (exposed: Record<string, unknown>) => void }
    ) {
      expose({ open: openDeploySpy, close: closeDeploySpy });
      return () => null;
    },
  },
}));

vi.mock('@/components/service/ServiceStopDialog.vue', () => ({
  default: {
    name: 'ServiceStopDialogStub',
    props: ['projectId', 'busy'],
    emits: ['update:busy', 'stopped'],
    setup(
      _props: Record<string, unknown>,
      { expose }: { expose: (exposed: Record<string, unknown>) => void }
    ) {
      expose({ open: openStopSpy, close: closeStopSpy });
      return () => null;
    },
  },
}));

import ServicePage from './ServicePage.vue';

const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleService(overrides: Partial<ServiceResp> = {}): ServiceResp {
  return {
    id: 'svc-a',
    application_id: 'app-a',
    application_name: 'Alpha App',
    application_code: 'alpha',
    application_kind: 'standard',
    code: 'alpha-default',
    version_id: 'ver-1',
    version_label: 'v1',
    status: 'running',
    pending_deploy: false,
    effective_plan_hash: 'hash-1',
    active_deployment: false,
    deployment_directory: '/srv/orbit/deployment/alpha-default',
    directory_target_revision: 1,
    runtime_directory: '/srv/orbit/deployment/alpha-default',
    runtime_target_revision: 1,
    env: [],
    components: [],
    effective_error: '',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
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
    render: () => h(ServicePage),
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

describe('ServicePage', () => {
  it('discards stale responses and errors and resets open dialogs when switching projects', async () => {
    const reqA = deferred<ServicePaginatedResp>();
    const reqB = deferred<ServicePaginatedResp>();
    const reqC = deferred<ServicePaginatedResp>();
    listMock.mockImplementation((projectId: string) => {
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
    expect(listMock).toHaveBeenCalledWith('proj-a', expect.any(Object));

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();
    reactiveProjectStore.activeProjectId = 'proj-c';
    await nextTick();

    expect(closeCreateSpy).toHaveBeenCalled();
    expect(closeDeploySpy).toHaveBeenCalled();
    expect(closeStopSpy).toHaveBeenCalled();

    reqC.resolve({
      items: [sampleService({ id: 'svc-c', application_name: 'Gamma App' })],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('Gamma App');

    reqA.reject(new Error('stale error'));
    reqB.resolve({
      items: [sampleService({ id: 'svc-b', application_name: 'Beta App' })],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('Gamma App');
    expect(root.textContent).not.toContain('Beta App');
    expect(toastErrorMock).not.toHaveBeenCalled();
  });

  it('delegates create, deploy, and stop actions to extracted dialogs and disables deploy for gateway services', async () => {
    const standardService = sampleService();
    const gatewayService = sampleService({
      id: 'svc-gw',
      application_name: 'Managed Gateway',
      application_kind: 'gateway',
      code: 'gateway',
    });
    listMock.mockResolvedValue({
      items: [standardService, gatewayService],
      total: 2,
      page: 1,
      per_page: 10,
      pages: 1,
    });

    const root = mountPage();
    await flushPromises();

    findButton(root, i18n.global.t('service.actions.create')).click();
    expect(openCreateSpy).toHaveBeenCalledTimes(1);

    const deployButtons = Array.from(root.querySelectorAll('button')).filter(
      (button) => button.textContent?.trim() === i18n.global.t('service.actions.deploy')
    );
    expect(deployButtons).toHaveLength(2);
    expect(deployButtons[0]?.disabled).toBe(false);
    expect(deployButtons[1]?.disabled).toBe(true);

    deployButtons[0]?.click();
    expect(openDeploySpy).toHaveBeenCalledWith(standardService);

    const stopButtons = Array.from(root.querySelectorAll('button')).filter(
      (button) => button.textContent?.trim() === i18n.global.t('service.actions.stop')
    );
    stopButtons[0]?.click();
    expect(openStopSpy).toHaveBeenCalledWith(standardService);
  });
});
