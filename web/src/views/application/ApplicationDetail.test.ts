// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
import type { VersionPaginatedResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';

const {
  getAppMock,
  listVersionsMock,
  getVersionMock,
  publishVersionMock,
  routerPushMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getAppMock: vi.fn(),
  listVersionsMock: vi.fn(),
  getVersionMock: vi.fn(),
  publishVersionMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'app-1' } },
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

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    get: getAppMock,
    listVersions: listVersionsMock,
    getVersion: getVersionMock,
    publishVersion: publishVersionMock,
    unpublishVersion: vi.fn(),
    delete: vi.fn(),
    deleteVersion: vi.fn(),
    deleteVersionComponent: vi.fn(),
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

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('./components/ApplicationVersionTree.vue', () => ({
  default: () => h('div', { 'data-test': 'version-tree' }),
}));

vi.mock('./components/ApplicationNodeDetails.vue', () => ({
  default: (
    props: { version: VersionResp },
    { emit }: { emit: (event: string, action: string) => void }
  ) =>
    h('div', { 'data-test': 'node-details', 'data-status': props.version.status }, [
      h(
        'button',
        {
          type: 'button',
          'data-test': 'trigger-publish',
          onClick: () => emit('action', 'publish'),
        },
        'publish'
      ),
    ]),
}));

vi.mock('./components/ApplicationEditDialog.vue', () => ({ default: () => null }));
vi.mock('./components/VersionFormDialog.vue', () => ({ default: () => null }));
vi.mock('./components/VersionForkDialog.vue', () => ({ default: () => null }));
vi.mock('./components/VersionPreviewDrawer.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentBasicDialog.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentIdentityDialog.vue', () => ({ default: () => null }));

import ApplicationDetail from './ApplicationDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'app-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleApp(overrides: Partial<ApplicationResp> = {}): ApplicationResp {
  return {
    id: 'app-1',
    project_id: 'proj-a',
    name: 'App One',
    code: 'app-one',
    kind: 'standard',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function sampleVersion(overrides: Partial<VersionResp> = {}): VersionResp {
  return {
    id: 'ver-1',
    application_id: 'app-1',
    label: 'v1',
    status: 'unpublished',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    components: [],
    component_summary: '',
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
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(ApplicationDetail),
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
  reactiveRoute.params.id = 'app-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('ApplicationDetail', () => {
  it('reloads reactively on route id change and discards stale application responses', async () => {
    const req1 = deferred<ApplicationResp>();
    const req2 = deferred<ApplicationResp>();
    getAppMock.mockImplementation((_projectId: string, appId: string) =>
      appId === 'app-1' ? req1.promise : req2.promise
    );
    listVersionsMock.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      per_page: 10,
      pages: 0,
    } satisfies VersionPaginatedResp);

    const root = mountPage();
    await nextTick();
    expect(getAppMock).toHaveBeenCalledWith('proj-a', 'app-1');

    reactiveRoute.params.id = 'app-2';
    await nextTick();
    expect(getAppMock).toHaveBeenCalledWith('proj-a', 'app-2');

    req2.resolve(sampleApp({ id: 'app-2', name: 'App Two' }));
    await flushPromises();
    expect(root.textContent).toContain('App Two');

    req1.reject(new Error('stale app-1 failure'));
    await flushPromises();
    expect(root.textContent).toContain('App Two');
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerPushMock).not.toHaveBeenCalled();
  });

  it('publishes a version using the API response directly without refetching the version list', async () => {
    const version = sampleVersion();
    getAppMock.mockResolvedValue(sampleApp());
    listVersionsMock.mockResolvedValue({
      items: [version],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    getVersionMock.mockResolvedValue(version);
    publishVersionMock.mockResolvedValue(sampleVersion({ status: 'published' }));

    const root = mountPage();
    await flushPromises();
    expect(listVersionsMock).toHaveBeenCalledTimes(1);

    root.querySelector<HTMLButtonElement>('[data-test="trigger-publish"]')?.click();
    await flushPromises();

    expect(publishVersionMock).toHaveBeenCalledWith('proj-a', 'ver-1');
    expect(listVersionsMock).toHaveBeenCalledTimes(1);
    expect(root.querySelector('[data-test="node-details"]')?.getAttribute('data-status')).toBe(
      'published'
    );
  });
});
