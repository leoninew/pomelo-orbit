// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
import i18n from '@/i18n';

const {
  routeGetMock,
  routeEnableMock,
  routeDisableMock,
  routeDeleteMock,
  gatewayGetMock,
  routerPushMock,
  toastErrorMock,
  toastSuccessMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  routeGetMock: vi.fn(),
  routeEnableMock: vi.fn(),
  routeDisableMock: vi.fn(),
  routeDeleteMock: vi.fn(),
  gatewayGetMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastErrorMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'route-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => routeRef.current,
    useRouter: () => ({
      push: routerPushMock,
    }),
  };
});

vi.mock('@/api/route/route', () => ({
  routeApi: {
    get: routeGetMock,
    enable: routeEnableMock,
    disable: routeDisableMock,
    delete: routeDeleteMock,
  },
}));

vi.mock('@/api/gateway/gateway', () => ({
  gatewayApi: {
    get: gatewayGetMock,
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

vi.mock('@/components/route/RouteFormDialog.vue', () => ({
  default: (props: { open?: boolean }) =>
    props.open ? h('div', { 'data-test': 'edit-dialog' }) : null,
}));

vi.mock('@/components/route/RouteSyncDialog.vue', () => ({
  default: (props: { open?: boolean }) =>
    props.open ? h('div', { 'data-test': 'sync-dialog' }) : null,
}));

vi.mock('@/components/route/RouteTargetServiceLink.vue', () => ({
  default: () => h('span', 'target-service'),
}));

vi.mock('@/components/route/RouteCertificateSummaryCard.vue', () => ({
  default: () => h('div', 'cert-summary'),
}));

vi.mock('@/components/service/RuntimeContainerLogsDrawer.vue', () => ({
  default: () => null,
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; busy?: boolean }, { slots }: { slots: Slots }) =>
    props.open
      ? h('div', { class: 'mock-dialog', 'data-busy': String(Boolean(props.busy)) }, [
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

import RouteDetail from './RouteDetail.vue';

const reactiveRoute = reactive<{ params: { id: string } }>({ params: { id: 'route-1' } });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleRoute(overrides: Partial<RouteResp> = {}): RouteResp {
  return {
    id: 'route-1',
    name: 'Orders API',
    domain: 'orders.example.com',
    protocol: 'http',
    path_prefix: '/',
    strip_prefix: false,
    listen_port: 0,
    target_service_id: 'svc-1',
    target_service_name: 'orders',
    target_component_name: 'api',
    target_port: 8080,
    gateway_application_id: '',
    enabled: true,
    https_enabled: false,
    sync_status: 'synced',
    synced_at: '2026-12-16T00:00:00Z',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  } as RouteResp;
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
  app = createApp({ render: () => h(RouteDetail) }).use(i18n);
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
  reactiveRoute.params.id = 'route-1';
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('RouteDetail', () => {
  it('waits silently on cold load when activeProjectId is null', async () => {
    reactiveProjectStore.activeProjectId = null;

    mountPage();
    await flushPromises();

    expect(routeGetMock).not.toHaveBeenCalled();
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerPushMock).not.toHaveBeenCalled();
  });

  it('reloads on routeId change, closes overlays on project change, and ignores stale errors', async () => {
    const staleReq = deferred<RouteResp>();
    const nextReq = deferred<RouteResp>();

    routeGetMock
      .mockResolvedValueOnce(sampleRoute({ id: 'route-1', name: 'Route One' }))
      .mockReturnValueOnce(staleReq.promise)
      .mockReturnValueOnce(nextReq.promise);

    const root = mountPage();
    await flushPromises();
    expect(root.textContent).toContain('Route One');

    const deleteButton = Array.from(root.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteButton?.click();
    await nextTick();
    expect(root.querySelector('.mock-dialog')).not.toBeNull();

    reactiveRoute.params.id = 'route-2';
    await nextTick();
    expect(root.querySelector('.mock-dialog')).toBeNull();
    expect(routeGetMock).toHaveBeenCalledWith('proj-a', 'route-2');

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();
    expect(routeGetMock).toHaveBeenCalledWith('proj-b', 'route-2');

    nextReq.resolve(sampleRoute({ id: 'route-2', name: 'Route Two B' }));
    await flushPromises();
    expect(root.textContent).toContain('Route Two B');

    staleReq.reject(new Error('stale route error'));
    await flushPromises();
    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(routerPushMock).not.toHaveBeenCalled();
  });
});
