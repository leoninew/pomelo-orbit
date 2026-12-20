// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';

const { getVersionMock, getAppMock, routerPushMock, toastErrorMock, routeRef, projectStoreRef } =
  vi.hoisted(() => ({
    getVersionMock: vi.fn(),
    getAppMock: vi.fn(),
    routerPushMock: vi.fn(),
    toastErrorMock: vi.fn(),
    routeRef: {
      current: { params: { id: 'ver-1' } },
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
    getVersion: getVersionMock,
    get: getAppMock,
    publishVersion: vi.fn(),
    unpublishVersion: vi.fn(),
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

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: { slots: Slots }) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('./components/VersionPreviewDrawer.vue', () => ({ default: () => null }));
vi.mock('./components/VersionFormDialog.vue', () => ({ default: () => null }));
vi.mock('./components/VersionForkDialog.vue', () => ({ default: () => null }));
vi.mock('./components/ComponentBasicDialog.vue', () => ({
  default: (
    props: { open?: boolean },
    { emit }: { emit: (event: string, value: unknown) => void }
  ) =>
    props.open
      ? h(
          'button',
          {
            type: 'button',
            'data-test': 'emit-component-saved',
            onClick: () => {
              emit('saved', sampleComponent({ id: 'comp-2', name: 'worker' }));
              emit('update:open', false);
            },
          },
          'save-component'
        )
      : null,
}));

import VersionDetail from './VersionDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'ver-1' } });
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
    name: 'Demo App',
    code: 'demo',
    kind: 'standard',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function sampleComponent(overrides: Partial<VersionComponentResp> = {}): VersionComponentResp {
  return {
    id: 'comp-1',
    version_id: 'ver-1',
    name: 'api',
    image: 'nginx:1.27',
    entrypoint: '',
    command: '',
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

function sampleVersion(overrides: Partial<VersionResp> = {}): VersionResp {
  return {
    id: 'ver-1',
    application_id: 'app-1',
    label: 'v1',
    status: 'unpublished',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    components: [sampleComponent()],
    component_summary: 'api',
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
    render: () => h(VersionDetail),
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
  reactiveRoute.params.id = 'ver-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('VersionDetail', () => {
  it('reloads reactively on route id switch and discards stale responses', async () => {
    const req1 = deferred<VersionResp>();
    const req2 = deferred<VersionResp>();
    getVersionMock.mockImplementation((_projectId: string, id: string) =>
      id === 'ver-1' ? req1.promise : req2.promise
    );
    getAppMock.mockResolvedValue(sampleApp());

    const root = mountPage();
    await nextTick();
    expect(getVersionMock).toHaveBeenCalledWith('proj-a', 'ver-1');

    reactiveRoute.params.id = 'ver-2';
    await nextTick();
    expect(getVersionMock).toHaveBeenCalledWith('proj-a', 'ver-2');

    req2.resolve(sampleVersion({ id: 'ver-2', label: 'v2' }));
    await flushPromises();
    expect(root.textContent).toContain('v2');

    req1.reject(new Error('stale ver-1 failure'));
    await flushPromises();
    expect(root.textContent).toContain('v2');
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerPushMock).not.toHaveBeenCalled();
  });

  it('appends created components directly without refetching the version and falls back to /applications on error', async () => {
    getVersionMock.mockResolvedValueOnce(sampleVersion());
    getAppMock.mockResolvedValue(sampleApp());

    const root = mountPage();
    await flushPromises();
    expect(getVersionMock).toHaveBeenCalledTimes(1);

    const addButton = Array.from(root.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.add')
    );
    addButton?.click();
    await nextTick();

    root.querySelector<HTMLButtonElement>('[data-test="emit-component-saved"]')?.click();
    await nextTick();

    expect(root.textContent).toContain('worker');
    expect(getVersionMock).toHaveBeenCalledTimes(1);

    getVersionMock.mockRejectedValueOnce(new Error('not found'));
    reactiveRoute.params.id = 'ver-missing';
    await flushPromises();
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-a/applications');
  });
});
