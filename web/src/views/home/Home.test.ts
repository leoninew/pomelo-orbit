// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import Home from './Home.vue';

const {
  mockRouterPush,
  mockToastError,
  mockFetchUser,
  mockFetchProjects,
  mockEnsureProjectsLoaded,
  mockRepositoryList,
  mockPipelineRunList,
  mockApplicationList,
  mockDeploymentList,
  mockAuthState,
  mockProjectState,
} = vi.hoisted(() => ({
  mockRouterPush: vi.fn(),
  mockToastError: vi.fn(),
  mockFetchUser: vi.fn(),
  mockFetchProjects: vi.fn(),
  mockEnsureProjectsLoaded: vi.fn(),
  mockRepositoryList: vi.fn(),
  mockPipelineRunList: vi.fn(),
  mockApplicationList: vi.fn(),
  mockDeploymentList: vi.fn(),
  mockAuthState: {
    user: { id: 'u-1', username: 'alice', email: 'alice@example.com', permissions: [] } as
      { id: string; username: string; email: string; permissions: string[] } | undefined,
  },
  mockProjectState: {
    activeProjectId: null as string | null,
  },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: mockRouterPush,
    }),
  };
});

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    error: mockToastError,
  }),
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    get user() {
      return mockAuthState.user;
    },
    fetchUser: mockFetchUser,
  }),
}));

const projectStoreReactive = reactive({
  get activeProjectId() {
    return mockProjectState.activeProjectId;
  },
  set activeProjectId(value: string | null) {
    mockProjectState.activeProjectId = value;
  },
  fetchProjects: mockFetchProjects,
  ensureProjectsLoaded: mockEnsureProjectsLoaded,
});

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreReactive,
}));

vi.mock('@/api/repository/repository', () => ({
  repositoryApi: { list: mockRepositoryList },
}));

vi.mock('@/api/pipeline_run/pipeline_run', () => ({
  pipelineRunApi: { list: mockPipelineRunList },
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: { list: mockApplicationList },
}));

vi.mock('@/api/deployment/deployment', () => ({
  deploymentApi: { list: mockDeploymentList },
}));

vi.mock('@/components/ui/AppBadge.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: (props: Record<string, unknown>) =>
    h('div', { 'data-testid': 'empty-state' }, String(props.message ?? '')),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading-state' }, 'loading'),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: Record<string, unknown>) => h('span', String(props.time ?? '')),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

async function flush() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
    await nextTick();
  }
}

describe('Home', () => {
  const containers: HTMLElement[] = [];

  function mountHome() {
    const container = document.createElement('div');
    document.body.appendChild(container);
    containers.push(container);
    const app = createApp(() => h(Home));
    app.use(i18n);
    app.mount(container);
    return { container, unmount: () => app.unmount() };
  }

  beforeEach(() => {
    vi.clearAllMocks();
    mockAuthState.user = {
      id: 'u-1',
      username: 'alice',
      email: 'alice@example.com',
      permissions: [],
    };
    projectStoreReactive.activeProjectId = null;
    mockFetchUser.mockResolvedValue(mockAuthState.user);
    mockFetchProjects.mockImplementation(async () => {
      projectStoreReactive.activeProjectId = 'proj-1';
      return [];
    });
    mockEnsureProjectsLoaded.mockImplementation(async () => {
      projectStoreReactive.activeProjectId = 'proj-1';
      return [];
    });
    mockRepositoryList.mockResolvedValue({ total: 3, items: [] });
    mockPipelineRunList.mockResolvedValue({ total: 2, items: [] });
    mockApplicationList.mockResolvedValue({ total: 4, items: [] });
    mockDeploymentList.mockResolvedValue({ total: 1, items: [] });
  });

  afterEach(() => {
    for (const container of containers.splice(0)) {
      container.remove();
    }
  });

  it('skips redundant fetchUser when user exists, avoids initial double-fetch, and shows domain empty states', async () => {
    const { container, unmount } = mountHome();
    await flush();

    expect(mockFetchUser).not.toHaveBeenCalled();
    expect(mockEnsureProjectsLoaded).toHaveBeenCalledWith('u-1');
    expect(mockFetchProjects).not.toHaveBeenCalled();
    expect(mockRepositoryList).toHaveBeenCalledTimes(1);
    expect(mockApplicationList).toHaveBeenCalledTimes(1);

    const emptyMessages = Array.from(container.querySelectorAll('[data-testid="empty-state"]')).map(
      (node) => node.textContent
    );
    expect(emptyMessages).toEqual([
      i18n.global.t('home.noBuilds'),
      i18n.global.t('home.noDeploys'),
    ]);

    unmount();
  });

  it('degrades CI and CD independently with retry and reloads on project switch', async () => {
    mockAuthState.user = undefined;
    mockRepositoryList.mockRejectedValueOnce(new Error('ci unavailable'));
    mockDeploymentList.mockResolvedValueOnce({ total: 1, items: [] }).mockResolvedValueOnce({
      total: 1,
      items: [
        {
          id: 'dep-1',
          application_id: 'app/1',
          application_name: 'Billing',
          started_at: '2026-12-17T00:00:00Z',
          status: 'succeeded',
        },
      ],
    });

    const { container, unmount } = mountHome();
    await flush();

    expect(mockFetchUser).toHaveBeenCalledTimes(1);
    expect(mockFetchUser.mock.calls[0]?.[0]).toBeInstanceOf(AbortSignal);
    expect(mockToastError).not.toHaveBeenCalled();

    const alerts = container.querySelectorAll('[role="alert"]');
    expect(alerts.length).toBe(1);
    expect(alerts[0]?.textContent).toContain('ci unavailable');
    expect(container.textContent).toContain('Billing');

    // Retry CI only without refetching CD
    mockRepositoryList.mockResolvedValueOnce({ total: 5, items: [] });
    const retryBtn = alerts[0]?.querySelector('button') as HTMLButtonElement;
    retryBtn.click();
    await flush();

    expect(container.querySelectorAll('[role="alert"]').length).toBe(0);
    expect(mockRepositoryList).toHaveBeenCalledTimes(2);
    expect(mockApplicationList).toHaveBeenCalledTimes(1);

    // Switch project reloads overview for the new project
    projectStoreReactive.activeProjectId = 'proj-2';
    await flush();
    expect(mockRepositoryList).toHaveBeenLastCalledWith(
      'proj-2',
      { per_page: 1 },
      expect.any(AbortSignal)
    );

    unmount();
  });
});
