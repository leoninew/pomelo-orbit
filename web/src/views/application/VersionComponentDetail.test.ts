// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';

const {
  getVersionMock,
  getAppMock,
  getComponentMock,
  deleteComponentMock,
  routerReplaceMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getVersionMock: vi.fn(),
  getAppMock: vi.fn(),
  getComponentMock: vi.fn(),
  deleteComponentMock: vi.fn(),
  routerReplaceMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { versionId: 'ver-1', componentId: 'comp-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: vi.fn(),
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    getVersion: getVersionMock,
    get: getAppMock,
    getVersionComponent: getComponentMock,
    updateVersionComponentEnv: vi.fn(),
    deleteVersionComponent: deleteComponentMock,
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

vi.mock('reka-ui', () => ({
  TabsRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
  TabsList: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
  TabsTrigger: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('button', { type: 'button' }, slots.default?.()),
  TabsContent: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text),
}));

vi.mock('@/components/environment/EnvironmentVariableListEditor.vue', () => ({
  default: () => h('div', { 'data-test': 'env-editor' }),
}));

vi.mock('./components/ComponentBasicDialog.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentIdentityDialog.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentHealthcheckSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentDependenciesSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentEndpointsSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentMountsSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentTmpfsSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentResourcesSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentDevicesSection.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentUlimitsSection.vue', () => ({ default: () => null }));

import VersionComponentDetail from './VersionComponentDetail.vue';

const reactiveRoute = reactive<{ params: { versionId: string; componentId: string } }>({
  params: { versionId: 'ver-1', componentId: 'comp-1' },
});
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleApp(): ApplicationResp {
  return {
    id: 'app-1',
    project_id: 'proj-a',
    name: 'Demo App',
    code: 'demo',
    kind: 'standard',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
  };
}

function sampleComponent(overrides: Partial<VersionComponentResp> = {}): VersionComponentResp {
  return {
    id: 'comp-1',
    version_id: 'ver-1',
    name: 'api',
    image: 'nginx:1.27',
    entrypoint: '/docker-entrypoint.sh',
    command: 'nginx',
    env: [],
    endpoints: [],
    mounts: [],
    dependencies: [],
    healthcheck: undefined,
    resources: undefined,
    pull_policy: 'missing',
    restart_policy: 'unless-stopped',
    tmpfs: [],
    ulimits: [],
    devices: [],
    group_add: [],
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function sampleVersion(): VersionResp {
  return {
    id: 'ver-1',
    application_id: 'app-1',
    label: 'v1',
    status: 'unpublished',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    components: [sampleComponent()],
    component_summary: 'api',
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
    render: () => h(VersionComponentDetail),
  }).use(i18n);
  app.component('RouterLink', (props: { to?: string }, { slots }: { slots: Slots }) =>
    h('a', { href: props.to }, slots.default?.())
  );
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveRoute.params.versionId = 'ver-1';
  reactiveRoute.params.componentId = 'comp-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('VersionComponentDetail', () => {
  it('reloads reactively on componentId change and discards stale responses', async () => {
    const req1 = deferred<VersionComponentResp>();
    const req2 = deferred<VersionComponentResp>();
    getVersionMock.mockResolvedValue(sampleVersion());
    getAppMock.mockResolvedValue(sampleApp());
    getComponentMock.mockImplementation((_projectId: string, _versionId: string, compId: string) =>
      compId === 'comp-1' ? req1.promise : req2.promise
    );

    const root = mountPage();
    await flushPromises();
    expect(getComponentMock).toHaveBeenCalledWith('proj-a', 'ver-1', 'comp-1');

    reactiveRoute.params.componentId = 'comp-2';
    await flushPromises();
    expect(getComponentMock).toHaveBeenCalledWith('proj-a', 'ver-1', 'comp-2');

    req2.resolve(sampleComponent({ id: 'comp-2', name: 'worker' }));
    await flushPromises();
    expect(root.textContent).toContain('worker');

    req1.reject(new Error('stale component load'));
    await flushPromises();
    expect(root.textContent).toContain('worker');
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerReplaceMock).not.toHaveBeenCalled();
  });

  it('closes delete dialog and redirects to version detail after deleting a component', async () => {
    getVersionMock.mockResolvedValue(sampleVersion());
    getAppMock.mockResolvedValue(sampleApp());
    getComponentMock.mockResolvedValue(sampleComponent());
    deleteComponentMock.mockResolvedValue(undefined);

    const root = mountPage();
    await flushPromises();

    const deleteTrigger = Array.from(root.querySelectorAll('button')).find(
      (btn) =>
        btn.textContent?.trim() === i18n.global.t('application.componentDetail.actions.delete')
    );
    deleteTrigger?.click();
    await nextTick();
    expect(root.querySelector('.mock-dialog')).not.toBeNull();

    const confirmButton = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((btn) => btn.textContent?.trim() === i18n.global.t('common.delete'));
    confirmButton?.click();
    await flushPromises();

    expect(deleteComponentMock).toHaveBeenCalledWith('proj-a', 'ver-1', 'comp-1');
    expect(root.querySelector('.mock-dialog')).toBeNull();
    expect(routerReplaceMock).toHaveBeenCalledWith('/p/proj-a/version/ver-1');
  });
});
