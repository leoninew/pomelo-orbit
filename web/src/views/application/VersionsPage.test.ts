// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  ApplicationPaginatedResp,
  ApplicationResp,
} from '@/gen/proto/orbit/v1/application/application';
import i18n from '@/i18n';

const { listMock, routerReplaceMock, toastErrorMock, routeRef, projectStoreRef, storageMap } =
  vi.hoisted(() => ({
    listMock: vi.fn(),
    routerReplaceMock: vi.fn(),
    toastErrorMock: vi.fn(),
    routeRef: {
      current: {
        name: 'Versions',
        path: '/p/proj-a/versions',
        query: {} as Record<string, string>,
      },
    },
    projectStoreRef: {
      current: { activeProjectId: 'proj-a' as string | null },
    },
    storageMap: new Map<string, unknown>(),
  }));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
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
      getItem: (key: string) => storageMap.get(key) ?? null,
      setItem: (key: string, value: unknown) => {
        storageMap.set(key, value);
      },
    }),
  };
});

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    error: toastErrorMock,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: () => h('div', { 'data-test': 'combobox' }),
}));

vi.mock('./ApplicationDetail.vue', () => ({
  default: (props: { applicationId?: string }) =>
    h('div', { 'data-test': 'application-detail', 'data-app-id': props.applicationId }),
}));

import VersionsPage from './VersionsPage.vue';

const reactiveRoute = reactive<{ name: string; path: string; query: Record<string, string> }>({
  name: 'Versions',
  path: '/p/proj-a/versions',
  query: {},
});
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
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(VersionsPage),
  }).use(i18n);
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveRoute.name = 'Versions';
  reactiveRoute.path = '/p/proj-a/versions';
  reactiveRoute.query = {};
  reactiveProjectStore.activeProjectId = 'proj-a';
  storageMap.clear();
  vi.clearAllMocks();
});

describe('VersionsPage', () => {
  it('does not call router.replace after unmount when an in-flight list request resolves', async () => {
    const req = deferred<ApplicationPaginatedResp>();
    listMock.mockReturnValue(req.promise);

    mountPage();
    await nextTick();
    expect(listMock).toHaveBeenCalledWith('proj-a', { per_page: 100 });

    app?.unmount();
    app = undefined;

    req.resolve({
      items: [sampleApp()],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });
    await flushPromises();

    expect(routerReplaceMock).not.toHaveBeenCalled();
  });

  it('discards stale project responses when activeProjectId changes', async () => {
    const reqA = deferred<ApplicationPaginatedResp>();
    const reqB = deferred<ApplicationPaginatedResp>();
    listMock.mockImplementation((projectId: string) =>
      projectId === 'proj-a' ? reqA.promise : reqB.promise
    );

    mountPage();
    await nextTick();

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();

    reqB.resolve({
      items: [sampleApp({ id: 'app-b', project_id: 'proj-b', name: 'App B' })],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });
    await flushPromises();
    expect(routerReplaceMock).toHaveBeenCalledWith({
      path: '/p/proj-b/versions',
      query: { application_id: 'app-b' },
    });

    reqA.resolve({
      items: [sampleApp({ id: 'app-a', project_id: 'proj-a', name: 'App A' })],
      total: 1,
      page: 1,
      per_page: 100,
      pages: 1,
    });
    await flushPromises();

    expect(routerReplaceMock).toHaveBeenCalledTimes(1);
  });
});
