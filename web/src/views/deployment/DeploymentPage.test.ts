// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  DeploymentPaginatedResp,
  DeploymentResp,
} from '@/gen/proto/orbit/v1/deployment/deployment';
import i18n from '@/i18n';

const {
  listDeploymentsMock,
  deleteDeploymentMock,
  listAppsMock,
  routerReplaceMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  listDeploymentsMock: vi.fn(),
  deleteDeploymentMock: vi.fn(),
  listAppsMock: vi.fn(),
  routerReplaceMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { query: {} as Record<string, string | undefined> },
  },
  projectStoreRef: {
    current: { activeProjectId: null as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: vi.fn(),
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/deployment/deployment', () => ({
  deploymentApi: {
    list: listDeploymentsMock,
    delete: deleteDeploymentMock,
  },
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    list: listAppsMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    hasPermission: () => false,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', slots.default?.()),
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: { modelValue?: string; 'model-value'?: string }) =>
    h('div', {
      'data-test': 'app-filter',
      'data-value': props.modelValue ?? props['model-value'] ?? '',
    }),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: () => h('div', { 'data-test': 'search' }),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (
    props: { open?: boolean },
    { slots, emit }: { slots: Slots; emit: (event: string, open: boolean) => void }
  ) =>
    props.open
      ? h('div', { class: 'mock-dialog' }, [
          h(
            'button',
            {
              type: 'button',
              'data-test': 'dialog-escape',
              onClick: () => emit('update:open', false),
            },
            'esc'
          ),
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

import DeploymentPage from './DeploymentPage.vue';

const reactiveRoute = reactive<{ query: Record<string, string | undefined> }>({ query: {} });
const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: null,
});
routeRef.current = reactiveRoute;
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleDeployment(overrides: Partial<DeploymentResp> = {}): DeploymentResp {
  return {
    id: 'dep-1',
    application_id: 'app-1',
    application_name: 'Orders API',
    service_id: 'svc-1',
    operation_type: 'deploy',
    trigger_type: 'manual',
    command_text: 'docker compose up -d',
    status: 'ran_to_completion',
    started_at: '2026-12-17T00:00:00Z',
    finished_at: '2026-12-17T00:01:00Z',
    is_rollback: false,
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
    render: () => h(DeploymentPage),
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
  reactiveRoute.query = {};
  reactiveProjectStore.activeProjectId = null;
  vi.clearAllMocks();
});

describe('DeploymentPage', () => {
  it('waits silently on cold load, preserves application_id on initial hydration, and clears it on real project switch', async () => {
    reactiveRoute.query = { application_id: 'app-1' };
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });
    listDeploymentsMock.mockResolvedValue({
      items: [sampleDeployment()],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    } satisfies DeploymentPaginatedResp);

    const root = mountPage();
    await flushPromises();

    expect(toastErrorMock).not.toHaveBeenCalled();
    expect(listDeploymentsMock).not.toHaveBeenCalled();

    reactiveProjectStore.activeProjectId = 'proj-a';
    await flushPromises();

    expect(routerReplaceMock).not.toHaveBeenCalled();
    expect(listDeploymentsMock).toHaveBeenCalledWith('proj-a', {
      page: 1,
      per_page: 10,
      application_id: 'app-1',
      search: undefined,
    });
    expect(root.querySelector('[data-test="app-filter"]')?.getAttribute('data-value')).toBe(
      'app-1'
    );

    reactiveProjectStore.activeProjectId = 'proj-b';
    await flushPromises();

    expect(routerReplaceMock).toHaveBeenCalledWith({
      query: { application_id: undefined },
    });
    expect(listDeploymentsMock).toHaveBeenLastCalledWith('proj-b', {
      page: 1,
      per_page: 10,
      application_id: undefined,
      search: undefined,
    });
  });

  it('reacts to route.query.application_id changes and discards stale list responses', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });
    const req1 = deferred<DeploymentPaginatedResp>();
    const req2 = deferred<DeploymentPaginatedResp>();
    listDeploymentsMock.mockImplementation(
      (_projectId: string, params?: { application_id?: string }) =>
        params?.application_id === 'app-2' ? req2.promise : req1.promise
    );

    const root = mountPage();
    await nextTick();
    expect(listDeploymentsMock).toHaveBeenCalledTimes(1);

    reactiveRoute.query.application_id = 'app-2';
    await nextTick();
    expect(listDeploymentsMock).toHaveBeenCalledTimes(2);

    req2.resolve({
      items: [sampleDeployment({ id: 'dep-2', application_name: 'App Two' })],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('dep-2');

    req1.resolve({
      items: [sampleDeployment({ id: 'dep-1', application_name: 'App One' })],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('dep-2');
    expect(root.textContent).not.toContain('dep-1');
  });

  it('clears delete error and pending deployment when dialog closes via update:open', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    listAppsMock.mockResolvedValue({ items: [], total: 0, page: 1, per_page: 100, pages: 0 });
    listDeploymentsMock.mockResolvedValue({
      items: [sampleDeployment()],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    } satisfies DeploymentPaginatedResp);
    deleteDeploymentMock.mockRejectedValue(new Error('cannot delete'));

    const root = mountPage();
    await flushPromises();

    const deleteLabel = i18n.global.t('common.delete');
    const deleteTrigger = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === deleteLabel
    );
    expect(deleteTrigger?.getAttribute('type')).toBe('button');
    deleteTrigger?.click();
    await nextTick();

    const confirmButton = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((button) => button.textContent?.trim() === deleteLabel);
    confirmButton?.click();
    await flushPromises();
    expect(root.textContent).toContain('cannot delete');

    root.querySelector<HTMLButtonElement>('[data-test="dialog-escape"]')?.click();
    await nextTick();
    expect(root.querySelector('.mock-dialog')).toBeNull();

    deleteTrigger?.click();
    await nextTick();
    expect(root.textContent).not.toContain('cannot delete');
  });
});
