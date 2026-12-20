// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import i18n from '@/i18n';

const {
  getMock,
  removeMock,
  routerPushMock,
  toastSuccessMock,
  toastErrorMock,
  openCopySpy,
  closeCopySpy,
  openBasicEditSpy,
  closeBasicEditSpy,
  openDeploySpy,
  closeDeploySpy,
  openStopSpy,
  closeStopSpy,
  openPreviewSpy,
  closePreviewSpy,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getMock: vi.fn(),
  removeMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastErrorMock: vi.fn(),
  openCopySpy: vi.fn(),
  closeCopySpy: vi.fn(),
  openBasicEditSpy: vi.fn(),
  closeBasicEditSpy: vi.fn(),
  openDeploySpy: vi.fn(),
  closeDeploySpy: vi.fn(),
  openStopSpy: vi.fn(),
  closeStopSpy: vi.fn(),
  openPreviewSpy: vi.fn(),
  closePreviewSpy: vi.fn(),
  routeRef: {
    current: { params: { id: 'svc-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    get: getMock,
    remove: removeMock,
    updateEnv: vi.fn(),
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: toastErrorMock,
  }),
}));

vi.mock('@/composables/useLogStream', () => ({
  provideLogStreamCache: vi.fn(),
}));

vi.mock('@/components/ui/AppTooltip.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('span', slots.default?.()),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/environment/EnvironmentVariableListEditor.vue', () => ({
  default: () => h('div', { 'data-test': 'env-editor' }),
}));

vi.mock('./components/ServiceComponentsCard.vue', () => ({
  default: () => h('div', { 'data-test': 'components-card' }),
}));

vi.mock('@/components/service/RuntimeContainerLogsDrawer.vue', () => ({
  default: () => null,
}));

vi.mock('./components/ServiceCopyDialog.vue', () => ({
  default: {
    name: 'ServiceCopyDialogStub',
    props: ['service', 'projectId', 'busy'],
    emits: ['update:busy'],
    setup(
      _props: Record<string, unknown>,
      { expose }: { expose: (exposed: Record<string, unknown>) => void }
    ) {
      expose({ open: openCopySpy, close: closeCopySpy });
      return () => null;
    },
  },
}));

vi.mock('./components/ServiceBasicEditDialog.vue', () => ({
  default: {
    name: 'ServiceBasicEditDialogStub',
    props: ['service', 'projectId', 'busy'],
    emits: ['update:busy', 'saved'],
    setup(
      _props: Record<string, unknown>,
      {
        emit,
        expose,
      }: {
        emit: (event: string, value: ServiceResp) => void;
        expose: (exposed: Record<string, unknown>) => void;
      }
    ) {
      expose({ open: openBasicEditSpy, close: closeBasicEditSpy });
      return () =>
        h(
          'button',
          {
            type: 'button',
            'data-test': 'emit-basic-saved',
            onClick: () => emit('saved', sampleService({ version_label: 'v2' })),
          },
          'saved-stub'
        );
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

vi.mock('./components/ServiceComposePreviewDrawer.vue', () => ({
  default: {
    name: 'ServiceComposePreviewDrawerStub',
    props: ['service', 'projectId'],
    setup(
      _props: Record<string, unknown>,
      { expose }: { expose: (exposed: Record<string, unknown>) => void }
    ) {
      expose({ open: openPreviewSpy, close: closePreviewSpy });
      return () => null;
    },
  },
}));

import ServiceDetail from './ServiceDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'svc-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleService(overrides: Partial<ServiceResp> = {}): ServiceResp {
  return {
    id: 'svc-1',
    application_id: 'app-1',
    application_name: 'Service Alpha',
    application_code: 'alpha',
    application_kind: 'standard',
    code: 'alpha-default',
    version_id: 'ver-1',
    version_label: 'v1',
    status: 'stopped',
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
    render: () => h(ServiceDetail),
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
  reactiveRoute.params.id = 'svc-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('ServiceDetail', () => {
  it('reloads on project switch and discards stale responses and rejections', async () => {
    const reqA = deferred<ServiceResp>();
    const reqB = deferred<ServiceResp>();
    getMock.mockImplementation((projectId: string) =>
      projectId === 'proj-a' ? reqA.promise : reqB.promise
    );

    const root = mountPage();
    await nextTick();
    expect(getMock).toHaveBeenCalledWith('proj-a', 'svc-1');

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();
    expect(getMock).toHaveBeenCalledWith('proj-b', 'svc-1');
    expect(closeCopySpy).toHaveBeenCalled();
    expect(closePreviewSpy).toHaveBeenCalled();

    reqB.resolve(sampleService({ application_name: 'Service Beta' }));
    await flushPromises();
    expect(root.textContent).toContain('Service Beta');

    reqA.reject(new Error('stale project failure'));
    await flushPromises();

    expect(root.textContent).toContain('Service Beta');
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerPushMock).not.toHaveBeenCalled();
  });

  it('delegates copy, preview, deploy, stop, basic edit, and deletes service on confirm', async () => {
    const current = sampleService();
    getMock.mockResolvedValue(current);
    removeMock.mockResolvedValue(undefined);

    const root = mountPage();
    await flushPromises();

    findButton(root, i18n.global.t('common.copy')).click();
    expect(openCopySpy).toHaveBeenCalledTimes(1);

    findButton(root, i18n.global.t('application.detail.actions.preview')).click();
    expect(openPreviewSpy).toHaveBeenCalledTimes(1);

    findButton(root, i18n.global.t('service.actions.deploy')).click();
    expect(openDeploySpy).toHaveBeenCalledWith(current);

    findButton(root, i18n.global.t('service.actions.stop')).click();
    expect(openStopSpy).toHaveBeenCalledWith(current);

    findButton(root, i18n.global.t('common.edit')).click();
    expect(openBasicEditSpy).toHaveBeenCalledTimes(1);

    root.querySelector<HTMLButtonElement>('[data-test="emit-basic-saved"]')?.click();
    await nextTick();
    expect(root.textContent).toContain('v2');

    findButton(root, i18n.global.t('common.delete')).click();
    await nextTick();
    const confirmDeleteButtons = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).filter((button) => button.textContent?.trim() === i18n.global.t('common.delete'));
    confirmDeleteButtons[0]?.click();
    await flushPromises();

    expect(removeMock).toHaveBeenCalledWith('proj-a', 'svc-1');
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('service.toast.deleteSuccess'));
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-a/services');
  });
});
