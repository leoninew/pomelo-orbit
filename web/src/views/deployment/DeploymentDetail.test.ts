// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
import i18n from '@/i18n';

const {
  getDeploymentMock,
  cancelDeploymentMock,
  deleteDeploymentMock,
  delayAsyncMock,
  routerPushMock,
  routerReplaceMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getDeploymentMock: vi.fn(),
  cancelDeploymentMock: vi.fn(),
  deleteDeploymentMock: vi.fn(),
  delayAsyncMock: vi.fn(),
  routerPushMock: vi.fn(),
  routerReplaceMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'dep-1' }, query: {} as Record<string, string | undefined> },
  },
  projectStoreRef: {
    current: { activeProjectId: null as string | null },
  },
}));

vi.mock('@/utils/request', () => {
  class MockApiError extends Error {
    constructor(
      message: string,
      public status?: number
    ) {
      super(message);
      this.name = 'ApiError';
    }
  }
  return {
    ApiError: MockApiError,
    default: {},
  };
});

vi.mock('vue-router', () => ({
  useRoute: () => routeRef.current,
  useRouter: () => ({
    push: routerPushMock,
    replace: routerReplaceMock,
  }),
}));

vi.mock('@/api/deployment/deployment', () => ({
  deploymentApi: {
    get: getDeploymentMock,
    cancel: cancelDeploymentMock,
    delete: deleteDeploymentMock,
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

vi.mock('@/composables/useLogStream', () => ({
  provideLogStreamCache: () => ({ clear: vi.fn() }),
  useLogStream: () => ({ state: {} }),
}));

vi.mock('@/utils/time', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/time')>();
  return {
    ...actual,
    delayAsync: delayAsyncMock,
  };
});

vi.mock('@/components/log/LogView.vue', () => ({ default: () => h('div') }));
vi.mock('@/components/log/LogActions.vue', () => ({ default: () => h('div') }));
vi.mock('@/components/log/LogDrawer.vue', () => ({ default: () => null }));
vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

import { ApiError } from '@/utils/request';
import DeploymentDetail from './DeploymentDetail.vue';
import { isTerminalDeploymentRefreshError, parseDeploymentPullPolicy } from './deploymentDetail';

const reactiveRoute = reactive<{
  params: { id: string };
  query: Record<string, string | undefined>;
}>({
  params: { id: 'dep-1' },
  query: {},
});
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
    options_json: JSON.stringify({ pull_policy: 'always' }),
    ...overrides,
  };
}

async function flushPromises() {
  for (let i = 0; i < 8; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(DeploymentDetail),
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
  reactiveRoute.params.id = 'dep-1';
  reactiveRoute.query = {};
  reactiveProjectStore.activeProjectId = null;
  vi.clearAllMocks();
});

describe('deploymentDetail helpers', () => {
  it('parses pull_policy safely and detects terminal refresh errors', () => {
    expect(parseDeploymentPullPolicy('{"pull_policy":"always"}')).toBe('always');
    expect(parseDeploymentPullPolicy('invalid-json')).toBeUndefined();
    expect(parseDeploymentPullPolicy(undefined)).toBeUndefined();
    expect(isTerminalDeploymentRefreshError(new ApiError('Not Found', 404))).toBe(true);
    expect(isTerminalDeploymentRefreshError(new ApiError('Forbidden', 403))).toBe(true);
    expect(isTerminalDeploymentRefreshError(new ApiError('Network', undefined))).toBe(false);
    expect(isTerminalDeploymentRefreshError(new ApiError('Server Error', 502))).toBe(false);
  });
});

describe('DeploymentDetail', () => {
  it('does not redirect when activeProjectId is null on cold load and loads once hydrated', async () => {
    getDeploymentMock.mockResolvedValue(sampleDeployment());

    const root = mountPage();
    await flushPromises();

    expect(routerPushMock).not.toHaveBeenCalled();
    expect(toastErrorMock).not.toHaveBeenCalled();

    reactiveProjectStore.activeProjectId = 'proj-a';
    await flushPromises();

    expect(getDeploymentMock).toHaveBeenCalledWith('proj-a', 'dep-1');
    expect(root.textContent).toContain(i18n.global.t('deployment.detail.title'));
    expect(root.textContent).toContain('always');
    expect(root.textContent).not.toContain('创建时间');
    expect(root.textContent).not.toContain('Created At');
  });

  it('surfaces backend error message on cancel failure and stops auto-refresh on 404', async () => {
    reactiveProjectStore.activeProjectId = 'proj-a';
    delayAsyncMock.mockResolvedValue(undefined);
    getDeploymentMock
      .mockResolvedValueOnce(sampleDeployment({ status: 'running', finished_at: undefined }))
      .mockRejectedValueOnce(new ApiError('Not Found', 404));
    cancelDeploymentMock.mockRejectedValue(new Error('deployment already finished'));

    const root = mountPage();
    await flushPromises();

    expect(getDeploymentMock).toHaveBeenCalledTimes(2);

    const cancelTrigger = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.cancel')
    );
    expect(cancelTrigger?.getAttribute('type')).toBe('button');
    cancelTrigger?.click();
    await nextTick();

    const confirmCancel = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((button) => button.textContent?.trim() === i18n.global.t('common.confirm'));
    confirmCancel?.click();
    await flushPromises();

    expect(root.textContent).toContain('deployment already finished');
  });
});
